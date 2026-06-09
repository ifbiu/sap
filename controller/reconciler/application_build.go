package reconciler

import (
	"context"
	"sort"
	"time"

	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// latestBuildPhase returns the most recent Build.status.phase for an Application.
func (r *ApplicationReconciler) latestBuildPhase(ctx context.Context, app *sapv1alpha1.Application) string {
	var list sapv1alpha1.BuildList
	if err := r.List(ctx, &list, client.InNamespace(app.Namespace)); err != nil {
		return ""
	}
	var candidates []sapv1alpha1.Build
	for i := range list.Items {
		if list.Items[i].Spec.Application == app.Name {
			candidates = append(candidates, list.Items[i])
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Slice(candidates, func(i, j int) bool {
		ti := buildObservedTime(candidates[i])
		tj := buildObservedTime(candidates[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return candidates[i].Name > candidates[j].Name
	})
	return candidates[0].Status.Phase
}

// latestSucceededBuildImage returns image digest from the newest Succeeded Build.
func (r *ApplicationReconciler) latestSucceededBuildImage(ctx context.Context, app *sapv1alpha1.Application) string {
	var list sapv1alpha1.BuildList
	if err := r.List(ctx, &list, client.InNamespace(app.Namespace)); err != nil {
		return ""
	}
	var candidates []sapv1alpha1.Build
	for i := range list.Items {
		b := &list.Items[i]
		if b.Spec.Application == app.Name && b.Status.Phase == "Succeeded" && b.Status.Image != "" {
			candidates = append(candidates, *b)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Slice(candidates, func(i, j int) bool {
		ti := buildObservedTime(candidates[i])
		tj := buildObservedTime(candidates[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return candidates[i].Name > candidates[j].Name
	})
	return candidates[0].Status.Image
}

func buildObservedTime(b sapv1alpha1.Build) time.Time {
	if b.Status.StartedAt != nil && !b.Status.StartedAt.IsZero() {
		return b.Status.StartedAt.Time
	}
	if b.Status.FinishedAt != nil && !b.Status.FinishedAt.IsZero() {
		return b.Status.FinishedAt.Time
	}
	return b.CreationTimestamp.Time
}

func (r *ApplicationReconciler) patchApplicationBuildAndImage(ctx context.Context, app *sapv1alpha1.Application, buildPhase, image string) error {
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
