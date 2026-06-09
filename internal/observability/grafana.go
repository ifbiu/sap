package observability

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

// GrafanaExploreURL builds an Explore deep link for Loki.
func GrafanaExploreURL(base, logql string) string {
	left := map[string]interface{}{
		"datasource": "Loki",
		"queries": []map[string]interface{}{
			{
				"refId": "A",
				"expr":  logql,
				"datasource": map[string]string{"type": "loki", "uid": "loki"},
			},
		},
		"range": map[string]string{
			"from": "now-1h",
			"to":   "now",
		},
	}
	b, _ := json.Marshal(left)
	return fmt.Sprintf("%s/explore?orgId=1&left=%s", base, url.QueryEscape(string(b)))
}

// GrafanaExploreURLSimple uses a compact left= format when JSON panes fail in older Grafana.
func GrafanaExploreURLSimple(base, logql string) string {
	// ["now-1h","now","Loki",{"expr":"..."}]
	payload := fmt.Sprintf(`["now-1h","now","Loki",{"expr":%q}]`, logql)
	return fmt.Sprintf("%s/explore?orgId=1&left=%s", base, url.QueryEscape(payload))
}

// PickGrafanaURL prefers the simple /explore URL form when both formats are configured.
func PickGrafanaURL(cfg Config, logql string) string {
	_ = time.Now() // reserved for time-bounded links later
	return GrafanaExploreURLSimple(cfg.GrafanaExternalURL, logql)
}
