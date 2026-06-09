package webhook

import (
	"context"
	"net/http"

	admissionv1 "k8s.io/api/admission/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const knativeServiceValidatePath = "/validate-serving-knative-dev-v1-service"

var knativeServiceGVK = schema.GroupVersionKind{
	Group:   "serving.knative.dev",
	Version: "v1",
	Kind:    "Service",
}

// KnativeServiceValidator denies tenant creation of Knative Services.
type KnativeServiceValidator struct {
	decoder *admission.Decoder
}

// Handle processes admission requests for serving.knative.dev/v1 Service.
func (v *KnativeServiceValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	if req.Operation != admissionv1.Create {
		return admission.Allowed("operation not validated")
	}
	if IsPlatformUser(req.UserInfo) {
		return admission.Allowed("platform service account")
	}

	obj := &unstructured.Unstructured{}
	if err := v.decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	gvk := obj.GroupVersionKind()
	if gvk != knativeServiceGVK {
		return admission.Allowed("not a Knative Service")
	}

	return admission.Denied(
		"direct creation of serving.knative.dev/v1 Service is not allowed; create an SAP Application instead",
	)
}

// SetupKnativeServiceValidator registers the Knative validating webhook handler.
func SetupKnativeServiceValidator(mgr ctrl.Manager) error {
	decoder := admission.NewDecoder(mgr.GetScheme())
	handler := &KnativeServiceValidator{decoder: decoder}
	mgr.GetWebhookServer().Register(knativeServiceValidatePath, &admission.Webhook{Handler: handler})
	return nil
}

// KnativeServiceValidatePath returns the HTTP path for ValidatingWebhookConfiguration.
func KnativeServiceValidatePath() string {
	return knativeServiceValidatePath
}
