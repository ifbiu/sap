package observability

import (
	"fmt"

	"github.com/candide/sap/internal/k8s"
)

// ApplicationLogQL returns a LogQL stream selector for an application workload.
// Alloy copies the pod label sap.io/application → sap_io_application on ingest.
// LogQL does not allow "{...} or {...}" between two stream selectors (Loki parse error).
func ApplicationLogQL(project, application string) string {
	ns := k8s.ProjectNamespace(project)
	return fmt.Sprintf(`{namespace="%s", sap_io_application="%s"}`, ns, application)
}

// PipelineRunLogQL returns a LogQL selector for a Tekton PipelineRun.
func PipelineRunLogQL(project, pipelineRun string) string {
	ns := k8s.ProjectNamespace(project)
	return fmt.Sprintf(`{namespace="%s", tekton_dev_pipelineRun="%s"}`, ns, pipelineRun)
}

// ScheduleLogQL returns a LogQL stream selector for a cron Schedule workload.
func ScheduleLogQL(project, schedule string) string {
	ns := k8s.ProjectNamespace(project)
	return fmt.Sprintf(`{namespace="%s", sap_io_schedule="%s"}`, ns, schedule)
}

// FunctionLogQL returns a LogQL selector for Worker function jobs.
func FunctionLogQL(project, function string) string {
	ns := k8s.ProjectNamespace(project)
	return fmt.Sprintf(`{namespace="%s", sap_io_function="%s"}`, ns, function)
}

