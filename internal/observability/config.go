package observability

import (
	"os"
	"strings"
)

// Config holds observability integration endpoints (Grafana, Loki, Tekton, Argo Workflows).
type Config struct {
	LokiQueryURL        string
	GrafanaExternalURL  string
	TektonDashboardURL  string
	ArgoWorkflowsURL    string
}

func LoadConfig() Config {
	return Config{
		LokiQueryURL: strings.TrimRight(envOr("SAP_LOKI_QUERY_URL",
			"http://loki-gateway.monitoring.svc.cluster.local"), "/"),
		GrafanaExternalURL: strings.TrimRight(envOr("SAP_GRAFANA_URL",
			"http://grafana.candide.local"), "/"),
		TektonDashboardURL: strings.TrimRight(envOr("SAP_TEKTON_DASHBOARD_URL",
			"http://tekton.candide.local"), "/"),
		ArgoWorkflowsURL: strings.TrimRight(envOr("SAP_ARGO_WORKFLOWS_URL",
			"http://workflows.candide.local"), "/"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
