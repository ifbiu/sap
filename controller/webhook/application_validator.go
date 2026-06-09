package webhook

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/validation"
)

// +kubebuilder:webhook:path=/validate-sap-ifbiu-com-v1alpha1-application,mutating=false,failurePolicy=fail,sideEffects=None,groups=sap.ifbiu.com,resources=applications,verbs=create;update,versions=v1alpha1,name=vapplication.sap.ifbiu.com,admissionReviewVersions=v1

// ApplicationValidator validates Application CRs.
type ApplicationValidator struct {
	Client client.Client
}

var _ admission.CustomValidator = &ApplicationValidator{}

// ValidateCreate implements admission.CustomValidator.
func (v *ApplicationValidator) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	app, ok := obj.(*sapv1alpha1.Application)
	if !ok {
		return nil, fmt.Errorf("expected Application, got %T", obj)
	}
	return nil, validateApplication(ctx, v.Client, app)
}

// ValidateUpdate implements admission.CustomValidator.
func (v *ApplicationValidator) ValidateUpdate(ctx context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	app, ok := newObj.(*sapv1alpha1.Application)
	if !ok {
		return nil, fmt.Errorf("expected Application, got %T", newObj)
	}
	return nil, validateApplication(ctx, v.Client, app)
}

// ValidateDelete implements admission.CustomValidator.
func (v *ApplicationValidator) ValidateDelete(context.Context, runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func validateApplication(ctx context.Context, c client.Client, app *sapv1alpha1.Application) error {
	if app.Spec.Runtime != "http" {
		return fmt.Errorf("spec.runtime: only %q is allowed, got %q", "http", app.Spec.Runtime)
	}
	if app.Spec.Route != nil && len(app.Spec.Route.Hosts) > 0 {
		if err := validation.ValidateRouteHosts(ctx, c, app.Namespace, app.Name, app.Spec.Route.Hosts); err != nil {
			return err
		}
	}
	if err := validation.ValidateTraffic(app.Spec.Traffic); err != nil {
		return err
	}
	return nil
}

// SetupApplicationValidator registers the validating webhook.
func SetupApplicationValidator(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&sapv1alpha1.Application{}).
		WithValidator(&ApplicationValidator{Client: mgr.GetClient()}).
		Complete()
}
