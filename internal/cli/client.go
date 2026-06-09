package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client calls sap-api-server REST endpoints.
type Client struct {
	cfg    Config
	http   *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{Timeout: 60 * time.Second},
	}
}

type apiError struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

func (c *Client) do(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	url := c.cfg.BaseURL + path
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var ae apiError
		_ = json.Unmarshal(data, &ae)
		msg := ae.Message
		if msg == "" {
			msg = ae.Error
		}
		if msg == "" {
			msg = strings.TrimSpace(string(data))
		}
		if msg == "" {
			msg = res.Status
		}
		return fmt.Errorf("%s: %s", res.Status, msg)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Build is the API view of a Build CR.
type Build struct {
	Name        string `json:"name"`
	Application string `json:"application"`
	Phase       string `json:"phase,omitempty"`
	Image       string `json:"image,omitempty"`
	GitRevision string `json:"gitRevision,omitempty"`
}

// Application is a subset of the application DTO.
type Application struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Phase   string `json:"phase,omitempty"`
	URL     string `json:"url,omitempty"`
	Build   string `json:"build,omitempty"`
	Ready   bool   `json:"ready"`
	Synced  bool   `json:"synced"`
}

// Project is the API view of a Project.
type Project struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Phase       string `json:"phase,omitempty"`
}

func (c *Client) Health() error {
	var out struct {
		Status string `json:"status"`
	}
	if err := c.do(http.MethodGet, "/health", nil, &out); err != nil {
		return err
	}
	if out.Status != "ok" {
		return fmt.Errorf("unexpected health status: %q", out.Status)
	}
	return nil
}

func (c *Client) ListProjects() ([]Project, error) {
	var out []Project
	err := c.do(http.MethodGet, "/api/v1/projects", nil, &out)
	return out, err
}

func (c *Client) ListApplications(project string) ([]Application, error) {
	var out []Application
	path := fmt.Sprintf("/api/v1/projects/%s/applications", project)
	err := c.do(http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) GetApplication(project, name string) (*Application, error) {
	var out Application
	path := fmt.Sprintf("/api/v1/projects/%s/applications/%s", project, name)
	if err := c.do(http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateBuild triggers POST .../builds (same as console「部署」).
func (c *Client) CreateBuild(project, app, gitRevision string) (*Build, error) {
	body := map[string]string{}
	if gitRevision != "" {
		body["gitRevision"] = gitRevision
	}
	var out Build
	path := fmt.Sprintf("/api/v1/projects/%s/applications/%s/builds", project, app)
	if err := c.do(http.MethodPost, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListBuilds(project, app string) ([]Build, error) {
	var out []Build
	path := fmt.Sprintf("/api/v1/projects/%s/applications/%s/builds", project, app)
	err := c.do(http.MethodGet, path, nil, &out)
	return out, err
}

type LogsLink struct {
	LogQL       string `json:"logql"`
	GrafanaURL  string `json:"grafanaUrl"`
	TektonURL   string `json:"tektonUrl,omitempty"`
	PipelineRun string `json:"pipelineRun,omitempty"`
	Namespace   string `json:"namespace"`
}

type LogsResponse struct {
	LogQL      string    `json:"logql"`
	GrafanaURL string    `json:"grafanaUrl"`
	Lines      []LogLine `json:"lines"`
}

type LogLine struct {
	Timestamp string `json:"timestamp"`
	Line      string `json:"line"`
}

func (c *Client) GetLogsLink(project, app string) (*LogsLink, error) {
	var out LogsLink
	path := fmt.Sprintf("/api/v1/projects/%s/applications/%s/logs/link", project, app)
	if err := c.do(http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetLogs(project, app string, tail int) (*LogsResponse, error) {
	var out LogsResponse
	path := fmt.Sprintf("/api/v1/projects/%s/applications/%s/logs?tail=%d", project, app, tail)
	if err := c.do(http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
