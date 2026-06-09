package webhook

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// +kubebuilder:webhook:path=/mutate-sap-ifbiu-com-v1alpha1-application,mutating=true,failurePolicy=fail,sideEffects=None,groups=sap.ifbiu.com,resources=applications,verbs=create;update,versions=v1alpha1,name=mapplication.sap.ifbiu.com,admissionReviewVersions=v1

// ApplicationDefaulter injects standard SAP labels.
type ApplicationDefaulter struct{}

var _ admission.CustomDefaulter = &ApplicationDefaulter{}

// Default implements admission.CustomDefaulter.
func (d *ApplicationDefaulter) Default(_ context.Context, obj runtime.Object) error {
	app, ok := obj.(*sapv1alpha1.Application)
	if !ok {
		return fmt.Errorf("expected Application, got %T", obj)
	}
	if app.Labels == nil {
		app.Labels = map[string]string{}
	}
	if app.Spec.Project != "" {
		app.Labels["sap.io/project"] = app.Spec.Project
	}
	if app.Name != "" {
		app.Labels["sap.io/application"] = app.Name
	}
	if app.Spec.Runtime != "" {
		app.Labels["sap.io/runtime"] = app.Spec.Runtime
	}
	return nil
}

// SetupApplicationDefaulter registers the mutating webhook.
func SetupApplicationDefaulter(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&sapv1alpha1.Application{}).
		WithDefaulter(&ApplicationDefaulter{}).
		Complete()
}
