package observability

import (
	"fmt"

	"github.com/candide/sap/internal/k8s"
)

// TektonPipelineRunURL links to Tekton Dashboard for a PipelineRun (build failure triage).
func TektonPipelineRunURL(base, project, pipelineRun string) string {
	if pipelineRun == "" {
		return ""
	}
	ns := k8s.ProjectNamespace(project)
	return fmt.Sprintf("%s/#/namespaces/%s/pipelineruns/%s", base, ns, pipelineRun)
}
