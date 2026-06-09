package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls GitLab REST API v4.
type Client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: 15 * time.Second}}
}

type Group struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	FullPath string `json:"full_path"`
}

type Project struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	PathWithNS    string `json:"path_with_namespace"`
	HTTPURLToRepo string `json:"http_url_to_repo"`
	WebURL        string `json:"web_url"`
	DefaultBranch string `json:"default_branch"`
	EmptyRepo     bool   `json:"empty_repo"`
}

// FileAction is one desired file content in a GitLab commit.
type FileAction struct {
	Path    string
	Content string
}

type commitResponse struct {
	ID      string `json:"id"`
	ShortID string `json:"short_id"`
}

type branchResponse struct {
	Commit struct {
		ID string `json:"id"`
	} `json:"commit"`
}

type treeItem struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

type projectHook struct {
	URL string `json:"url"`
}

// SourceCheck is the result of pre-build Git source validation.
type SourceCheck struct {
	Ready         bool   `json:"ready"`
	Phase         string `json:"phase"`
	Message       string `json:"message"`
	Hint          string `json:"hint,omitempty"`
	GitURL        string `json:"gitUrl,omitempty"`
	Branch        string `json:"branch,omitempty"`
	Group         string `json:"group,omitempty"`
	Repo          string `json:"repo,omitempty"`
	GitLabWebURL  string `json:"gitlabWebUrl,omitempty"`
	GitLabEnabled bool   `json:"gitlabEnabled"`
}

func (c *Client) Enabled() bool { return c.cfg.Enabled }

func (c *Client) do(path string, out any) error {
	return c.doJSON(context.Background(), http.MethodGet, path, nil, out)
}

func (c *Client) doJSON(ctx context.Context, method, path string, payload any, out any) error {
	if !c.cfg.Enabled {
		return fmt.Errorf("gitlab integration disabled (set SAP_GITLAB_TOKEN)")
	}
	u := c.cfg.BaseURL + "/api/v4" + path
	var reqBody io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("PRIVATE-TOKEN", c.cfg.Token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	respBody, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("gitlab %s: %s", res.Status, strings.TrimSpace(string(respBody)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(respBody, out)
}

func (c *Client) doRaw(ctx context.Context, path string) ([]byte, error) {
	if !c.cfg.Enabled {
		return nil, fmt.Errorf("gitlab integration disabled (set SAP_GITLAB_TOKEN)")
	}
	u := c.cfg.BaseURL + "/api/v4" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.cfg.Token)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("gitlab %s: %s", res.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// ErrNotFound means GitLab project/group does not exist.
var ErrNotFound = fmt.Errorf("gitlab project not found")

// ListGroups returns accessible GitLab groups.
func (c *Client) ListGroups() ([]Group, error) {
	var out []Group
	if err := c.do("/groups?per_page=100&order_by=name", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListGroupProjects lists projects in a group path (namespace).
func (c *Client) ListGroupProjects(groupPath string) ([]Project, error) {
	enc := url.PathEscape(groupPath)
	var g Group
	if err := c.do("/groups/"+enc, &g); err != nil {
		return nil, err
	}
	var out []Project
	if err := c.do(fmt.Sprintf("/groups/%d/projects?per_page=100&simple=true&order_by=name", g.ID), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetProject looks up namespace/project.
func (c *Client) GetProject(groupPath, repoPath string) (*Project, error) {
	id := url.PathEscape(groupPath + "/" + repoPath)
	var p Project
	if err := c.do("/projects/"+id, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// EnsureProject returns namespace/project, creating it when missing.
func (c *Client) EnsureProject(ctx context.Context, groupPath, repoPath string) (*Project, error) {
	project, err := c.GetProject(groupPath, repoPath)
	if err == nil {
		return project, nil
	}
	if err != ErrNotFound {
		return nil, err
	}
	enc := url.PathEscape(groupPath)
	var group Group
	if err := c.doJSON(ctx, http.MethodGet, "/groups/"+enc, nil, &group); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"name":                   repoPath,
		"path":                   repoPath,
		"namespace_id":           group.ID,
		"visibility":             "private",
		"initialize_with_readme": true,
	}
	var created Project
	if err := c.doJSON(ctx, http.MethodPost, "/projects", payload, &created); err != nil {
		return nil, err
	}
	if created.PathWithNS == "" {
		return c.GetProject(groupPath, repoPath)
	}
	return &created, nil
}

// CommitFiles creates or updates files in one GitLab commit.
func (c *Client) CommitFiles(ctx context.Context, groupPath, repoPath, branch, message string, files []FileAction) (string, error) {
	if message == "" {
		message = "sap: save function workspace"
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no files to commit")
	}
	project, err := c.EnsureProject(ctx, groupPath, repoPath)
	if err != nil {
		return "", err
	}
	if branch == "" {
		branch = project.DefaultBranch
	}
	if branch == "" {
		branch = "main"
	}
	actions := make([]map[string]string, 0, len(files))
	for _, file := range files {
		path := strings.TrimSpace(file.Path)
		if path == "" {
			continue
		}
		action := "create"
		if c.fileExists(ctx, project.PathWithNS, path, branch) {
			action = "update"
		}
		actions = append(actions, map[string]string{
			"action":    action,
			"file_path": path,
			"content":   file.Content,
		})
	}
	if len(actions) == 0 {
		return "", fmt.Errorf("no valid files to commit")
	}
	payload := map[string]any{
		"branch":         branch,
		"commit_message": message,
		"actions":        actions,
	}
	var out commitResponse
	id := url.PathEscape(project.PathWithNS)
	if err := c.doJSON(ctx, http.MethodPost, "/projects/"+id+"/repository/commits", payload, &out); err != nil {
		return "", err
	}
	if out.ID != "" {
		return out.ID, nil
	}
	return out.ShortID, nil
}

// RepositoryFiles reads all blob files from a GitLab repository branch.
func (c *Client) RepositoryFiles(ctx context.Context, gitURL, branch string) ([]FileAction, string, error) {
	group, repo, ok := ParseGitURL(gitURL)
	if !ok {
		return nil, "", fmt.Errorf("cannot parse git url %q", gitURL)
	}
	project, err := c.GetProject(group, repo)
	if err != nil {
		return nil, "", err
	}
	if branch == "" {
		branch = project.DefaultBranch
	}
	if branch == "" {
		branch = "main"
	}
	projectID := url.PathEscape(project.PathWithNS)
	ref := url.QueryEscape(branch)
	commitSHA := ""
	var br branchResponse
	if err := c.doJSON(ctx, http.MethodGet, "/projects/"+projectID+"/repository/branches/"+url.PathEscape(branch), nil, &br); err == nil {
		commitSHA = br.Commit.ID
	}

	var files []FileAction
	for page := 1; ; page++ {
		var items []treeItem
		path := fmt.Sprintf("/projects/%s/repository/tree?recursive=true&per_page=100&page=%d&ref=%s", projectID, page, ref)
		if err := c.doJSON(ctx, http.MethodGet, path, nil, &items); err != nil {
			return nil, "", err
		}
		if len(items) == 0 {
			break
		}
		for _, item := range items {
			if item.Type != "blob" || strings.TrimSpace(item.Path) == "" {
				continue
			}
			raw, err := c.doRaw(ctx, "/projects/"+projectID+"/repository/files/"+url.PathEscape(item.Path)+"/raw?ref="+ref)
			if err != nil {
				return nil, "", err
			}
			files = append(files, FileAction{Path: item.Path, Content: string(raw)})
		}
		if len(items) < 100 {
			break
		}
	}
	return files, commitSHA, nil
}

// EnsureProjectHook creates a GitLab project push webhook when the same URL is absent.
func (c *Client) EnsureProjectHook(ctx context.Context, groupPath, repoPath, hookURL, token, branch string) error {
	hookURL = strings.TrimSpace(hookURL)
	if hookURL == "" {
		return fmt.Errorf("webhook url is required")
	}
	project, err := c.GetProject(groupPath, repoPath)
	if err != nil {
		return err
	}
	if branch == "" {
		branch = project.DefaultBranch
	}
	if branch == "" {
		branch = "main"
	}
	projectID := url.PathEscape(project.PathWithNS)
	var hooks []projectHook
	if err := c.doJSON(ctx, http.MethodGet, "/projects/"+projectID+"/hooks?per_page=100", nil, &hooks); err != nil {
		return err
	}
	for _, hook := range hooks {
		if strings.TrimRight(hook.URL, "/") == strings.TrimRight(hookURL, "/") {
			return nil
		}
	}
	payload := map[string]any{
		"url":                       hookURL,
		"push_events":               true,
		"push_events_branch_filter": branch,
		"enable_ssl_verification":   false,
	}
	if token != "" {
		payload["token"] = token
	}
	return c.doJSON(ctx, http.MethodPost, "/projects/"+projectID+"/hooks", payload, nil)
}

func (c *Client) fileExists(ctx context.Context, pathWithNamespace, filePath, branch string) bool {
	id := url.PathEscape(pathWithNamespace)
	file := url.PathEscape(filePath)
	ref := url.QueryEscape(branch)
	err := c.doJSON(ctx, http.MethodGet, "/projects/"+id+"/repository/files/"+file+"?ref="+ref, nil, nil)
	return err == nil
}

// ProjectPathFromGitURL returns the GitLab namespace/project path (e.g. myteam/demo).
func ProjectPathFromGitURL(gitURL string) (path string, ok bool) {
	u := strings.TrimSpace(gitURL)
	u = strings.TrimSuffix(u, ".git")
	if u == "" {
		return "", false
	}
	var p string
	if strings.Contains(u, "://") {
		parsed, err := url.Parse(u)
		if err != nil {
			return "", false
		}
		p = strings.Trim(parsed.Path, "/")
	} else {
		p = strings.Trim(u, "/")
	}
	if p == "" || !strings.Contains(p, "/") {
		return "", false
	}
	return p, true
}

// DeleteProject removes a GitLab project by namespace path.
func (c *Client) DeleteProject(pathWithNamespace string) error {
	if !c.cfg.Enabled {
		return fmt.Errorf("gitlab integration disabled (set SAP_GITLAB_TOKEN)")
	}
	id := url.PathEscape(pathWithNamespace)
	u := c.cfg.BaseURL + "/api/v4/projects/" + id
	req, err := http.NewRequest(http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("PRIVATE-TOKEN", c.cfg.Token)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("gitlab %s: %s", res.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// ParseGitURL extracts group and repo from common GitLab HTTP(S) URLs.
func ParseGitURL(gitURL string) (group, repo string, ok bool) {
	u := strings.TrimSpace(gitURL)
	u = strings.TrimSuffix(u, ".git")
	if u == "" {
		return "", "", false
	}
	if strings.Contains(u, "://") {
		parsed, err := url.Parse(u)
		if err != nil {
			return "", "", false
		}
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		if len(parts) >= 2 {
			return parts[0], parts[len(parts)-1], true
		}
		return "", "", false
	}
	parts := strings.Split(u, "/")
	if len(parts) >= 2 {
		return parts[0], parts[1], true
	}
	return "", "", false
}

// CheckSource validates repo before deploy (API only, not Controller).
func (c *Client) CheckSource(gitURL, branch, sapProject, appName string) SourceCheck {
	out := SourceCheck{
		GitURL:        gitURL,
		Branch:        branch,
		GitLabEnabled: c.cfg.Enabled,
	}
	if branch == "" {
		out.Branch = "main"
	}
	if gitURL == "" {
		out.Phase = "missing_url"
		out.Message = "未配置源码仓库地址"
		out.Hint = "在应用设置中填写 Git 仓库 URL，或创建应用时选择 GitLab 项目。"
		return out
	}
	group, repo, ok := ParseGitURL(gitURL)
	if !ok {
		out.Phase = "invalid_url"
		out.Message = "无法解析 Git 仓库地址"
		out.Hint = "示例：http://gitlab.candide.local/myteam/myapp.git"
		return out
	}
	out.Group = group
	out.Repo = repo

	if !c.cfg.Enabled {
		out.Phase = "unconfigured"
		out.Ready = true // cannot verify; allow deploy with warning
		out.Message = "平台未配置 GitLab Token，无法校验仓库"
		out.Hint = "请确认仓库已存在且 main 分支有代码后再部署；或联系管理员配置 SAP_GITLAB_TOKEN。"
		return out
	}

	proj, err := c.GetProject(group, repo)
	if err == ErrNotFound {
		out.Phase = "not_found"
		out.Message = fmt.Sprintf("GitLab 上不存在仓库 %s/%s", group, repo)
		out.Hint = fmt.Sprintf(
			"请先在 GitLab 创建项目并推送代码（含 Dockerfile），再点击部署。可参考：make seed-hello-http GITLAB_PROJECT=%s/%s",
			sapProject, appName,
		)
		out.GitLabWebURL = fmt.Sprintf("%s/%s/%s", c.cfg.BaseURL, group, repo)
		return out
	}
	if err != nil {
		out.Phase = "error"
		out.Message = "无法连接 GitLab：" + err.Error()
		out.Hint = "检查 GitLab 是否可达，或稍后重试。"
		return out
	}

	out.GitLabWebURL = proj.WebURL
	if proj.EmptyRepo {
		out.Phase = "empty"
		out.Message = "仓库已创建但尚无提交（空仓库）"
		out.Hint = "请先在本地提交并 push 至少一个包含 Dockerfile 的 main 分支，再部署。空仓库会导致构建在 git-clone 阶段失败。"
		return out
	}

	// Branch check: compare with default or assume main exists if same as default
	want := out.Branch
	if want == "" {
		want = proj.DefaultBranch
		out.Branch = want
	}
	if proj.DefaultBranch != "" && want != proj.DefaultBranch {
		// GitLab API branch existence check is optional; soft warn only
		out.Phase = "branch_warn"
		out.Ready = true
		out.Message = fmt.Sprintf("将使用分支 %q（仓库默认分支为 %q）", want, proj.DefaultBranch)
		out.Hint = "若分支不存在，构建仍会失败；请确认已 push 该分支。"
		return out
	}

	out.Phase = "ready"
	out.Ready = true
	out.Message = "源码仓库可构建"
	out.Hint = "可以发起部署；请确保 Dockerfile 在仓库根目录或 Application 中配置了 subPath。"
	return out
}
