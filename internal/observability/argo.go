package observability

import (
	"fmt"
	"strings"
)

// ArgoWorkflowURL links to the Argo Workflows UI for a Workflow run.
func ArgoWorkflowURL(base, namespace, workflowName string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	workflowName = strings.TrimSpace(workflowName)
	namespace = strings.TrimSpace(namespace)
	if base == "" || workflowName == "" || namespace == "" {
		return ""
	}
	return fmt.Sprintf("%s/workflows/%s/%s", base, namespace, workflowName)
}
