package reconciler

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapbuild "github.com/candide/sap/controller/build"
	"github.com/candide/sap/controller/gitops"
)

const buildRequeueInterval = 15 * time.Second

var pipelineRunGVK = schema.GroupVersionKind{Group: "tekton.dev", Version: "v1", Kind: "PipelineRun"}

// BuildReconciler watches Build CRs and drives Tekton PipelineRuns.
// On Succeeded, syncs artifact image digest to deploy via GitOps; does not call Argo CD.
type BuildReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Tekton   sapbuild.Config
	GitOps   *gitops.Client
	Recorder record.EventRecorder
}

// Reconcile implements Build → PipelineRun → status + Artifact annotation.
func (r *BuildReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("kind", "Build", "namespacedName", req.NamespacedName)

	var b sapv1alpha1.Build
	if err := r.Get(ctx, req.NamespacedName, &b); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if r.Tekton.Disabled {
		logger.Info("build disabled via SAP_BUILD_DISABLED")
		return ctrl.Result{}, nil
	}

	appKey := client.ObjectKey{Name: b.Spec.Application, Namespace: b.Namespace}

	if b.Status.Phase == "Succeeded" {
		if b.Annotations == nil || b.Annotations[sapbuild.ArtifactGitOpsCommitAnnotation] == "" {
			return r.retryArtifactGitOps(ctx, &b)
		}
		return ctrl.Result{}, nil
	}
	if sapbuild.TerminalPhase(b.Status.Phase) {
		if b.Status.Phase == "Failed" {
			var app sapv1alpha1.Application
			if err := r.Get(ctx, appKey, &app); err == nil {
				_ = r.patchApplicationAfterBuild(ctx, &app, "", "Failed")
			}
			_ = r.patchFunctionAfterBuild(ctx, &b, "", sapv1alpha1.FunctionPhaseFailed)
		}
		return ctrl.Result{}, nil
	}

	var app sapv1alpha1.Application
	if err := r.Get(ctx, appKey, &app); err != nil {
		logger.Error(err, "load application")
		_ = r.patchBuildStatus(ctx, &b, "Failed", "", fmt.Sprintf("application %q not found", b.Spec.Application))
		return ctrl.Result{}, nil
	}

	pr := &unstructured.Unstructured{}
	pr.SetGroupVersionKind(pipelineRunGVK)
	prKey := client.ObjectKey{Name: b.Name, Namespace: b.Namespace}
	err := r.Get(ctx, prKey, pr)
	if apierrors.IsNotFound(err) {
		return r.createPipelineRun(ctx, &b, &app)
	}
	if err != nil {
		return ctrl.Result{}, err
	}

	state := sapbuild.ParsePipelineRunStatus(pr)
	switch state.Phase {
	case "Succeeded":
		return r.completeBuild(ctx, &b, &app, pr, state)
	case "Failed":
		_ = r.patchBuildStatus(ctx, &b, "Failed", pr.GetName(), state.Message)
		_ = r.patchApplicationAfterBuild(ctx, &app, "", "Failed")
		_ = r.patchFunctionAfterBuild(ctx, &b, "", sapv1alpha1.FunctionPhaseFailed)
		return ctrl.Result{}, nil
	case "Running":
		if b.Status.Phase != "Running" {
			_ = r.patchBuildStatus(ctx, &b, "Running", pr.GetName(), "PipelineRun executing")
		}
		return ctrl.Result{RequeueAfter: buildRequeueInterval}, nil
	default:
		if b.Status.Phase == "" {
			_ = r.patchBuildStatus(ctx, &b, "Pending", pr.GetName(), "PipelineRun created")
		}
		return ctrl.Result{RequeueAfter: buildRequeueInterval}, nil
	}
}

func (r *BuildReconciler) createPipelineRun(ctx context.Context, b *sapv1alpha1.Build, app *sapv1alpha1.Application) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	hasGit := r.hasGitCloneSecret(ctx, b.Namespace)
	buildArgs, err := r.projectBuildArgs(ctx, app.Spec.Project)
	if err != nil {
		return ctrl.Result{}, err
	}
	pr, err := sapbuild.RenderPipelineRun(r.Tekton, b, app, buildArgs, hasGit)
	if err != nil {
		_ = r.patchBuildStatus(ctx, b, "Failed", "", err.Error())
		return ctrl.Result{}, nil
	}
	if err := controllerutil.SetControllerReference(b, pr, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Create(ctx, pr); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return ctrl.Result{Requeue: true}, nil
		}
		_ = r.patchBuildStatus(ctx, b, "Failed", "", err.Error())
		return ctrl.Result{}, err
	}
	logger.Info("PipelineRun created", "pipelineRun", pr.GetName(), "namespace", pr.GetNamespace())
	_ = r.patchBuildStatus(ctx, b, "Pending", pr.GetName(), "PipelineRun created")
	return ctrl.Result{RequeueAfter: buildRequeueInterval}, nil
}

func (r *BuildReconciler) completeBuild(ctx context.Context, b *sapv1alpha1.Build, app *sapv1alpha1.Application, pr *unstructured.Unstructured, state sapbuild.PipelineRunState) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	image := state.Image
	if image == "" {
		image = sapbuild.FindImageFromPipelineRun(pr)
	}
	if image == "" {
		image = r.imageFromBuildPushTaskRun(ctx, pr)
	}
	if image == "" || !strings.Contains(image, "@sha256:") {
		_ = r.patchBuildStatus(ctx, b, "Failed", pr.GetName(), "build finished but image digest missing in PipelineRun results")
		return ctrl.Result{}, nil
	}

	revision := strings.TrimSpace(b.Spec.GitRevision)
	if revision == "" {
		revision = app.Spec.Source.Branch
	}
	artifact := sapbuild.Artifact{
		Application: app.Name,
		Project:     app.Spec.Project,
		Image:       image,
		GitRevision: revision,
		BuildName:   b.Name,
		BuildNS:     b.Namespace,
	}
	_ = r.patchBuildArtifact(ctx, b, artifact)
	if r.Recorder != nil {
		r.Recorder.Event(b, corev1.EventTypeNormal, "ArtifactProduced", artifact.String())
	}
	logger.Info("build succeeded", "image", image, "artifact", artifact.String())
	_ = r.patchBuildStatus(ctx, b, "Succeeded", pr.GetName(), "image pushed to Harbor", image)
	return r.applyArtifactGitOps(ctx, b, app, artifact)
}

func (r *BuildReconciler) patchBuildStatus(ctx context.Context, b *sapv1alpha1.Build, phase, pipelineRun, message string, image ...string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Build{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(b), latest); err != nil {
			return err
		}
		latest.Status.Phase = phase
		if pipelineRun != "" {
			latest.Status.PipelineRun = pipelineRun
		}
		if message != "" {
			latest.Status.Message = message
		}
		if len(image) > 0 && image[0] != "" {
			latest.Status.Image = image[0]
		}
		now := metav1.Now()
		if latest.Status.StartedAt == nil && (phase == "Pending" || phase == "Running") {
			latest.Status.StartedAt = &now
		}
		if phase == "Succeeded" || phase == "Failed" {
			latest.Status.FinishedAt = &now
		}
		return r.Status().Update(ctx, latest)
	})
}

func (r *BuildReconciler) patchBuildArtifact(ctx context.Context, b *sapv1alpha1.Build, artifact sapbuild.Artifact) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Build{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(b), latest); err != nil {
			return err
		}
		raw, err := artifact.JSON()
		if err != nil {
			return err
		}
		if latest.Annotations == nil {
			latest.Annotations = map[string]string{}
		}
		latest.Annotations[sapbuild.ArtifactAnnotation] = raw
		return r.Update(ctx, latest)
	})
}

func (r *BuildReconciler) imageFromBuildPushTaskRun(ctx context.Context, pr *unstructured.Unstructured) string {
	tr := &unstructured.Unstructured{}
	tr.SetGroupVersionKind(schema.GroupVersionKind{Group: "tekton.dev", Version: "v1", Kind: "TaskRun"})
	tr.SetName(pr.GetName() + "-build-push")
	tr.SetNamespace(pr.GetNamespace())
	if err := r.Get(ctx, client.ObjectKeyFromObject(tr), tr); err != nil {
		return ""
	}
	return sapbuild.ImageFromTaskRun(tr, sapbuild.FindParam(pr, "image-repo"))
}

func (r *BuildReconciler) hasGitCloneSecret(ctx context.Context, ns string) bool {
	secret := &corev1.Secret{}
	err := r.Get(ctx, client.ObjectKey{Name: "gitlab-clone", Namespace: ns}, secret)
	return err == nil
}

func (r *BuildReconciler) projectBuildArgs(ctx context.Context, projectName string) (map[string]string, error) {
	if strings.TrimSpace(projectName) == "" {
		return nil, nil
	}
	var project sapv1alpha1.Project
	if err := r.Get(ctx, client.ObjectKey{Name: projectName}, &project); err != nil {
		return nil, err
	}
	if project.Spec.Build == nil || len(project.Spec.Build.Args) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(project.Spec.Build.Args))
	for key, value := range project.Spec.Build.Args {
		out[key] = value
	}
	return out, nil
}

// SetupBuildReconciler registers the Build reconciler.
func SetupBuildReconciler(mgr ctrl.Manager) error {
	gitClient, err := gitops.NewClient()
	if err != nil {
		setupLog := log.Log.WithName("build-setup")
		setupLog.Error(err, "GitOps client init failed; artifact sync will be skipped")
		gitClient = &gitops.Client{}
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&sapv1alpha1.Build{}).
		Complete(&BuildReconciler{
			Client:   mgr.GetClient(),
			Scheme:   mgr.GetScheme(),
			Tekton:   sapbuild.ConfigFromEnv(),
			GitOps:   gitClient,
			Recorder: mgr.GetEventRecorderFor("sap-build-controller"),
		})
}
