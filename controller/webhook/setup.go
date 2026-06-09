package webhook

import (
	"fmt"

	ctrl "sigs.k8s.io/controller-runtime"
)

// SetupAll registers Application and Knative admission webhooks.
func SetupAll(mgr ctrl.Manager) error {
	if err := SetupApplicationDefaulter(mgr); err != nil {
		return fmt.Errorf("application defaulter: %w", err)
	}
	if err := SetupApplicationValidator(mgr); err != nil {
		return fmt.Errorf("application validator: %w", err)
	}
	if err := SetupFunctionValidator(mgr); err != nil {
		return fmt.Errorf("function validator: %w", err)
	}
	if err := SetupScheduleValidator(mgr); err != nil {
		return fmt.Errorf("schedule validator: %w", err)
	}
	if err := SetupKnativeServiceValidator(mgr); err != nil {
		return fmt.Errorf("knative validator: %w", err)
	}
	if err := SetupCronJobValidator(mgr); err != nil {
		return fmt.Errorf("cronjob validator: %w", err)
	}
	return nil
}
