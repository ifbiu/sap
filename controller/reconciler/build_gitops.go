package reconciler

import (
	"context"
	"fmt"
	"strings"

	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapbuild "github.com/candide/sap/controller/build"
	"github.com/candide/sap/internal/k8s"
)

func (r *BuildReconciler) applyArtifactGitOps(ctx context.Context, b *sapv1alpha1.Build, app *sapv1alpha1.Application, artifact sapbuild.Artifact) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	if err := validateBuildArtifactImage(app, artifact); err != nil {
		logger.Error(err, "reject build artifact image")
		return ctrl.Result{}, err
	}
	if app.Annotations["sap.io/function-runtime"] == sapv1alpha1.FunctionRuntimeWorker {
		logger.Info("worker function build complete; skipping HTTP GitOps artifact sync")
		_ = r.patchApplicationAfterBuild(ctx, app, artifact.Image, "Succeeded")
		_ = r.patchFunctionAfterBuild(ctx, b, artifact.Image, sapv1alpha1.FunctionPhaseActive)
		return ctrl.Result{}, nil
	}
	if r.GitOps == nil || !r.GitOps.Enabled() {
		logger.Info("gitops disabled; skipping artifact sync")
		_ = r.patchApplicationAfterBuild(ctx, app, artifact.Image, b.Status.Phase)
		_ = r.patchFunctionAfterBuild(ctx, b, artifact.Image, sapv1alpha1.FunctionPhaseActive)
		return ctrl.Result{}, nil
	}

	commit, err := r.GitOps.SyncArtifact(ctx, app, artifact)
	if err != nil {
		logger.Error(err, "artifact gitops sync")
		return ctrl.Result{RequeueAfter: buildRequeueInterval}, err
	}
	if commit != "" {
		logger.Info("artifact gitops commit", "commit", commit, "image", artifact.Image)
		_ = r.patchBuildArtifactGitOpsCommit(ctx, b, commit)
		_ = requestArgoHardRefresh(ctx, r.Client, app.Spec.Project, app.Name)
	}
	_ = r.patchApplicationAfterBuild(ctx, app, artifact.Image, "Succeeded")
	_ = r.patchFunctionAfterBuild(ctx, b, artifact.Image, sapv1alpha1.FunctionPhaseActive)
	return ctrl.Result{}, nil
}

func validateBuildArtifactImage(app *sapv1alpha1.Application, artifact sapbuild.Artifact) error {
	repo := k8s.HarborImageRepo(app.Spec.Project, app.Name)
	if strings.HasPrefix(artifact.Image, repo+":") || strings.HasPrefix(artifact.Image, repo+"@") {
		return nil
	}
	return fmt.Errorf("artifact image %q must be under project repository %q", artifact.Image, repo)
}

func (r *BuildReconciler) retryArtifactGitOps(ctx context.Context, b *sapv1alpha1.Build) (ctrl.Result, error) {
	raw := b.Annotations[sapbuild.ArtifactAnnotation]
	artifact, err := sapbuild.ParseArtifact(raw)
	if err != nil {
		return ctrl.Result{}, nil
	}
	var app sapv1alpha1.Application
	if err := r.Get(ctx, client.ObjectKey{Name: b.Spec.Application, Namespace: b.Namespace}, &app); err != nil {
		return ctrl.Result{}, err
	}
	return r.applyArtifactGitOps(ctx, b, &app, artifact)
}

func (r *BuildReconciler) patchBuildArtifactGitOpsCommit(ctx context.Context, b *sapv1alpha1.Build, commit string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Build{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(b), latest); err != nil {
			return err
		}
		if latest.Annotations == nil {
			latest.Annotations = map[string]string{}
		}
		latest.Annotations[sapbuild.ArtifactGitOpsCommitAnnotation] = commit
		return r.Update(ctx, latest)
	})
}

func (r *BuildReconciler) patchApplicationAfterBuild(ctx context.Context, app *sapv1alpha1.Application, image, buildPhase string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Application{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), latest); err != nil {
			return err
		}
		if buildPhase != "" {
			latest.Status.Build = buildPhase
		}
		if image != "" {
			latest.Status.Image = image
		}
		return r.Status().Update(ctx, latest)
	})
}

func (r *BuildReconciler) patchFunctionAfterBuild(ctx context.Context, b *sapv1alpha1.Build, image, phase string) error {
	functionName := ""
	if b.Labels != nil {
		functionName = b.Labels["sap.io/function"]
	}
	if functionName == "" {
		return nil
	}
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Function{}
		if err := r.Get(ctx, client.ObjectKey{Name: functionName, Namespace: b.Namespace}, latest); err != nil {
			return client.IgnoreNotFound(err)
		}
		if phase != "" {
			latest.Status.Phase = phase
		}
		if image != "" {
			latest.Status.Image = image
		}
		latest.Status.LatestBuild = b.Name
		return r.Status().Update(ctx, latest)
	})
}
