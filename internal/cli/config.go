package cli

import (
	"os"
	"strings"
)

// Config holds API connection settings (env: SAP_API_URL, SAP_TOKEN).
type Config struct {
	BaseURL string
	Token   string
}

func LoadConfig() Config {
	base := strings.TrimRight(os.Getenv("SAP_API_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	token := os.Getenv("SAP_TOKEN")
	if token == "" {
		token = "dev-token"
	}
	return Config{BaseURL: base, Token: token}
}
