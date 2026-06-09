package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/gitlab"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/dto"
	"github.com/candide/sap/internal/server/response"
)

type gitLabPushWebhook struct {
	ObjectKind string `json:"object_kind"`
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Project    struct {
		GitHTTPURL        string `json:"git_http_url"`
		HTTPURLToRepo     string `json:"http_url_to_repo"`
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
}

func gitClient() *gitlab.Client {
	return gitlab.NewClient(gitlab.LoadConfig())
}

// ListGitGroups GET /api/v1/git/groups
func (a *API) ListGitGroups(w http.ResponseWriter, r *http.Request) {
	gl := gitClient()
	if !gl.Enabled() {
		response.JSON(w, http.StatusOK, []dto.GitGroupResponse{})
		return
	}
	groups, err := gl.ListGroups()
	if err != nil {
		response.Error(w, http.StatusBadGateway, "GITLAB_ERROR", err.Error())
		return
	}
	out := make([]dto.GitGroupResponse, 0, len(groups))
	for _, g := range groups {
		out = append(out, dto.GitGroupResponse{
			ID:       g.ID,
			Name:     g.Name,
			Path:     g.Path,
			FullPath: g.FullPath,
		})
	}
	response.JSON(w, http.StatusOK, out)
}

// ListGitGroupProjects GET /api/v1/git/groups/{group}/projects
func (a *API) ListGitGroupProjects(w http.ResponseWriter, r *http.Request) {
	group := chi.URLParam(r, "group")
	gl := gitClient()
	if !gl.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "GITLAB_DISABLED",
			"未配置 SAP_GITLAB_TOKEN，无法列出 GitLab 项目")
		return
	}
	projects, err := gl.ListGroupProjects(group)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "GITLAB_ERROR", err.Error())
		return
	}
	out := make([]dto.GitProjectResponse, 0, len(projects))
	for _, p := range projects {
		out = append(out, gitProjectToDTO(&p))
	}
	response.JSON(w, http.StatusOK, out)
}

// GetGitProject GET /api/v1/git/groups/{group}/projects/{repo}
func (a *API) GetGitProject(w http.ResponseWriter, r *http.Request) {
	group := chi.URLParam(r, "group")
	repo := chi.URLParam(r, "repo")
	gl := gitClient()
	if !gl.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "GITLAB_DISABLED",
			"未配置 SAP_GITLAB_TOKEN")
		return
	}
	p, err := gl.GetProject(group, repo)
	if err == gitlab.ErrNotFound {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "gitlab project not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusBadGateway, "GITLAB_ERROR", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, gitProjectToDTO(p))
}

// HandleGitLabWebhook receives GitLab push events and triggers Function builds on the function source branch.
func (a *API) HandleGitLabWebhook(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	if secret := strings.TrimSpace(os.Getenv("SAP_GITLAB_WEBHOOK_SECRET")); secret != "" && r.Header.Get("X-Gitlab-Token") != secret {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid GitLab webhook token")
		return
	}
	var payload gitLabPushWebhook
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if payload.ObjectKind != "" && payload.ObjectKind != "push" {
		response.JSON(w, http.StatusAccepted, dto.GitLabWebhookResponse{Skipped: "not a push event"})
		return
	}
	branch := strings.TrimPrefix(payload.Ref, "refs/heads/")
	repoPath := payload.Project.PathWithNamespace
	if repoPath == "" {
		repoURL := firstNonEmptyStr(payload.Project.GitHTTPURL, payload.Project.HTTPURLToRepo)
		if path, ok := gitlab.ProjectPathFromGitURL(repoURL); ok {
			repoPath = path
		}
	}
	group, _, ok := splitGitProjectPath(repoPath)
	if !ok {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "cannot determine GitLab project path")
		return
	}
	project := group
	ns := k8s.ProjectNamespace(project)
	var funcs sapv1alpha1.FunctionList
	if err := a.Client.List(r.Context(), &funcs, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	builds := []dto.BuildResponse{}
	for i := range funcs.Items {
		fn := &funcs.Items[i]
		fnPath, ok := gitlab.ProjectPathFromGitURL(fn.Spec.Source.RepoURL)
		if !ok || fnPath != repoPath {
			continue
		}
		if branch != a.resolveFunctionGitBranch(fn, "") {
			continue
		}
		var app sapv1alpha1.Application
		if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: fn.Name}, &app); err != nil {
			continue
		}
		build, err := a.createFunctionBuild(r.Context(), fn, &app, project, defaultStr(payload.After, "main"))
		if err != nil {
			handleK8sError(w, err)
			return
		}
		_ = a.patchFunctionAfterPublish(r.Context(), fn, &app, build)
		builds = append(builds, buildToDTO(build))
	}
	response.JSON(w, http.StatusAccepted, dto.GitLabWebhookResponse{
		Project: project,
		Branch:  branch,
		Commit:  payload.After,
		Builds:  builds,
	})
}

// GetApplicationSourceStatus handles GET .../applications/{name}/source/status.
func (a *API) GetApplicationSourceStatus(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	var app sapv1alpha1.Application
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &app); err != nil {
		handleK8sError(w, err)
		return
	}

	gl := gitClient()
	check := gl.CheckSource(
		app.Spec.Source.GitURL,
		app.Spec.Source.Branch,
		project,
		name,
	)
	response.JSON(w, http.StatusOK, sourceCheckToDTO(check))
}

func gitProjectToDTO(p *gitlab.Project) dto.GitProjectResponse {
	cfg := gitlab.LoadConfig()
	return dto.GitProjectResponse{
		Name:          p.Name,
		Path:          p.Path,
		PathWithNS:    p.PathWithNS,
		HTTPURLToRepo: gitlab.NormalizeGitURL(p.HTTPURLToRepo, cfg),
		WebURL:        p.WebURL,
		DefaultBranch: p.DefaultBranch,
		EmptyRepo:     p.EmptyRepo,
	}
}

func sourceCheckToDTO(c gitlab.SourceCheck) dto.SourceStatusResponse {
	return dto.SourceStatusResponse{
		Ready:         c.Ready,
		Phase:         c.Phase,
		Message:       c.Message,
		Hint:          c.Hint,
		GitURL:        c.GitURL,
		Branch:        c.Branch,
		Group:         c.Group,
		Repo:          c.Repo,
		GitLabWebURL:  c.GitLabWebURL,
		GitLabEnabled: c.GitLabEnabled,
	}
}

func splitGitProjectPath(path string) (group, repo string, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[0], parts[len(parts)-1], true
}
