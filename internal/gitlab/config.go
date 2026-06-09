package gitlab

import (
	"os"
	"strings"
)

// Config for GitLab API proxy. Token stays on server only.
type Config struct {
	BaseURL string // e.g. http://gitlab.candide.local
	Token   string
	Enabled bool
}

func LoadConfig() Config {
	base := strings.TrimRight(os.Getenv("SAP_GITLAB_URL"), "/")
	if base == "" {
		base = "http://gitlab.candide.local"
	}
	token := os.Getenv("SAP_GITLAB_TOKEN")
	if token == "" {
		token = os.Getenv("GITLAB_TOKEN")
	}
	return Config{
		BaseURL: base,
		Token:   token,
		Enabled: token != "",
	}
}
