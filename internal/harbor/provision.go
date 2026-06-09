package harbor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Config for Harbor project provisioning.
type Config struct {
	BaseURL  string
	Username string
	Password string
	Enabled  bool
}

// ConfigFromEnv reads Harbor API settings.
func ConfigFromEnv() Config {
	url := strings.TrimRight(os.Getenv("SAP_HARBOR_URL"), "/")
	if url == "" {
		url = strings.TrimRight(os.Getenv("HARBOR_URL"), "/")
	}
	if url == "" {
		url = "http://harbor.candide.local"
	}
	user := os.Getenv("SAP_HARBOR_USER")
	if user == "" {
		user = os.Getenv("HARBOR_USER")
	}
	if user == "" {
		user = "admin"
	}
	pass := os.Getenv("SAP_HARBOR_PASSWORD")
	if pass == "" {
		pass = os.Getenv("HARBOR_PASSWORD")
	}
	return Config{
		BaseURL:  url,
		Username: user,
		Password: pass,
		Enabled:  pass != "",
	}
}

// ProjectName returns Harbor project for SAP project CR name.
func ProjectName(sapProject string) string {
	return "sap-" + sapProject
}

// EnsureProject creates sap-<project> in Harbor if missing.
func EnsureProject(ctx context.Context, cfg Config, sapProject string) error {
	if !cfg.Enabled {
		return nil
	}
	name := ProjectName(sapProject)
	client := &http.Client{Timeout: 30 * time.Second}
	getURL := fmt.Sprintf("%s/api/v2.0/projects/%s", cfg.BaseURL, name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(cfg.Username, cfg.Password)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("harbor get project: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("harbor get project %s: %s %s", name, resp.Status, strings.TrimSpace(string(body)))
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"project_name": name,
		"public":       false,
	})
	postURL := cfg.BaseURL + "/api/v2.0/projects"
	req, err = http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(cfg.Username, cfg.Password)
	resp, err = client.Do(req)
	if err != nil {
		return fmt.Errorf("harbor create project: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusConflict {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("harbor create project %s: %s %s", name, resp.Status, strings.TrimSpace(string(body)))
}
