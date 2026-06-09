package observability

import (
	"strings"

	"github.com/candide/sap/internal/k8s"
)

// OperationLogQuery identifies Workflow pod logs for an AsyncOperation.
type OperationLogQuery struct {
	Project       string
	Namespace     string
	Operation     string
	Application   string
	OperationType string
}

// BuildOperationLogQL builds a Loki stream selector using SAP workflow labels.
func BuildOperationLogQL(q OperationLogQuery) string {
	ns := strings.TrimSpace(q.Namespace)
	if ns == "" {
		ns = k8s.ProjectNamespace(q.Project)
	}
	parts := []string{`namespace="` + ns + `"`}
	if p := strings.TrimSpace(q.Project); p != "" {
		parts = append(parts, `sap_io_project="`+p+`"`)
	}
	if o := strings.TrimSpace(q.Operation); o != "" {
		parts = append(parts, `sap_io_operation="`+o+`"`)
	}
	if app := strings.TrimSpace(q.Application); app != "" {
		parts = append(parts, `sap_io_application="`+app+`"`)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// OperationLogQLFallbacks returns progressively relaxed LogQL selectors.
func OperationLogQLFallbacks(q OperationLogQuery) []string {
	primary := BuildOperationLogQL(q)
	out := []string{primary}
	ns := strings.TrimSpace(q.Namespace)
	if ns == "" {
		ns = k8s.ProjectNamespace(q.Project)
	}
	if o := strings.TrimSpace(q.Operation); o != "" {
		out = append(out, `{namespace="`+ns+`", sap_io_operation="`+o+`"}`)
	}
	if app := strings.TrimSpace(q.Application); app != "" {
		out = append(out, `{namespace="`+ns+`", sap_io_application="`+app+`"}`)
	}
	if p := strings.TrimSpace(q.Project); p != "" {
		out = append(out, `{namespace="`+ns+`", sap_io_project="`+p+`"}`)
	}
	return dedupeStrings(out)
}

// OperationPodLabelSelectors returns Kubernetes label selectors to locate Workflow pods.
func OperationPodLabelSelectors(q OperationLogQuery, workflowName string) []map[string]string {
	out := make([]map[string]string, 0, 4)
	if o := strings.TrimSpace(q.Operation); o != "" {
		out = append(out, map[string]string{"sap.io/operation": o})
	}
	if wf := strings.TrimSpace(workflowName); wf != "" {
		out = append(out, map[string]string{"workflows.argoproj.io/workflow": wf})
	}
	if app := strings.TrimSpace(q.Application); app != "" {
		sel := map[string]string{"sap.io/application": app}
		if p := strings.TrimSpace(q.Project); p != "" {
			sel["sap.io/project"] = p
		}
		out = append(out, sel)
	}
	if p := strings.TrimSpace(q.Project); p != "" && strings.TrimSpace(q.Operation) != "" {
		sel := map[string]string{
			"sap.io/project":   p,
			"sap.io/operation": strings.TrimSpace(q.Operation),
		}
		if t := strings.TrimSpace(q.OperationType); t != "" {
			sel["sap.io/operation-type"] = t
		}
		out = append(out, sel)
	}
	return out
}

// OperationLogQL is kept for compatibility; prefer BuildOperationLogQL.
func OperationLogQL(project, operation string) string {
	return BuildOperationLogQL(OperationLogQuery{
		Project:   project,
		Operation: operation,
	})
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
