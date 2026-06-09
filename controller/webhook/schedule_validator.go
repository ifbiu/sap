package webhook

import (
	"context"
	"fmt"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// +kubebuilder:webhook:path=/validate-sap-ifbiu-com-v1alpha1-schedule,mutating=false,failurePolicy=fail,sideEffects=None,groups=sap.ifbiu.com,resources=schedules,verbs=create;update,versions=v1alpha1,name=vschedule.sap.ifbiu.com,admissionReviewVersions=v1

// ScheduleValidator validates Schedule CRs.
type ScheduleValidator struct {
	Client client.Client
}

var _ admission.CustomValidator = &ScheduleValidator{}

func (v *ScheduleValidator) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	s, ok := obj.(*sapv1alpha1.Schedule)
	if !ok {
		return nil, fmt.Errorf("expected Schedule, got %T", obj)
	}
	return nil, validateSchedule(s)
}

func (v *ScheduleValidator) ValidateUpdate(ctx context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	s, ok := newObj.(*sapv1alpha1.Schedule)
	if !ok {
		return nil, fmt.Errorf("expected Schedule, got %T", newObj)
	}
	return nil, validateSchedule(s)
}

func (v *ScheduleValidator) ValidateDelete(context.Context, runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func validateSchedule(s *sapv1alpha1.Schedule) error {
	switch scheduleTriggerType(s.Spec) {
	case sapv1alpha1.ScheduleTriggerCron:
		if !validScheduleCron(s.Spec.Cron) {
			return fmt.Errorf("spec.cron: must be a valid 5-field cron expression or supported macro")
		}
	case sapv1alpha1.ScheduleTriggerOnce:
		if s.Spec.RunAt == nil {
			return fmt.Errorf("spec.runAt: required when triggerType is Once")
		}
	case sapv1alpha1.ScheduleTriggerTimes:
		if len(s.Spec.RunTimes) == 0 {
			return fmt.Errorf("spec.runTimes: required when triggerType is Times")
		}
	default:
		return fmt.Errorf("spec.triggerType: must be Cron, Once, or Times")
	}
	if s.Spec.Timezone != "" {
		if _, err := time.LoadLocation(s.Spec.Timezone); err != nil {
			return fmt.Errorf("spec.timezone: %w", err)
		}
	}
	hasImage := s.Spec.Template != nil && strings.TrimSpace(s.Spec.Template.Image) != ""
	if !hasImage && strings.TrimSpace(s.Spec.ApplicationRef) == "" && strings.TrimSpace(s.Spec.FunctionRef) == "" {
		return fmt.Errorf("spec.template.image, spec.applicationRef, or spec.functionRef is required")
	}
	if strings.TrimSpace(s.Spec.ApplicationRef) != "" && strings.TrimSpace(s.Spec.FunctionRef) != "" {
		return fmt.Errorf("spec.applicationRef and spec.functionRef cannot both be set")
	}
	if s.Spec.JobTemplate != nil {
		if s.Spec.JobTemplate.TimeoutSeconds < 0 {
			return fmt.Errorf("spec.jobTemplate.timeoutSeconds must be >= 0")
		}
		if s.Spec.JobTemplate.Parallelism < 0 {
			return fmt.Errorf("spec.jobTemplate.parallelism must be >= 0")
		}
		if s.Spec.JobTemplate.BackoffLimit < 0 {
			return fmt.Errorf("spec.jobTemplate.backoffLimit must be >= 0")
		}
	}
	if s.Spec.Template != nil {
		for _, e := range s.Spec.Template.Env {
			if strings.TrimSpace(e.Name) == "" {
				return fmt.Errorf("spec.template.env.name is required")
			}
		}
		for _, sec := range s.Spec.Template.Secrets {
			if strings.TrimSpace(sec.Name) == "" {
				return fmt.Errorf("spec.template.secrets.name is required")
			}
		}
	}
	return nil
}

func scheduleTriggerType(spec sapv1alpha1.ScheduleSpec) string {
	if spec.TriggerType != "" {
		return spec.TriggerType
	}
	if spec.RunAt != nil {
		return sapv1alpha1.ScheduleTriggerOnce
	}
	if len(spec.RunTimes) > 0 {
		return sapv1alpha1.ScheduleTriggerTimes
	}
	return sapv1alpha1.ScheduleTriggerCron
}

func validScheduleCron(expr string) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return false
	}
	switch expr {
	case "@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly":
		return true
	}
	return len(strings.Fields(expr)) == 5
}

// SetupScheduleValidator registers the validating webhook.
func SetupScheduleValidator(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&sapv1alpha1.Schedule{}).
		WithValidator(&ScheduleValidator{Client: mgr.GetClient()}).
		Complete()
}
