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

const cronJobValidatePath = "/validate-batch-v1-cronjob"

var cronJobGVK = schema.GroupVersionKind{
	Group:   "batch",
	Version: "v1",
	Kind:    "CronJob",
}

// CronJobValidator denies tenant writes to SAP-managed CronJobs.
type CronJobValidator struct {
	decoder *admission.Decoder
}

func (v *CronJobValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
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
	if obj.GroupVersionKind() != cronJobGVK {
		return admission.Allowed("not a CronJob")
	}
	labels := obj.GetLabels()
	if labels["sap.io/runtime"] == "cron" || labels["sap.io/schedule"] != "" {
		return admission.Denied("direct creation of SAP-managed CronJob is not allowed; create an SAP Schedule instead")
	}
	return admission.Allowed("unmanaged CronJob")
}

// SetupCronJobValidator registers the CronJob validating webhook handler.
func SetupCronJobValidator(mgr ctrl.Manager) error {
	decoder := admission.NewDecoder(mgr.GetScheme())
	handler := &CronJobValidator{decoder: decoder}
	mgr.GetWebhookServer().Register(cronJobValidatePath, &admission.Webhook{Handler: handler})
	return nil
}
