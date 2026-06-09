package reconciler

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

const (
	annotGitOpsCommit     = "sap.io/gitops-commit"
	annotGitOpsGeneration = "sap.io/gitops-generation"
)

func (r *ApplicationReconciler) patchStatus(ctx context.Context, app *sapv1alpha1.Application, phase, url, image string, ready, synced bool, buildPhase string, cond metav1.Condition) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Application{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), latest); err != nil {
			return err
		}
		latest.Status.Phase = phase
		latest.Status.URL = url
		if image != "" {
			latest.Status.Image = image
		}
		latest.Status.Ready = ready
		latest.Status.Synced = synced
		if buildPhase != "" {
			latest.Status.Build = buildPhase
		}
		setApplicationCondition(latest, cond)
		return r.Status().Update(ctx, latest)
	})
}

func statusConditionForPhase(phase string, ready, synced, argoFound, ksvcFound bool) metav1.Condition {
	switch phase {
	case "Building":
		return metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionFalse,
			Reason:             "Building",
			Message:            "Image build in progress",
			LastTransitionTime: metav1.Now(),
		}
	case "Active":
		return metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			Reason:             "Active",
			Message:            "Knative Service is ready and Argo CD application is synced",
			LastTransitionTime: metav1.Now(),
		}
	case "Failed":
		return failedCondition("reconcile failed")
	default:
		msg := "Waiting for Argo CD sync and Knative Service ready"
		if !argoFound {
			msg = "Argo CD Application not found (expected name sap-<project>-<app> in namespace argocd)"
		} else if !synced {
			msg = "Argo CD application is not Synced"
		} else if !ksvcFound {
			msg = "Knative Service not found in namespace"
		} else if !ready {
			msg = "Knative Service is not Ready"
		}
		return metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionFalse,
			Reason:             "Deploying",
			Message:            msg,
			LastTransitionTime: metav1.Now(),
		}
	}
}

func (r *ApplicationReconciler) patchGitOpsAnnotations(ctx context.Context, app *sapv1alpha1.Application, commit string, generation int64) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Application{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), latest); err != nil {
			return err
		}
		if latest.Annotations == nil {
			latest.Annotations = map[string]string{}
		}
		if commit != "" {
			latest.Annotations[annotGitOpsCommit] = commit
		}
		latest.Annotations[annotGitOpsGeneration] = fmt.Sprintf("%d", generation)
		return r.Update(ctx, latest)
	})
}

func setApplicationCondition(app *sapv1alpha1.Application, cond metav1.Condition) {
	cond.ObservedGeneration = app.Generation
	for i, c := range app.Status.Conditions {
		if c.Type == cond.Type {
			if c.Status == cond.Status && c.Reason == cond.Reason && c.Message == cond.Message {
				return
			}
			app.Status.Conditions[i] = cond
			return
		}
	}
	app.Status.Conditions = append(app.Status.Conditions, cond)
}

func failedCondition(msg string) metav1.Condition {
	return metav1.Condition{
		Type:               "Ready",
		Status:             metav1.ConditionFalse,
		Reason:             "ReconcileFailed",
		Message:            msg,
		LastTransitionTime: metav1.Now(),
	}
}

