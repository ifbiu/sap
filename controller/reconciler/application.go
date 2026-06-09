package reconciler

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/gitops"
	"github.com/candide/sap/controller/runtime/mapper"
	"github.com/candide/sap/controller/validation"
	"github.com/candide/sap/internal/k8s"
)

const applicationRequeueInterval = 30 * time.Second

// ApplicationReconciler watches Application CRs: validate → map → render → GitOps (model A).
// Does not kubectl apply Knative; Argo CD syncs deploy repo.
type ApplicationReconciler struct {
	client.Client
	GitOps *gitops.Client
}

// Reconcile implements the Application control loop.
func (r *ApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("kind", "Application", "namespacedName", req.NamespacedName)

	var app sapv1alpha1.Application
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !app.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, &app)
	}
	if app.Annotations["sap.io/function-runtime"] == sapv1alpha1.FunctionRuntimeWorker {
		logger.Info("skip gitops render for worker function build carrier")
		return ctrl.Result{}, nil
	}

	if err := r.validateApplication(ctx, &app); err != nil {
		logger.Error(err, "validation failed")
		_ = r.patchStatus(ctx, &app, "Failed", "", "", false, false, r.latestBuildPhase(ctx, &app), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}

	spec, err := mapper.ApplicationToRuntimeSpec(&app)
	if err != nil {
		logger.Error(err, "map application")
		_ = r.patchStatus(ctx, &app, "Failed", "", "", false, false, r.latestBuildPhase(ctx, &app), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}
	// Prefer built image digest over placeholder/runtime image in deploy manifest.
	if buildImg := r.latestSucceededBuildImage(ctx, &app); buildImg != "" {
		spec.Image = buildImg
	}

	if r.GitOps == nil || !r.GitOps.Enabled() {
		logger.Info("reconcile", "generation", app.Generation, "gitops", "disabled")
		return ctrl.Result{RequeueAfter: applicationRequeueInterval}, nil
	}

	manifest, err := gitops.RenderKnativeManifest(spec, app.Name, app.Spec.Project, string(app.UID), app.Generation)
	if err != nil {
		logger.Error(err, "render manifest")
		_ = r.patchStatus(ctx, &app, "Failed", "", "", false, false, r.latestBuildPhase(ctx, &app), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}

	// CR is source of truth: always overwrite deploy repo manifest (model A).
	commit, err := r.GitOps.SyncApplication(ctx, app.Spec.Project, app.Name, app.Namespace, string(app.UID), app.Generation, manifest)
	if err != nil {
		logger.Error(err, "gitops sync")
		_ = r.patchStatus(ctx, &app, "Failed", "", "", false, false, r.latestBuildPhase(ctx, &app), failedCondition(err.Error()))
		return ctrl.Result{}, err
	}

	if commit != "" {
		logger.Info("gitops commit", "commit", commit, "path",
			fmt.Sprintf("projects/%s/apps/%s/knative.yaml", app.Spec.Project, app.Name))
		_ = r.patchGitOpsAnnotations(ctx, &app, commit, app.Generation)
		_ = requestArgoHardRefresh(ctx, r.Client, app.Spec.Project, app.Name)
	}

	runtimeObs, err := r.observeKnativeService(ctx, &app)
	if err != nil {
		logger.Error(err, "observe knative service")
	}
	argoObs, err := r.observeArgoApplication(ctx, &app)
	if err != nil {
		logger.Error(err, "observe argo application")
	}

	buildPhase := r.latestBuildPhase(ctx, &app)
	statusImage := r.latestSucceededBuildImage(ctx, &app)
	if statusImage == "" {
		statusImage = runtimeObs.Image
	}
	if statusImage == "" && app.Status.Image != "" {
		statusImage = app.Status.Image
	}

	phase := deriveApplicationPhase(runtimeObs.Ready, argoObs.Synced, buildPhase)
	cond := statusConditionForPhase(phase, runtimeObs.Ready, argoObs.Synced, argoObs.Found, runtimeObs.Found)
	_ = r.patchStatus(ctx, &app, phase, runtimeObs.URL, statusImage, runtimeObs.Ready, argoObs.Synced, buildPhase, cond)

	logger.Info("status", "phase", phase, "ready", runtimeObs.Ready, "synced", argoObs.Synced,
		"argoApp", k8s.ArgoApplicationName(app.Spec.Project, app.Name),
		"argoSync", argoObs.SyncStatus, "ksvcFound", runtimeObs.Found)

	return ctrl.Result{RequeueAfter: applicationRequeueInterval}, nil
}

func (r *ApplicationReconciler) validateApplication(ctx context.Context, app *sapv1alpha1.Application) error {
	expectedNS := k8s.ProjectNamespace(app.Spec.Project)
	if app.Namespace != expectedNS {
		return fmt.Errorf("metadata.namespace: expected %q for project %q", expectedNS, app.Spec.Project)
	}
	if app.Spec.Runtime != "http" {
		return fmt.Errorf("spec.runtime: only http is supported")
	}
	if app.Spec.Route != nil && len(app.Spec.Route.Hosts) > 0 {
		if err := validation.ValidateRouteHosts(ctx, r.Client, app.Namespace, app.Name, app.Spec.Route.Hosts); err != nil {
			return err
		}
	}
	if err := validation.ValidateTraffic(app.Spec.Traffic); err != nil {
		return err
	}
	return nil
}

func (r *ApplicationReconciler) reconcileDelete(ctx context.Context, app *sapv1alpha1.Application) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	if r.GitOps != nil && r.GitOps.Enabled() {
		if _, err := r.GitOps.RemoveApplication(ctx, app.Spec.Project, app.Name, app.Generation); err != nil {
			logger.Info("gitops remove on delete", "error", err.Error())
		}
	}
	return ctrl.Result{}, nil
}

// SetupApplicationReconciler registers the reconciler with the manager.
func SetupApplicationReconciler(mgr ctrl.Manager) error {
	gitClient, err := gitops.NewClient()
	if err != nil {
		setupLog := log.Log.WithName("application-setup")
		setupLog.Error(err, "GitOps client init failed; Application reconcile will skip deploy writes")
		gitClient = &gitops.Client{}
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&sapv1alpha1.Application{}).
		Complete(&ApplicationReconciler{Client: mgr.GetClient(), GitOps: gitClient})
}
