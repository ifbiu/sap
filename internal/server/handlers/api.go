package handlers

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapruntime "github.com/candide/sap/controller/runtime"
	"github.com/candide/sap/controller/runtime/mapper"
	fnlang "github.com/candide/sap/internal/functions"
	"github.com/candide/sap/internal/gitlab"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/business"
	"github.com/candide/sap/internal/server/cleanup"
	"github.com/candide/sap/internal/server/dto"
	"github.com/candide/sap/internal/server/response"
)

// API holds Kubernetes client for CRUD handlers.
type API struct {
	Client client.Client
}

const (
	applicationConfigFilesAnnotation    = "sap.io/config-files"
	applicationConfigRevisionAnnotation = "sap.io/config-revision"
)

type applicationConfigFileRef struct {
	ConfigMap string `json:"configMap"`
	Key       string `json:"key"`
	MountPath string `json:"mountPath"`
}

// NewAPI creates handlers; if cl is nil, CRUD returns 503.
func NewAPI(cl client.Client) *API {
	return &API{Client: cl}
}

func (a *API) requireClient(w http.ResponseWriter) bool {
	if a.Client != nil {
		return true
	}
	response.Error(w, http.StatusServiceUnavailable, "K8S_UNAVAILABLE",
		"kubernetes client not configured (check KUBECONFIG)")
	return false
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func handleK8sError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	switch {
	case apierrors.IsNotFound(err):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case apierrors.IsAlreadyExists(err):
		response.Error(w, http.StatusConflict, "ALREADY_EXISTS", err.Error())
	case apierrors.IsInvalid(err):
		response.Error(w, http.StatusBadRequest, "INVALID", err.Error())
	default:
		response.Error(w, http.StatusInternalServerError, "K8S_ERROR", err.Error())
	}
}

func projectFromDTO(req dto.CreateProjectRequest) *sapv1alpha1.Project {
	p := &sapv1alpha1.Project{
		Spec: sapv1alpha1.ProjectSpec{
			DisplayName: req.DisplayName,
			Domain:      req.Domain,
		},
	}
	if req.Quota != nil {
		p.Spec.Quota = &sapv1alpha1.ProjectQuota{
			CPU:             req.Quota.CPU,
			Memory:          req.Quota.Memory,
			MaxApplications: req.Quota.MaxApplications,
		}
	}
	if req.Build != nil {
		p.Spec.Build = projectBuildFromDTO(req.Build)
	}
	return p
}

func projectToDTO(p *sapv1alpha1.Project, counts projectResourceCounts) dto.ProjectResponse {
	return dto.ProjectResponse{
		Name:        p.Name,
		DisplayName: p.Spec.DisplayName,
		Domain:      p.Spec.Domain,
		Phase:       p.Status.Phase,
		Namespace:   p.Status.Namespace,
		Build:       projectBuildToDTO(p.Spec.Build),
		Counts: dto.ProjectCountsDTO{
			Applications: counts.Applications,
			Functions:    counts.Functions,
			Schedules:    counts.Schedules,
			Builds:       counts.Builds,
		},
		CanDelete: totalProjectResources(counts) == 0,
	}
}

func projectBuildFromDTO(in *dto.ProjectBuildDTO) *sapv1alpha1.ProjectBuild {
	if in == nil || len(in.Args) == 0 {
		return nil
	}
	out := &sapv1alpha1.ProjectBuild{Args: map[string]string{}}
	for k, v := range in.Args {
		out.Args[k] = v
	}
	return out
}

func projectBuildToDTO(in *sapv1alpha1.ProjectBuild) *dto.ProjectBuildDTO {
	if in == nil || len(in.Args) == 0 {
		return nil
	}
	out := &dto.ProjectBuildDTO{Args: map[string]string{}}
	for k, v := range in.Args {
		out.Args[k] = v
	}
	return out
}

func normalizeProjectBuild(in *dto.ProjectBuildDTO) (*sapv1alpha1.ProjectBuild, error) {
	if in == nil || len(in.Args) == 0 {
		return nil, nil
	}
	out := &sapv1alpha1.ProjectBuild{Args: map[string]string{}}
	for rawKey, value := range in.Args {
		key := strings.TrimSpace(rawKey)
		if key == "" {
			return nil, fmt.Errorf("build arg name is required")
		}
		if errs := k8svalidation.IsEnvVarName(key); len(errs) > 0 {
			return nil, fmt.Errorf("invalid build arg %q: %s", key, strings.Join(errs, "; "))
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return nil, fmt.Errorf("build arg %q contains an unsupported newline or NUL character", key)
		}
		out.Args[key] = value
	}
	if len(out.Args) == 0 {
		return nil, nil
	}
	return out, nil
}

func applicationToDTO(app *sapv1alpha1.Application) dto.ApplicationResponse {
	out := dto.ApplicationResponse{
		Name:    app.Name,
		Project: app.Spec.Project,
		Runtime: app.Spec.Runtime,
		Phase:   app.Status.Phase,
		URL:     app.Status.URL,
		Image:   firstNonEmptyStr(app.Status.Image, app.Spec.Image),
		Build:   app.Status.Build,
		Ready:   app.Status.Ready,
		Synced:  app.Status.Synced,
		Port:    app.Spec.Port,
	}
	out.Source = &dto.SourceDTO{
		GitURL:     app.Spec.Source.GitURL,
		Branch:     app.Spec.Source.Branch,
		SubPath:    app.Spec.Source.SubPath,
		Dockerfile: app.Spec.Source.Dockerfile,
	}
	if app.Spec.Scaling != nil {
		out.Scaling = &dto.ScalingDTO{
			MinScale:          app.Spec.Scaling.MinScale,
			MaxScale:          app.Spec.Scaling.MaxScale,
			TargetConcurrency: app.Spec.Scaling.TargetConcurrency,
		}
	}
	if app.Spec.Route != nil {
		out.Route = &dto.RouteDTO{
			Hosts: append([]string(nil), app.Spec.Route.Hosts...),
			Paths: append([]string(nil), app.Spec.Route.Paths...),
		}
	}
	if app.Spec.Resources != nil {
		out.Resources = &dto.ResourceRequirementsDTO{
			CPU:    app.Spec.Resources.CPU,
			Memory: app.Spec.Resources.Memory,
		}
	}
	out.HealthChecks = healthChecksToDTO(app.Spec.HealthChecks)
	return out
}

func healthChecksToDTO(in *sapv1alpha1.HealthChecks) *dto.HealthChecksDTO {
	if in == nil {
		return nil
	}
	out := &dto.HealthChecksDTO{
		Readiness: probeToDTO(in.Readiness),
		Liveness:  probeToDTO(in.Liveness),
	}
	if out.Readiness == nil && out.Liveness == nil {
		return nil
	}
	return out
}

func probeToDTO(in *sapv1alpha1.ProbeSpec) *dto.ProbeDTO {
	if in == nil {
		return nil
	}
	return &dto.ProbeDTO{
		Type:                in.Type,
		Path:                in.Path,
		Port:                in.Port,
		InitialDelaySeconds: in.InitialDelaySeconds,
		PeriodSeconds:       in.PeriodSeconds,
		TimeoutSeconds:      in.TimeoutSeconds,
		FailureThreshold:    in.FailureThreshold,
	}
}

func healthChecksFromDTO(in *dto.HealthChecksDTO) *sapv1alpha1.HealthChecks {
	if in == nil {
		return nil
	}
	out := &sapv1alpha1.HealthChecks{
		Readiness: probeFromDTO(in.Readiness),
		Liveness:  probeFromDTO(in.Liveness),
	}
	if out.Readiness == nil && out.Liveness == nil {
		return nil
	}
	return out
}

func probeFromDTO(in *dto.ProbeDTO) *sapv1alpha1.ProbeSpec {
	if in == nil {
		return nil
	}
	return &sapv1alpha1.ProbeSpec{
		Type:                in.Type,
		Path:                in.Path,
		Port:                in.Port,
		InitialDelaySeconds: in.InitialDelaySeconds,
		PeriodSeconds:       in.PeriodSeconds,
		TimeoutSeconds:      in.TimeoutSeconds,
		FailureThreshold:    in.FailureThreshold,
	}
}

func functionToDTO(project string, fn *sapv1alpha1.Function) dto.FunctionResponse {
	out := dto.FunctionResponse{
		Name:         fn.Name,
		Project:      project,
		Language:     fn.Spec.Language,
		Runtime:      fn.Spec.Runtime,
		Phase:        defaultStr(fn.Status.Phase, sapv1alpha1.FunctionPhaseDraft),
		Image:        fn.Status.Image,
		URL:          fn.Status.URL,
		LatestBuild:  fn.Status.LatestBuild,
		CommitSHA:    fn.Status.CommitSHA,
		Entrypoint:   fn.Spec.Entrypoint,
		ScheduleRefs: append([]string(nil), fn.Spec.ScheduleRefs...),
		Source: dto.FunctionSourceDTO{
			Mode:    fn.Spec.Source.Mode,
			RepoURL: fn.Spec.Source.RepoURL,
			Branch:  fn.Spec.Source.Branch,
			Path:    fn.Spec.Source.Path,
		},
	}
	if fn.Spec.Build != nil {
		out.Build = &dto.FunctionBuildDTO{Strategy: fn.Spec.Build.Strategy}
	}
	if fn.Spec.Route != nil {
		out.Route = &dto.RouteDTO{
			Hosts: append([]string(nil), fn.Spec.Route.Hosts...),
			Paths: append([]string(nil), fn.Spec.Route.Paths...),
		}
	}
	return out
}

func (a *API) functionObservedDTO(ctx context.Context, project string, fn *sapv1alpha1.Function) dto.FunctionResponse {
	out := functionToDTO(project, fn)
	if latest := a.latestFunctionBuild(ctx, fn.Namespace, fn.Name); latest != nil {
		out.LatestBuild = latest.Name
		if latest.Status.Image != "" {
			out.Image = latest.Status.Image
		}
		switch latest.Status.Phase {
		case "Pending", "Running":
			out.Phase = sapv1alpha1.FunctionPhaseBuilding
		case "Failed":
			out.Phase = sapv1alpha1.FunctionPhaseFailed
		}
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		var app sapv1alpha1.Application
		if err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: fn.Name}, &app); err == nil {
			if app.Status.URL != "" {
				out.URL = app.Status.URL
			} else if u := functionApplicationURL(&app); u != "" {
				out.URL = u
			}
			if app.Status.Image != "" {
				out.Image = app.Status.Image
			}
			switch app.Status.Phase {
			case "Active":
				out.Phase = sapv1alpha1.FunctionPhaseActive
			case "Deploying":
				out.Phase = sapv1alpha1.FunctionPhaseDeploying
			case "Building":
				out.Phase = sapv1alpha1.FunctionPhaseBuilding
			case "Failed":
				out.Phase = sapv1alpha1.FunctionPhaseFailed
			}
		}
	} else {
		out.URL = ""
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeWorker && out.Image != "" && out.Phase == sapv1alpha1.FunctionPhaseDraft {
		out.Phase = sapv1alpha1.FunctionPhaseActive
	}
	out.ScheduleRefs = a.functionScheduleRefs(ctx, fn.Namespace, fn.Name)
	return out
}

func (a *API) functionScheduleRefs(ctx context.Context, namespace, name string) []string {
	var list sapv1alpha1.ScheduleList
	if err := a.Client.List(ctx, &list, client.InNamespace(namespace)); err != nil {
		return nil
	}
	refs := make([]string, 0)
	for i := range list.Items {
		if list.Items[i].Spec.FunctionRef == name {
			refs = append(refs, list.Items[i].Name)
		}
	}
	sort.Strings(refs)
	return refs
}

func (a *API) latestFunctionBuild(ctx context.Context, namespace, functionName string) *sapv1alpha1.Build {
	builds := a.functionBuilds(ctx, namespace, functionName)
	if len(builds) == 0 {
		return nil
	}
	return &builds[0]
}

func (a *API) functionBuilds(ctx context.Context, namespace, functionName string) []sapv1alpha1.Build {
	var list sapv1alpha1.BuildList
	if err := a.Client.List(ctx, &list, client.InNamespace(namespace)); err != nil {
		return nil
	}
	items := make([]sapv1alpha1.Build, 0)
	for i := range list.Items {
		b := list.Items[i]
		if b.Labels["sap.io/function"] == functionName || b.Spec.Application == functionName {
			items = append(items, b)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreationTimestamp.After(items[j].CreationTimestamp.Time)
	})
	return items
}

func generatedProjectToDTO(project fnlang.GeneratedProject, configMap string, validation []fnlang.ValidationError) dto.GenerateFunctionResponse {
	files := make([]dto.GeneratedFunctionFileDTO, 0, len(project.Files))
	for _, file := range project.Files {
		files = append(files, dto.GeneratedFunctionFileDTO{Path: file.Path, Content: file.Content})
	}
	errs := make([]dto.FunctionValidationErrorDTO, 0, len(validation))
	for _, err := range validation {
		errs = append(errs, dto.FunctionValidationErrorDTO{Field: err.Field, Message: err.Message})
	}
	return dto.GenerateFunctionResponse{
		Name:        project.Name,
		Project:     project.Project,
		Language:    project.Language,
		Runtime:     project.Runtime,
		Description: project.Description,
		Entrypoint:  project.Entrypoint,
		Build:       dto.FunctionBuildDTO{Strategy: project.Build.Strategy, Dockerfile: project.Build.Dockerfile},
		Workspace:   dto.FunctionWorkspaceDTO{ConfigMap: configMap},
		Files:       files,
		Validation:  errs,
	}
}

func buildToDTO(b *sapv1alpha1.Build) dto.BuildResponse {
	return dto.BuildResponse{
		Name:        b.Name,
		Application: b.Spec.Application,
		Phase:       b.Status.Phase,
		Image:       b.Status.Image,
		GitRevision: b.Spec.GitRevision,
		PipelineRun: b.Status.PipelineRun,
		Message:     b.Status.Message,
	}
}

func scheduleToDTO(project string, s *sapv1alpha1.Schedule) dto.ScheduleResponse {
	return dto.ScheduleResponse{
		Name:             s.Name,
		Project:          project,
		TriggerType:      scheduleTriggerType(s.Spec),
		Cron:             s.Spec.Cron,
		RunAt:            timePtrToString(s.Spec.RunAt),
		RunTimes:         timesToStrings(s.Spec.RunTimes),
		Timezone:         s.Spec.Timezone,
		ApplicationRef:   s.Spec.ApplicationRef,
		FunctionRef:      s.Spec.FunctionRef,
		Template:         jobTemplateToDTO(s.Spec.Template),
		JobTemplate:      scheduleJobToDTO(s.Spec.JobTemplate),
		LastScheduleTime: s.Status.LastScheduleTime,
		LastRunStatus:    s.Status.LastRunStatus,
		LastRunMessage:   s.Status.LastRunMessage,
	}
}

func (a *API) enrichOperationDTO(ctx context.Context, project string, op *sapv1alpha1.AsyncOperation) dto.OperationResponse {
	base := operationToDTO(project, op)
	if a == nil {
		return base
	}
	return business.EnrichOperation(ctx, a.Client, project, op, base)
}

func operationToDTO(project string, op *sapv1alpha1.AsyncOperation) dto.OperationResponse {
	if project == "" {
		project = op.Spec.Project
	}
	return dto.OperationResponse{
		Name:                op.Name,
		Project:             project,
		Owner:               operationOwnerToDTO(op.Spec.Owner),
		OperationType:       op.Spec.OperationType,
		IdempotencyKey:      op.Spec.IdempotencyKey,
		WorkflowTemplateRef: op.Spec.WorkflowTemplateRef,
		Image:               op.Spec.Image,
		Command:             append([]string(nil), op.Spec.Command...),
		Args:                append([]string(nil), op.Spec.Args...),
		Env:                 envToDTO(op.Spec.Env),
		Secrets:             secretsToDTO(op.Spec.Secrets),
		ConfigFiles:         operationConfigFilesToDTO(op.Spec.ConfigFiles),
		Resources:           resourceRequirementsToDTO(op.Spec.Resources),
		TimeoutSeconds:      op.Spec.TimeoutSeconds,
		RetryLimit:          op.Spec.RetryLimit,
		Phase:               defaultStr(op.Status.Phase, sapv1alpha1.AsyncOperationPhasePending),
		WorkflowName:        op.Status.WorkflowName,
		BusinessStatus:      op.Status.BusinessStatus,
		Message:             op.Status.Message,
		StartedAt:           timePtrToString(op.Status.StartedAt),
		FinishedAt:          timePtrToString(op.Status.FinishedAt),
	}
}

func operationOwnerToDTO(in sapv1alpha1.AsyncOperationOwner) dto.OperationOwnerDTO {
	return dto.OperationOwnerDTO{Kind: in.Kind, Name: in.Name}
}

func operationConfigFilesToDTO(in []sapv1alpha1.AsyncOperationConfigFile) []dto.OperationConfigFileDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]dto.OperationConfigFileDTO, 0, len(in))
	for _, f := range in {
		out = append(out, dto.OperationConfigFileDTO{
			ConfigMap: f.ConfigMap,
			Key:       f.Key,
			MountPath: f.MountPath,
		})
	}
	return out
}

func resourceRequirementsToDTO(in *sapv1alpha1.ResourceRequirements) *dto.ResourceRequirementsDTO {
	if in == nil {
		return nil
	}
	return &dto.ResourceRequirementsDTO{CPU: in.CPU, Memory: in.Memory}
}

func scheduleTriggerType(spec sapv1alpha1.ScheduleSpec) string {
	if spec.TriggerType != "" {
		return spec.TriggerType
	}
	if spec.RunAt != nil {
		return sapv1alpha1.ScheduleTriggerOnce
	}
	if len(spec.RunTimes) > 0 {
		return sapv1alpha1.ScheduleTriggerTimes
	}
	return sapv1alpha1.ScheduleTriggerCron
}

func timePtrToString(t *metav1.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func timesToStrings(times []metav1.Time) []string {
	if len(times) == 0 {
		return nil
	}
	out := make([]string, 0, len(times))
	for _, t := range times {
		out = append(out, t.Format(time.RFC3339))
	}
	return out
}

func jobTemplateToDTO(t *sapv1alpha1.JobPodTemplate) *dto.JobTemplateDTO {
	if t == nil {
		return nil
	}
	return &dto.JobTemplateDTO{
		Image:   t.Image,
		Command: append([]string(nil), t.Command...),
		Args:    append([]string(nil), t.Args...),
		Env:     envToDTO(t.Env),
		Secrets: secretsToDTO(t.Secrets),
	}
}

func scheduleJobToDTO(j *sapv1alpha1.ScheduleJobSpec) *dto.ScheduleJobDTO {
	if j == nil {
		return nil
	}
	out := &dto.ScheduleJobDTO{
		TimeoutSeconds: j.TimeoutSeconds,
		Parallelism:    j.Parallelism,
		BackoffLimit:   j.BackoffLimit,
	}
	if j.Resources != nil {
		out.Resources = &dto.ResourceRequirementsDTO{CPU: j.Resources.CPU, Memory: j.Resources.Memory}
	}
	return out
}

func envToDTO(in []sapv1alpha1.EnvVar) []dto.EnvDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]dto.EnvDTO, 0, len(in))
	for _, e := range in {
		item := dto.EnvDTO{Name: e.Name, Value: e.Value}
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			item.ValueFrom = &dto.EnvVarSourceDTO{
				SecretKeyRef: &dto.SecretKeySelectorDTO{
					Name: e.ValueFrom.SecretKeyRef.Name,
					Key:  e.ValueFrom.SecretKeyRef.Key,
				},
			}
		}
		out = append(out, item)
	}
	return out
}

func secretsToDTO(in []sapv1alpha1.SecretRef) []dto.SecretDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]dto.SecretDTO, 0, len(in))
	for _, s := range in {
		out = append(out, dto.SecretDTO{Name: s.Name})
	}
	return out
}

func jobTemplateFromDTO(in *dto.JobTemplateDTO) *sapv1alpha1.JobPodTemplate {
	if in == nil {
		return nil
	}
	return &sapv1alpha1.JobPodTemplate{
		Image:   strings.TrimSpace(in.Image),
		Command: trimStringSlice(in.Command),
		Args:    trimStringSlice(in.Args),
		Env:     envFromDTO(in.Env),
		Secrets: secretsFromDTO(in.Secrets),
	}
}

func scheduleJobFromDTO(in *dto.ScheduleJobDTO) *sapv1alpha1.ScheduleJobSpec {
	if in == nil {
		return nil
	}
	out := &sapv1alpha1.ScheduleJobSpec{
		TimeoutSeconds: in.TimeoutSeconds,
		Parallelism:    in.Parallelism,
		BackoffLimit:   in.BackoffLimit,
	}
	if in.Resources != nil {
		out.Resources = &sapv1alpha1.ResourceRequirements{CPU: in.Resources.CPU, Memory: in.Resources.Memory}
	}
	return out
}

func envFromDTO(in []dto.EnvDTO) []sapv1alpha1.EnvVar {
	if len(in) == 0 {
		return nil
	}
	out := make([]sapv1alpha1.EnvVar, 0, len(in))
	for _, e := range in {
		item := sapv1alpha1.EnvVar{Name: strings.TrimSpace(e.Name), Value: e.Value}
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			item.ValueFrom = &sapv1alpha1.EnvVarSource{
				SecretKeyRef: &sapv1alpha1.SecretKeySelector{
					Name: e.ValueFrom.SecretKeyRef.Name,
					Key:  e.ValueFrom.SecretKeyRef.Key,
				},
			}
		}
		out = append(out, item)
	}
	return out
}

func secretsFromDTO(in []dto.SecretDTO) []sapv1alpha1.SecretRef {
	if len(in) == 0 {
		return nil
	}
	out := make([]sapv1alpha1.SecretRef, 0, len(in))
	for _, s := range in {
		out = append(out, sapv1alpha1.SecretRef{Name: strings.TrimSpace(s.Name)})
	}
	return out
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ListProjects GET /api/v1/projects
func (a *API) ListProjects(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	var list sapv1alpha1.ProjectList
	if err := a.Client.List(r.Context(), &list); err != nil {
		handleK8sError(w, err)
		return
	}
	out := make([]dto.ProjectResponse, 0, len(list.Items))
	for i := range list.Items {
		counts, err := a.projectResourceCounts(r.Context(), k8s.ProjectNamespace(list.Items[i].Name))
		if err != nil {
			handleK8sError(w, err)
			return
		}
		out = append(out, projectToDTO(&list.Items[i], counts))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateProject POST /api/v1/projects
func (a *API) CreateProject(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	var req dto.CreateProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "name is required")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Name
	}
	build, err := normalizeProjectBuild(req.Build)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	proj := projectFromDTO(req)
	proj.Spec.Build = build
	proj.Name = req.Name
	proj.Status.Namespace = k8s.ProjectNamespace(req.Name)
	proj.Status.Phase = "Pending"

	if err := a.Client.Create(r.Context(), proj); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, projectToDTO(proj, projectResourceCounts{}))
}

// GetProject GET /api/v1/projects/{project}
func (a *API) GetProject(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	name := chi.URLParam(r, "project")
	var proj sapv1alpha1.Project
	if err := a.Client.Get(r.Context(), client.ObjectKey{Name: name}, &proj); err != nil {
		handleK8sError(w, err)
		return
	}
	counts, err := a.projectResourceCounts(r.Context(), k8s.ProjectNamespace(name))
	if err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, projectToDTO(&proj, counts))
}

// PatchProject PATCH /api/v1/projects/{project}
func (a *API) PatchProject(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	name := chi.URLParam(r, "project")
	var req dto.PatchProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	var proj sapv1alpha1.Project
	if err := a.Client.Get(r.Context(), client.ObjectKey{Name: name}, &proj); err != nil {
		handleK8sError(w, err)
		return
	}
	if req.DisplayName != nil {
		proj.Spec.DisplayName = strings.TrimSpace(*req.DisplayName)
		if proj.Spec.DisplayName == "" {
			proj.Spec.DisplayName = name
		}
	}
	if req.Domain != nil {
		proj.Spec.Domain = strings.TrimSpace(*req.Domain)
	}
	if req.Quota != nil {
		proj.Spec.Quota = &sapv1alpha1.ProjectQuota{
			CPU:             req.Quota.CPU,
			Memory:          req.Quota.Memory,
			MaxApplications: req.Quota.MaxApplications,
		}
	}
	if req.Build != nil {
		build, err := normalizeProjectBuild(req.Build)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
		proj.Spec.Build = build
	}
	if err := a.Client.Update(r.Context(), &proj); err != nil {
		handleK8sError(w, err)
		return
	}
	counts, err := a.projectResourceCounts(r.Context(), k8s.ProjectNamespace(name))
	if err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, projectToDTO(&proj, counts))
}

// DeleteProject DELETE /api/v1/projects/{project}
// Only empty projects can be removed from the project list.
func (a *API) DeleteProject(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	name := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(name)

	var proj sapv1alpha1.Project
	if err := a.Client.Get(r.Context(), client.ObjectKey{Name: name}, &proj); err != nil {
		handleK8sError(w, err)
		return
	}

	counts, err := a.projectResourceCounts(r.Context(), ns)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if totalProjectResources(counts) > 0 {
		response.Error(w, http.StatusConflict, "PROJECT_NOT_EMPTY", fmt.Sprintf(
			"项目不是空项目，无法删除：applications=%d functions=%d schedules=%d builds=%d",
			counts.Applications, counts.Functions, counts.Schedules, counts.Builds,
		))
		return
	}

	if len(proj.Finalizers) > 0 {
		proj.Finalizers = nil
		if err := a.Client.Update(r.Context(), &proj); err != nil && !apierrors.IsNotFound(err) {
			handleK8sError(w, err)
			return
		}
	}
	if err := a.deleteProjectAppProject(r.Context(), name); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.deleteProjectNamespace(r.Context(), ns); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.Client.Delete(r.Context(), &proj); err != nil && !apierrors.IsNotFound(err) {
		handleK8sError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type projectResourceCounts struct {
	Applications int
	Functions    int
	Schedules    int
	Builds       int
}

func (a *API) projectResourceCounts(ctx context.Context, namespace string) (projectResourceCounts, error) {
	var counts projectResourceCounts

	var apps sapv1alpha1.ApplicationList
	if err := a.Client.List(ctx, &apps, client.InNamespace(namespace)); err != nil {
		return counts, err
	}
	counts.Applications = len(apps.Items)

	var functions sapv1alpha1.FunctionList
	if err := a.Client.List(ctx, &functions, client.InNamespace(namespace)); err != nil {
		return counts, err
	}
	counts.Functions = len(functions.Items)

	var schedules sapv1alpha1.ScheduleList
	if err := a.Client.List(ctx, &schedules, client.InNamespace(namespace)); err != nil {
		return counts, err
	}
	counts.Schedules = len(schedules.Items)

	var builds sapv1alpha1.BuildList
	if err := a.Client.List(ctx, &builds, client.InNamespace(namespace)); err != nil {
		return counts, err
	}
	counts.Builds = len(builds.Items)
	return counts, nil
}

func totalProjectResources(counts projectResourceCounts) int {
	return counts.Applications + counts.Functions + counts.Schedules + counts.Builds
}

func (a *API) deleteProjectAppProject(ctx context.Context, project string) error {
	appProject := &unstructured.Unstructured{}
	appProject.SetAPIVersion("argoproj.io/v1alpha1")
	appProject.SetKind("AppProject")
	appProject.SetNamespace("argocd")
	appProject.SetName(k8s.ProjectNamespace(project))
	if err := a.Client.Delete(ctx, appProject); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (a *API) deleteProjectNamespace(ctx context.Context, namespace string) error {
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}
	if err := a.Client.Delete(ctx, ns); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// ListApplications GET /api/v1/projects/{project}/applications
func (a *API) ListApplications(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(project)

	var list sapv1alpha1.ApplicationList
	if err := a.Client.List(r.Context(), &list, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	out := make([]dto.ApplicationResponse, 0, len(list.Items))
	for i := range list.Items {
		if list.Items[i].Spec.Project != project {
			continue
		}
		out = append(out, applicationToDTO(&list.Items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateApplication POST /api/v1/projects/{project}/applications
func (a *API) CreateApplication(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	var req dto.CreateApplicationRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if req.Name == "" || req.Source.GitURL == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "name and source.gitUrl are required")
		return
	}
	glCfg := gitlab.LoadConfig()
	gitURL := gitlab.NormalizeGitURL(req.Source.GitURL, glCfg)

	ns := k8s.ProjectNamespace(project)
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.Name,
			Namespace: ns,
			Labels: map[string]string{
				"sap.io/project":     project,
				"sap.io/application": req.Name,
				"sap.io/runtime":     "http",
			},
		},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: project,
			Runtime: "http",
			Source: sapv1alpha1.ApplicationSource{
				GitURL:     gitURL,
				Branch:     defaultStr(req.Source.Branch, "main"),
				SubPath:    defaultStr(req.Source.SubPath, "./"),
				Dockerfile: defaultStr(req.Source.Dockerfile, "Dockerfile"),
			},
			Port: defaultInt32(req.Port, 8080),
		},
	}
	if req.Scaling != nil {
		app.Spec.Scaling = &sapv1alpha1.ApplicationScaling{
			MinScale:          req.Scaling.MinScale,
			MaxScale:          req.Scaling.MaxScale,
			TargetConcurrency: req.Scaling.TargetConcurrency,
		}
	}
	if app.Spec.Scaling == nil {
		app.Spec.Scaling = &sapv1alpha1.ApplicationScaling{MinScale: 0, MaxScale: 10, TargetConcurrency: 100}
	}
	if req.Resources != nil {
		app.Spec.Resources = &sapv1alpha1.ResourceRequirements{CPU: req.Resources.CPU, Memory: req.Resources.Memory}
	}
	app.Spec.HealthChecks = healthChecksFromDTO(req.HealthChecks)
	if req.Route != nil && len(req.Route.Hosts) > 0 {
		app.Spec.Route = &sapv1alpha1.ApplicationRoute{
			Hosts: req.Route.Hosts,
			Paths: defaultPaths(req.Route.Paths),
		}
	} else {
		app.Spec.Route = &sapv1alpha1.ApplicationRoute{
			Hosts: []string{fmt.Sprintf("%s.%s.candide.local", req.Name, project)},
			Paths: []string{"/"},
		}
	}

	if err := a.Client.Create(r.Context(), app); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.ensureApplicationArgoApplication(r.Context(), app); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, applicationToDTO(app))
}

// GetApplication GET /api/v1/projects/{project}/applications/{name}
func (a *API) GetApplication(w http.ResponseWriter, r *http.Request) {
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
	response.JSON(w, http.StatusOK, applicationToDTO(&app))
}

// PatchApplication PATCH /api/v1/projects/{project}/applications/{name}
func (a *API) PatchApplication(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	var req dto.PatchApplicationRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	var app sapv1alpha1.Application
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &app); err != nil {
		handleK8sError(w, err)
		return
	}

	if req.Source != nil {
		if req.Source.GitURL != "" {
			app.Spec.Source.GitURL = gitlab.NormalizeGitURL(req.Source.GitURL, gitlab.LoadConfig())
		}
		if req.Source.Branch != "" {
			app.Spec.Source.Branch = req.Source.Branch
		}
	}
	if req.Port != nil {
		app.Spec.Port = *req.Port
	}
	if req.Route != nil {
		app.Spec.Route = &sapv1alpha1.ApplicationRoute{Hosts: req.Route.Hosts, Paths: req.Route.Paths}
	}
	if req.Scaling != nil {
		if app.Spec.Scaling == nil {
			app.Spec.Scaling = &sapv1alpha1.ApplicationScaling{}
		}
		app.Spec.Scaling.MinScale = req.Scaling.MinScale
		app.Spec.Scaling.MaxScale = req.Scaling.MaxScale
		app.Spec.Scaling.TargetConcurrency = req.Scaling.TargetConcurrency
	}
	if req.Resources != nil {
		app.Spec.Resources = &sapv1alpha1.ResourceRequirements{CPU: req.Resources.CPU, Memory: req.Resources.Memory}
		if app.Spec.Resources.CPU == "" && app.Spec.Resources.Memory == "" {
			app.Spec.Resources = nil
		}
	}
	if req.HealthChecks != nil {
		app.Spec.HealthChecks = healthChecksFromDTO(req.HealthChecks)
	}

	if err := a.Client.Update(r.Context(), &app); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.ensureApplicationArgoApplication(r.Context(), &app); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, applicationToDTO(&app))
}

// ListApplicationConfigFiles GET .../applications/{name}/configs lists config-center files.
func (a *API) ListApplicationConfigFiles(w http.ResponseWriter, r *http.Request) {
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

	cmName := applicationConfigMapName(name)
	refs := applicationConfigFileRefs(&app)
	var cm corev1.ConfigMap
	err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: cmName}, &cm)
	if err != nil && !apierrors.IsNotFound(err) {
		handleK8sError(w, err)
		return
	}
	files := make([]dto.ApplicationConfigFile, 0, len(refs))
	for _, ref := range refs {
		content := ""
		if err == nil && cm.Data != nil {
			content = cm.Data[ref.Key]
		}
		files = append(files, dto.ApplicationConfigFile{
			MountPath: ref.MountPath,
			Key:       ref.Key,
			Size:      len(content),
			Content:   content,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].MountPath < files[j].MountPath })
	response.JSON(w, http.StatusOK, dto.ApplicationConfigFilesResponse{
		ConfigMap: cmName,
		Files:     files,
	})
}

// SaveApplicationConfigFile PUT .../applications/{name}/configs/files creates or replaces one config file.
func (a *API) SaveApplicationConfigFile(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	var req dto.SaveApplicationConfigFileRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	mountPath, err := normalizeConfigMountPath(req.MountPath)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CONFIG_PATH", err.Error())
		return
	}

	var app sapv1alpha1.Application
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &app); err != nil {
		handleK8sError(w, err)
		return
	}
	cmName := applicationConfigMapName(name)
	key := configKeyForMountPath(mountPath)
	if ref, ok := findConfigFileRef(applicationConfigFileRefs(&app), mountPath); ok {
		key = ref.Key
	}

	if err := a.upsertApplicationConfigMap(r.Context(), &app, cmName, key, req.Content); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.patchApplicationConfigRefs(r.Context(), &app, applicationConfigFileRef{
		ConfigMap: cmName,
		Key:       key,
		MountPath: mountPath,
	}); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.ensureApplicationArgoApplication(r.Context(), &app); err != nil {
		handleK8sError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, dto.ApplicationConfigFile{
		MountPath: mountPath,
		Key:       key,
		Size:      len(req.Content),
		Content:   req.Content,
	})
}

// DeleteApplication DELETE /api/v1/projects/{project}/applications/{name}
// Optional JSON body with cleanup options; returns 200 + results or 204 when empty body.
func (a *API) DeleteApplication(w http.ResponseWriter, r *http.Request) {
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

	opts := dto.DeleteApplicationCleanupOptions{Application: true}
	hasBody := r.ContentLength > 0
	if hasBody {
		var req dto.DeleteApplicationRequest
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
			return
		}
		opts = req.Cleanup
		if !opts.Application {
			response.Error(w, http.StatusBadRequest, "INVALID",
				"cleanup.application must be true (SAP 应用记录为必删项)")
			return
		}
	}

	results, err := cleanup.DeleteApplication(r.Context(), a.Client, project, name, &app, opts)
	if hasBody {
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DELETE_FAILED", err.Error())
			return
		}
		response.JSON(w, http.StatusOK, dto.DeleteApplicationResponse{Results: results})
		return
	}
	if err != nil {
		handleK8sError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListFunctions GET /api/v1/projects/{project}/functions
func (a *API) ListFunctions(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(project)

	var list sapv1alpha1.FunctionList
	if err := a.Client.List(r.Context(), &list, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	sort.Slice(list.Items, func(i, j int) bool {
		return list.Items[i].CreationTimestamp.After(list.Items[j].CreationTimestamp.Time)
	})
	out := make([]dto.FunctionResponse, 0, len(list.Items))
	for i := range list.Items {
		if list.Items[i].Spec.Project != project {
			continue
		}
		out = append(out, a.functionObservedDTO(r.Context(), project, &list.Items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateFunctionDraft POST /api/v1/projects/{project}/functions/drafts
func (a *API) CreateFunctionDraft(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(project)
	var req dto.CreateFunctionDraftRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := validateFunctionDraftInput(req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	language := strings.ToLower(strings.TrimSpace(req.Language))
	runtimeName := strings.ToLower(strings.TrimSpace(req.Runtime))
	sourceMode := defaultStr(strings.TrimSpace(req.Source.Mode), "workspace")
	buildStrategy := defaultFunctionBuildStrategy(language, runtimeName)
	if req.Build != nil && strings.TrimSpace(req.Build.Strategy) != "" {
		buildStrategy = strings.TrimSpace(req.Build.Strategy)
	}
	fn := &sapv1alpha1.Function{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels: map[string]string{
				"sap.io/project":  project,
				"sap.io/function": name,
				"sap.io/runtime":  "function",
				"sap.io/language": language,
			},
			Annotations: map[string]string{},
		},
		Spec: sapv1alpha1.FunctionSpec{
			Project:    project,
			Language:   language,
			Runtime:    runtimeName,
			Entrypoint: defaultFunctionEntrypoint(language, runtimeName, req.Entrypoint),
			Source: sapv1alpha1.FunctionSource{
				Mode:    sourceMode,
				RepoURL: strings.TrimSpace(req.Source.RepoURL),
				Branch:  defaultStr(strings.TrimSpace(req.Source.Branch), "main"),
				Path:    defaultStr(strings.TrimSpace(req.Source.Path), "."),
			},
			Build: &sapv1alpha1.FunctionBuildSpec{Strategy: buildStrategy},
		},
		Status: sapv1alpha1.FunctionStatus{Phase: sapv1alpha1.FunctionPhaseDraft},
	}
	if desc := strings.TrimSpace(req.Description); desc != "" {
		fn.Annotations["sap.io/function-description"] = desc
	}
	if req.Route != nil {
		fn.Spec.Route = &sapv1alpha1.ApplicationRoute{
			Hosts: append([]string(nil), req.Route.Hosts...),
			Paths: defaultPaths(req.Route.Paths),
		}
	}
	if err := a.Client.Create(r.Context(), fn); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, functionToDTO(project, fn))
}

// GetFunction GET /api/v1/projects/{project}/functions/{function}
func (a *API) GetFunction(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, a.functionObservedDTO(r.Context(), project, &fn))
}

// GenerateFunction POST /api/v1/projects/{project}/functions/{function}/generate
func (a *API) GenerateFunction(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.GenerateFunctionRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}

	language := defaultStr(strings.ToLower(strings.TrimSpace(req.Language)), fn.Spec.Language)
	runtimeName := defaultStr(strings.ToLower(strings.TrimSpace(req.Runtime)), fn.Spec.Runtime)
	description := defaultStr(strings.TrimSpace(req.Description), fn.Annotations["sap.io/function-description"])
	registry := fnlang.NewRegistry()
	projectFiles, err := registry.Generate(fnlang.GenerateInput{
		Name:        fn.Name,
		Project:     project,
		Language:    language,
		Runtime:     runtimeName,
		Description: description,
		Template:    strings.TrimSpace(req.Template),
	})
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	adapter, _ := registry.Get(language)
	validation := adapter.Validate(projectFiles)
	configMap, err := a.writeFunctionWorkspaceSnapshot(r.Context(), &fn, project, projectFiles, req.Overwrite)
	if err != nil {
		if apierrors.IsAlreadyExists(err) {
			response.Error(w, http.StatusConflict, "WORKSPACE_EXISTS", "workspace already has generated content; pass overwrite=true to replace it")
			return
		}
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, generatedProjectToDTO(projectFiles, configMap, validation))
}

// StartFunctionWorkspace POST /api/v1/projects/{project}/functions/{function}/workspace
func (a *API) StartFunctionWorkspace(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.StartFunctionWorkspaceRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	cmName := functionWorkspaceConfigMapName(fn.Name)
	var cm corev1.ConfigMap
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: cmName}, &cm); err != nil {
		if apierrors.IsNotFound(err) {
			response.Error(w, http.StatusBadRequest, "WORKSPACE_NOT_GENERATED", "generate function content before starting the workspace")
			return
		}
		handleK8sError(w, err)
		return
	}
	image := defaultStr(strings.TrimSpace(req.Image), "gitpod/openvscode-server:latest")
	if err := a.ensureFunctionWorkspaceDeployment(r.Context(), &fn, project, image); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.ensureFunctionWorkspaceService(r.Context(), &fn, project); err != nil {
		handleK8sError(w, err)
		return
	}
	status := "Starting"
	var dep appsv1.Deployment
	deployName := functionWorkspaceName(fn.Name)
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: deployName}, &dep); err == nil && dep.Status.ReadyReplicas > 0 {
		status = "Ready"
	}
	response.JSON(w, http.StatusOK, dto.StartFunctionWorkspaceResponse{
		Function:   fn.Name,
		Project:    project,
		Deployment: deployName,
		Service:    functionWorkspaceName(fn.Name),
		ConfigMap:  cmName,
		EditorURL:  functionWorkspaceEditorURL(project, &fn),
		Status:     status,
	})
}

// SyncFunctionWorkspaceFromGit POST .../workspace/sync refreshes the editor snapshot from Git.
func (a *API) SyncFunctionWorkspaceFromGit(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.SyncFunctionWorkspaceRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	gitURL := strings.TrimSpace(fn.Spec.Source.RepoURL)
	if gitURL == "" {
		response.Error(w, http.StatusBadRequest, "GIT_SOURCE_REQUIRED", "function has no source.repoURL; save or publish to Git first")
		return
	}
	branch := a.resolveFunctionGitBranch(&fn, req.Branch)
	files, commitSHA, err := gitlab.NewClient(gitlab.LoadConfig()).RepositoryFiles(r.Context(), gitURL, branch)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "GIT_SYNC_FAILED", err.Error())
		return
	}
	workspaceFiles := gitFilesToWorkspaceFiles(files, fn.Spec.Source.Path)
	if len(workspaceFiles) == 0 {
		response.Error(w, http.StatusBadRequest, "GIT_SYNC_EMPTY", "git repository contains no files for the function source path")
		return
	}
	snapshotSHA, err := a.upsertFunctionWorkspaceSnapshot(r.Context(), &fn, project, workspaceFiles)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	restarted, err := a.restartFunctionWorkspaceDeployment(r.Context(), &fn)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.patchFunctionAfterSave(r.Context(), &fn, snapshotSHA, commitSHA, gitURL, branch); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, dto.SyncFunctionWorkspaceResponse{
		Function:    fn.Name,
		Project:     project,
		ConfigMap:   functionWorkspaceConfigMapName(fn.Name),
		Branch:      branch,
		CommitSHA:   commitSHA,
		SnapshotSHA: snapshotSHA,
		Files:       len(workspaceFiles),
		Restarted:   restarted,
	})
}

// SaveFunctionWorkspace POST /api/v1/projects/{project}/functions/{function}/save
func (a *API) SaveFunctionWorkspace(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.SaveFunctionWorkspaceRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}

	files, warning, err := a.readFunctionWorkspaceFiles(r.Context(), &fn, project)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if len(files) == 0 {
		response.Error(w, http.StatusBadRequest, "WORKSPACE_EMPTY", "workspace has no text files to save")
		return
	}
	snapshotSHA, err := a.saveFunctionWorkspaceSnapshot(r.Context(), &fn, project, files)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	commitSHA, gitURL, gitWarning := a.trySaveFunctionWorkspaceToGit(r.Context(), &fn, project, files, req)
	if gitWarning != "" {
		if warning != "" {
			warning += "; " + gitWarning
		} else {
			warning = gitWarning
		}
	}
	branch := a.resolveFunctionGitBranch(&fn, req.Branch)
	if err := a.patchFunctionAfterSave(r.Context(), &fn, snapshotSHA, commitSHA, gitURL, branch); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, dto.SaveFunctionWorkspaceResponse{
		Function:    fn.Name,
		Project:     project,
		ConfigMap:   functionWorkspaceConfigMapName(fn.Name),
		SnapshotSHA: snapshotSHA,
		CommitSHA:   commitSHA,
		GitURL:      gitURL,
		GitSaved:    commitSHA != "",
		Warning:     warning,
		Files:       files,
	})
}

// PublishFunction POST /api/v1/projects/{project}/functions/{function}/publish
func (a *API) PublishFunction(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.PublishFunctionRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}
	runtimeName := strings.ToLower(strings.TrimSpace(req.Runtime))
	if runtimeName != "" && runtimeName != sapv1alpha1.FunctionRuntimeHTTP && runtimeName != sapv1alpha1.FunctionRuntimeWorker {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_RUNTIME", "runtime must be http or worker")
		return
	}
	if strategy := strings.ToLower(strings.TrimSpace(req.BuildStrategy)); strategy != "" && strategy != "dockerfile" {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_BUILD_STRATEGY", "function publish uses Dockerfile/Kaniko builds")
		return
	}

	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	if runtimeName == "" {
		runtimeName = fn.Spec.Runtime
	}
	if runtimeName != fn.Spec.Runtime {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_RUNTIME", "publish runtime must match function runtime")
		return
	}
	files, warning, err := a.readFunctionWorkspaceFiles(r.Context(), &fn, project)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if warning != "" && len(files) == 0 {
		response.Error(w, http.StatusBadRequest, "WORKSPACE_EMPTY", warning)
		return
	}
	if err := validateFunctionPublishFiles(&fn, project, files); err != nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	snapshotSHA, err := a.saveFunctionWorkspaceSnapshot(r.Context(), &fn, project, files)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	saveReq := dto.SaveFunctionWorkspaceRequest{Message: req.Message, Branch: req.Branch}
	if saveReq.Message == "" {
		saveReq.Message = fmt.Sprintf("sap: publish function %s", fn.Name)
	}
	commitSHA, gitURL, gitWarning := a.trySaveFunctionWorkspaceToGit(r.Context(), &fn, project, files, saveReq)
	if commitSHA == "" {
		msg := "publish requires a Git commit; save workspace to Git before building"
		if gitWarning != "" {
			msg += ": " + gitWarning
		}
		response.Error(w, http.StatusBadRequest, "GIT_SAVE_FAILED", msg)
		return
	}
	branch := a.resolveFunctionGitBranch(&fn, req.Branch)
	if err := a.patchFunctionAfterSave(r.Context(), &fn, snapshotSHA, commitSHA, gitURL, branch); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	app, err := a.upsertFunctionApplication(r.Context(), &fn, project, gitURL, branch, req)
	if err != nil {
		if apierrors.IsAlreadyExists(err) {
			response.Error(w, http.StatusConflict, "APPLICATION_CONFLICT", err.Error())
			return
		}
		handleK8sError(w, err)
		return
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		if err := a.ensureApplicationArgoApplication(r.Context(), app); err != nil {
			handleK8sError(w, err)
			return
		}
	}
	build, err := a.createFunctionBuild(r.Context(), &fn, app, project, commitSHA)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.patchFunctionAfterPublish(r.Context(), &fn, app, build); err != nil {
		handleK8sError(w, err)
		return
	}
	var appDTO *dto.ApplicationResponse
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		dtoValue := applicationToDTO(app)
		appDTO = &dtoValue
	}
	url := ""
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		url = functionApplicationURL(app)
	}
	response.JSON(w, http.StatusAccepted, dto.PublishFunctionResponse{
		Function:    fn.Name,
		Project:     project,
		Application: appDTO,
		Build:       buildToDTO(build),
		SnapshotSHA: snapshotSHA,
		CommitSHA:   commitSHA,
		GitURL:      gitURL,
		URL:         url,
		Warning:     gitWarning,
	})
}

// TriggerFunctionBuild POST .../functions/{function}/builds creates a Build from the source branch or commit.
func (a *API) TriggerFunctionBuild(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.TriggerFunctionBuildRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	var app sapv1alpha1.Application
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			response.Error(w, http.StatusBadRequest, "FUNCTION_NOT_PUBLISHED", "publish the function once before triggering builds from Git")
			return
		}
		handleK8sError(w, err)
		return
	}
	revision := a.resolveFunctionGitBranch(&fn, req.GitRevision)
	build, err := a.createFunctionBuild(r.Context(), &fn, &app, project, revision)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.patchFunctionAfterPublish(r.Context(), &fn, &app, build); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, buildToDTO(build))
}

// CreateFunctionSchedule POST /api/v1/projects/{project}/functions/{function}/schedules
func (a *API) CreateFunctionSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var req dto.CreateFunctionScheduleRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	if fn.Spec.Runtime != sapv1alpha1.FunctionRuntimeWorker {
		response.Error(w, http.StatusBadRequest, "UNSUPPORTED_RUNTIME", "only Worker runtime functions can be bound to a Schedule")
		return
	}
	if fn.Status.Image == "" {
		response.Error(w, http.StatusBadRequest, "FUNCTION_NOT_PUBLISHED", "publish the Worker function before creating a schedule")
		return
	}
	timezone := defaultStr(strings.TrimSpace(req.Timezone), "UTC")
	triggerType := normalizeScheduleTriggerType(req.TriggerType, req.Cron, req.RunAt, req.RunTimes)
	runAt, runTimes, err := parseScheduleTriggerTimes(triggerType, req.RunAt, req.RunTimes, timezone)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	scheduleName := defaultStr(strings.TrimSpace(req.Name), fn.Name+"-"+strings.ToLower(triggerType))
	if err := validateScheduleInput(scheduleName, triggerType, req.Cron, runAt, runTimes, "", fn.Name, req.Template, req.JobTemplate); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	labels := map[string]string{
		"sap.io/project":  project,
		"sap.io/schedule": scheduleName,
		"sap.io/runtime":  "cron",
		"sap.io/function": fn.Name,
	}
	s := &sapv1alpha1.Schedule{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scheduleName,
			Namespace: ns,
			Labels:    labels,
		},
		Spec: sapv1alpha1.ScheduleSpec{
			TriggerType: triggerType,
			Cron:        strings.TrimSpace(req.Cron),
			RunAt:       runAt,
			RunTimes:    runTimes,
			Timezone:    timezone,
			FunctionRef: fn.Name,
			Template:    jobTemplateFromDTO(req.Template),
			JobTemplate: scheduleJobFromDTO(req.JobTemplate),
		},
		Status: sapv1alpha1.ScheduleStatus{LastRunStatus: "Unknown"},
	}
	if err := a.Client.Create(r.Context(), s); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, scheduleToDTO(project, s))
}

// ListFunctionBuilds GET /api/v1/projects/{project}/functions/{function}/builds
func (a *API) ListFunctionBuilds(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	items := a.functionBuilds(r.Context(), ns, name)
	out := make([]dto.BuildResponse, 0, len(items))
	for i := range items {
		out = append(out, buildToDTO(&items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// ProxyFunctionWorkspace proxies Web VSCode traffic through sap-api-server.
func (a *API) ProxyFunctionWorkspace(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	target, err := url.Parse(fmt.Sprintf("http://%s.%s.svc.cluster.local:3000", functionWorkspaceName(fn.Name), ns))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "PROXY_ERROR", err.Error())
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
		req.Header.Set("X-Forwarded-Host", r.Host)
		req.Header.Set("X-Forwarded-Proto", "http")
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		response.Error(w, http.StatusBadGateway, "WORKSPACE_UNAVAILABLE", err.Error())
	}
	proxy.ServeHTTP(w, r)
}

// DeleteFunction DELETE /api/v1/projects/{project}/functions/{function}
// Optional JSON body with cleanup options; returns 200 + results or 204 when empty body.
func (a *API) DeleteFunction(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)
	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}

	opts := dto.DeleteFunctionCleanupOptions{Function: true}
	hasBody := r.ContentLength > 0
	if hasBody {
		var req dto.DeleteFunctionRequest
		if err := decodeJSON(r, &req); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
			return
		}
		opts = req.Cleanup
		if !opts.Function {
			response.Error(w, http.StatusBadRequest, "INVALID",
				"cleanup.function must be true (SAP 函数记录为必删项)")
			return
		}
	}

	results, err := cleanup.DeleteFunction(r.Context(), a.Client, project, name, &fn, opts)
	if hasBody {
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DELETE_FAILED", err.Error())
			return
		}
		response.JSON(w, http.StatusOK, dto.DeleteFunctionResponse{Results: results})
		return
	}
	if err != nil {
		handleK8sError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListOperations GET /api/v1/projects/{project}/operations
func (a *API) ListOperations(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	if err := validateProjectParam(project); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	ns := k8s.ProjectNamespace(project)

	var list sapv1alpha1.AsyncOperationList
	if err := a.Client.List(r.Context(), &list, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	sort.Slice(list.Items, func(i, j int) bool {
		return list.Items[i].CreationTimestamp.After(list.Items[j].CreationTimestamp.Time)
	})
	out := make([]dto.OperationResponse, 0, len(list.Items))
	for i := range list.Items {
		if list.Items[i].Labels["sap.io/project"] != "" && list.Items[i].Labels["sap.io/project"] != project {
			continue
		}
		out = append(out, a.enrichOperationDTO(r.Context(), project, &list.Items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateOperation POST /api/v1/projects/{project}/operations
func (a *API) CreateOperation(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	if err := validateProjectParam(project); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	ns := k8s.ProjectNamespace(project)

	var req dto.CreateOperationRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := validateOperationInput(req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := a.validateOperationOwner(r.Context(), ns, project, req.Owner); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	resolvedImage, resolvedConfigFiles, err := a.resolveOperationCreateFields(r.Context(), ns, project, req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	existing, err := a.findOperationByIdempotencyKey(r.Context(), ns, project, req.Owner, req.OperationType, req.IdempotencyKey)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	if existing != nil {
		a.writeIdempotentOperationResponse(w, project, existing)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = operationResourceName(req.Owner.Name, req.OperationType, req.IdempotencyKey)
	}
	templateRef := defaultStr(strings.TrimSpace(req.WorkflowTemplateRef), sapv1alpha1.DefaultWorkflowTemplateRef)
	timeoutSeconds := defaultInt32(req.TimeoutSeconds, sapv1alpha1.DefaultOperationTimeoutSeconds)
	retryLimit := req.RetryLimit

	labels := map[string]string{
		"sap.io/project":        project,
		"sap.io/operation":      name,
		"sap.io/operation-type": strings.TrimSpace(req.OperationType),
		"sap.io/idempotency":    operationIdempotencyHash(project, req.Owner, req.OperationType, req.IdempotencyKey),
		"sap.io/runtime":        "async",
	}
	ownerKind := strings.TrimSpace(req.Owner.Kind)
	ownerName := strings.TrimSpace(req.Owner.Name)
	if ownerKind != "" {
		labels["sap.io/owner-kind"] = ownerKind
	}
	if ownerName != "" {
		labels["sap.io/owner-name"] = ownerName
	}
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels:    labels,
		},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project:             project,
			Owner:               sapv1alpha1.AsyncOperationOwner{Kind: ownerKind, Name: ownerName},
			OperationType:       strings.TrimSpace(req.OperationType),
			IdempotencyKey:      strings.TrimSpace(req.IdempotencyKey),
			WorkflowTemplateRef: templateRef,
			Image:               resolvedImage,
			Command:             trimStringSlice(req.Command),
			Args:                trimStringSlice(req.Args),
			Env:                 envFromDTO(req.Env),
			Secrets:             secretsFromDTO(req.Secrets),
			ConfigFiles:         resolvedConfigFiles,
			Resources:           resourceRequirementsFromDTO(req.Resources),
			TimeoutSeconds:      timeoutSeconds,
			RetryLimit:          retryLimit,
		},
	}
	if err := a.Client.Create(r.Context(), op); err != nil {
		if apierrors.IsAlreadyExists(err) {
			var latest sapv1alpha1.AsyncOperation
			if getErr := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &latest); getErr == nil &&
				operationMatchesIdempotency(&latest, project, req.Owner, req.OperationType, req.IdempotencyKey) {
				a.writeIdempotentOperationResponse(w, project, &latest)
				return
			}
		}
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, a.enrichOperationDTO(r.Context(), project, op))
}

// GetOperation GET /api/v1/projects/{project}/operations/{operation}
func (a *API) GetOperation(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	if err := validateProjectParam(project); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	name := chi.URLParam(r, "operation")
	ns := k8s.ProjectNamespace(project)

	var op sapv1alpha1.AsyncOperation
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &op); err != nil {
		handleK8sError(w, err)
		return
	}
	if op.Labels["sap.io/project"] != "" && op.Labels["sap.io/project"] != project {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "operation not found in project")
		return
	}
	response.JSON(w, http.StatusOK, a.enrichOperationDTO(r.Context(), project, &op))
}

// ListSchedules GET /api/v1/projects/{project}/schedules
func (a *API) ListSchedules(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(project)

	var list sapv1alpha1.ScheduleList
	if err := a.Client.List(r.Context(), &list, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	sort.Slice(list.Items, func(i, j int) bool {
		return list.Items[i].CreationTimestamp.After(list.Items[j].CreationTimestamp.Time)
	})
	out := make([]dto.ScheduleResponse, 0, len(list.Items))
	for i := range list.Items {
		if list.Items[i].Labels["sap.io/project"] != "" && list.Items[i].Labels["sap.io/project"] != project {
			continue
		}
		out = append(out, scheduleToDTO(project, &list.Items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateSchedule POST /api/v1/projects/{project}/schedules
func (a *API) CreateSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	ns := k8s.ProjectNamespace(project)
	var req dto.CreateScheduleRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	timezone := defaultStr(strings.TrimSpace(req.Timezone), "UTC")
	triggerType := normalizeScheduleTriggerType(req.TriggerType, req.Cron, req.RunAt, req.RunTimes)
	runAt, runTimes, err := parseScheduleTriggerTimes(triggerType, req.RunAt, req.RunTimes, timezone)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := validateScheduleInput(req.Name, triggerType, req.Cron, runAt, runTimes, req.ApplicationRef, req.FunctionRef, req.Template, req.JobTemplate); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	labels := map[string]string{
		"sap.io/project":  project,
		"sap.io/schedule": req.Name,
		"sap.io/runtime":  "cron",
	}
	if req.ApplicationRef != "" {
		labels["sap.io/application"] = strings.TrimSpace(req.ApplicationRef)
	}
	if req.FunctionRef != "" {
		labels["sap.io/function"] = strings.TrimSpace(req.FunctionRef)
	}
	s := &sapv1alpha1.Schedule{
		ObjectMeta: metav1.ObjectMeta{
			Name:      strings.TrimSpace(req.Name),
			Namespace: ns,
			Labels:    labels,
		},
		Spec: sapv1alpha1.ScheduleSpec{
			TriggerType:    triggerType,
			Cron:           strings.TrimSpace(req.Cron),
			RunAt:          runAt,
			RunTimes:       runTimes,
			Timezone:       timezone,
			ApplicationRef: strings.TrimSpace(req.ApplicationRef),
			FunctionRef:    strings.TrimSpace(req.FunctionRef),
			Template:       jobTemplateFromDTO(req.Template),
			JobTemplate:    scheduleJobFromDTO(req.JobTemplate),
		},
	}
	s.Status.LastRunStatus = "Unknown"
	if err := a.Client.Create(r.Context(), s); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, scheduleToDTO(project, s))
}

// GetSchedule GET /api/v1/projects/{project}/schedules/{schedule}
func (a *API) GetSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)
	var s sapv1alpha1.Schedule
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, scheduleToDTO(project, &s))
}

// PatchSchedule PATCH /api/v1/projects/{project}/schedules/{schedule}
func (a *API) PatchSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)

	var req dto.PatchScheduleRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	var s sapv1alpha1.Schedule
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
		handleK8sError(w, err)
		return
	}
	triggerType := scheduleTriggerType(s.Spec)
	if req.TriggerType != nil {
		triggerType = normalizeScheduleTriggerType(*req.TriggerType, s.Spec.Cron, timePtrToString(s.Spec.RunAt), timesToStrings(s.Spec.RunTimes))
		s.Spec.TriggerType = triggerType
	}
	if req.Cron != nil {
		s.Spec.Cron = strings.TrimSpace(*req.Cron)
	}
	if req.Timezone != nil {
		s.Spec.Timezone = defaultStr(strings.TrimSpace(*req.Timezone), "UTC")
	}
	if req.RunAt != nil {
		runAt, err := parseScheduleTime(*req.RunAt, s.Spec.Timezone)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
		s.Spec.RunAt = runAt
	}
	if req.RunTimes != nil {
		runTimes, err := parseScheduleTimeList(req.RunTimes, s.Spec.Timezone)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
		s.Spec.RunTimes = runTimes
	}
	if req.ApplicationRef != nil {
		s.Spec.ApplicationRef = strings.TrimSpace(*req.ApplicationRef)
	}
	if req.FunctionRef != nil {
		s.Spec.FunctionRef = strings.TrimSpace(*req.FunctionRef)
	}
	if req.Template != nil {
		s.Spec.Template = jobTemplateFromDTO(req.Template)
	}
	if req.JobTemplate != nil {
		s.Spec.JobTemplate = scheduleJobFromDTO(req.JobTemplate)
	}
	if err := validateScheduleInput(s.Name, triggerType, s.Spec.Cron, s.Spec.RunAt, s.Spec.RunTimes, s.Spec.ApplicationRef, s.Spec.FunctionRef, jobTemplateToDTO(s.Spec.Template), scheduleJobToDTO(s.Spec.JobTemplate)); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if s.Labels == nil {
		s.Labels = map[string]string{}
	}
	s.Labels["sap.io/project"] = project
	s.Labels["sap.io/schedule"] = s.Name
	s.Labels["sap.io/runtime"] = "cron"
	if s.Spec.ApplicationRef != "" {
		s.Labels["sap.io/application"] = s.Spec.ApplicationRef
	} else {
		delete(s.Labels, "sap.io/application")
	}
	if s.Spec.FunctionRef != "" {
		s.Labels["sap.io/function"] = s.Spec.FunctionRef
	} else {
		delete(s.Labels, "sap.io/function")
	}
	if err := a.Client.Update(r.Context(), &s); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, scheduleToDTO(project, &s))
}

// DeleteSchedule DELETE /api/v1/projects/{project}/schedules/{schedule}
func (a *API) DeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)
	var s sapv1alpha1.Schedule
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
		handleK8sError(w, err)
		return
	}
	if err := a.Client.Delete(r.Context(), &s); err != nil {
		handleK8sError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TriggerSchedule POST /api/v1/projects/{project}/schedules/{schedule}/runs
func (a *API) TriggerSchedule(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)

	var s sapv1alpha1.Schedule
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil {
		handleK8sError(w, err)
		return
	}
	if s.Labels["sap.io/project"] != "" && s.Labels["sap.io/project"] != project {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "schedule not found in project")
		return
	}

	app, fn, err := a.scheduleRefs(r.Context(), ns, &s)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	spec, err := mapper.ScheduleToRuntimeSpec(&s, app, fn)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if spec.Project == "" {
		spec.Project = project
	}
	if spec.Labels == nil {
		spec.Labels = map[string]string{}
	}
	spec.Labels["sap.io/project"] = project
	spec.Labels["sap.io/schedule"] = s.Name
	spec.Labels["sap.io/runtime"] = "job"
	if s.Spec.FunctionRef != "" {
		spec.Labels["sap.io/function"] = s.Spec.FunctionRef
	}

	started := time.Now().UTC()
	jobName := manualScheduleJobName(s.Name, started)
	job := buildManualScheduleJob(&s, spec, jobName, started)
	if err := a.Client.Create(r.Context(), job); err != nil {
		handleK8sError(w, err)
		return
	}
	msg := fmt.Sprintf("manual job %s created", jobName)
	_ = a.patchScheduleRunStatus(r.Context(), &s, started, "Running", msg)

	response.JSON(w, http.StatusAccepted, dto.TriggerScheduleResponse{
		Project:  project,
		Schedule: s.Name,
		Job:      jobName,
		Status:   "Running",
		Message:  msg,
		Started:  started.Format(time.RFC3339),
	})
}

func (a *API) scheduleRefs(ctx context.Context, namespace string, s *sapv1alpha1.Schedule) (*sapv1alpha1.Application, *sapv1alpha1.Function, error) {
	var app *sapv1alpha1.Application
	if s.Spec.ApplicationRef != "" {
		var ref sapv1alpha1.Application
		if err := a.Client.Get(ctx, client.ObjectKey{Name: s.Spec.ApplicationRef, Namespace: namespace}, &ref); err != nil {
			return nil, nil, fmt.Errorf("applicationRef %q not found: %w", s.Spec.ApplicationRef, err)
		}
		app = &ref
	}
	var fn *sapv1alpha1.Function
	if s.Spec.FunctionRef != "" {
		var ref sapv1alpha1.Function
		if err := a.Client.Get(ctx, client.ObjectKey{Name: s.Spec.FunctionRef, Namespace: namespace}, &ref); err != nil {
			return nil, nil, fmt.Errorf("functionRef %q not found: %w", s.Spec.FunctionRef, err)
		}
		fn = &ref
	}
	return app, fn, nil
}

func manualScheduleJobName(scheduleName string, started time.Time) string {
	sum := sha1.Sum([]byte(started.Format(time.RFC3339Nano)))
	suffix := hex.EncodeToString(sum[:])[:10]
	base := strings.TrimRight(scheduleName, "-")
	if len(base) > 45 {
		base = strings.TrimRight(base[:45], "-")
	}
	return fmt.Sprintf("%s-manual-%s", base, suffix)
}

func buildManualScheduleJob(s *sapv1alpha1.Schedule, spec sapruntime.RuntimeSpec, name string, started time.Time) *batchv1.Job {
	labels := copyScheduleMap(spec.Labels)
	labels["sap.io/schedule"] = s.Name
	labels["sap.io/schedule-trigger"] = "Manual"
	labels["sap.io/schedule-run"] = name
	labels["sap.io/manual-run"] = "true"
	annotations := copyScheduleMap(spec.Annotations)
	annotations["sap.io/schedule-time"] = started.Format(time.RFC3339)
	annotations["sap.io/manual-triggered-at"] = started.Format(time.RFC3339)

	parallelism := defaultInt32(spec.Job.Parallelism, 1)
	backoffLimit := defaultInt32(spec.Job.BackoffLimit, 2)
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   s.Namespace,
			Labels:      labels,
			Annotations: annotations,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: sapv1alpha1.GroupVersion.String(),
					Kind:       "Schedule",
					Name:       s.Name,
					UID:        s.UID,
					Controller: boolPtr(true),
				},
			},
		},
		Spec: batchv1.JobSpec{
			Parallelism:  &parallelism,
			BackoffLimit: &backoffLimit,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					AutomountServiceAccountToken: boolPtr(false),
					RestartPolicy:                corev1.RestartPolicyNever,
					SecurityContext: &corev1.PodSecurityContext{
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
					},
					Containers: []corev1.Container{
						{
							Name:      "job",
							Image:     spec.Image,
							Command:   append([]string(nil), spec.Command...),
							Args:      append([]string(nil), spec.Args...),
							Env:       schedulePodEnv(spec.Env),
							EnvFrom:   schedulePodEnvFrom(spec.Secrets),
							Resources: schedulePodResources(spec.Resources),
							SecurityContext: &corev1.SecurityContext{
								Privileged:               boolPtr(false),
								AllowPrivilegeEscalation: boolPtr(false),
							},
						},
					},
				},
			},
		},
	}
	if spec.Job.TimeoutSeconds > 0 {
		seconds := int64(spec.Job.TimeoutSeconds)
		job.Spec.ActiveDeadlineSeconds = &seconds
	}
	return job
}

func (a *API) patchScheduleRunStatus(ctx context.Context, s *sapv1alpha1.Schedule, started time.Time, phase, message string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Schedule{}
		if err := a.Client.Get(ctx, client.ObjectKeyFromObject(s), latest); err != nil {
			return err
		}
		latest.Status.LastScheduleTime = started.Format(time.RFC3339)
		latest.Status.LastRunStatus = phase
		latest.Status.LastRunMessage = message
		return a.Client.Status().Update(ctx, latest)
	})
}

func schedulePodEnv(in []sapruntime.EnvVar) []corev1.EnvVar {
	if len(in) == 0 {
		return nil
	}
	out := make([]corev1.EnvVar, 0, len(in))
	for _, e := range in {
		item := corev1.EnvVar{Name: e.Name, Value: e.Value}
		if e.SecretRef != nil {
			item.ValueFrom = &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: e.SecretRef.Name},
					Key:                  scheduleSecretKeyOrDefault(e.SecretRef.Key),
				},
			}
		}
		out = append(out, item)
	}
	return out
}

func schedulePodEnvFrom(in []sapruntime.SecretRef) []corev1.EnvFromSource {
	if len(in) == 0 {
		return nil
	}
	out := make([]corev1.EnvFromSource, 0, len(in))
	for _, s := range in {
		out = append(out, corev1.EnvFromSource{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: s.Name}}})
	}
	return out
}

func schedulePodResources(in sapruntime.ResourceRequirements) corev1.ResourceRequirements {
	reqCPU, reqMem, limCPU, limMem := "100m", "128Mi", "500m", "512Mi"
	if in.CPU != "" {
		reqCPU, limCPU = in.CPU, in.CPU
	}
	if in.Memory != "" {
		reqMem, limMem = in.Memory, in.Memory
	}
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(reqCPU),
			corev1.ResourceMemory: resource.MustParse(reqMem),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(limCPU),
			corev1.ResourceMemory: resource.MustParse(limMem),
		},
	}
}

func scheduleSecretKeyOrDefault(key string) string {
	if key == "" {
		return "value"
	}
	return key
}

func copyScheduleMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

// ListBuilds GET .../builds
func (a *API) ListBuilds(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	appName := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	var list sapv1alpha1.BuildList
	if err := a.Client.List(r.Context(), &list, client.InNamespace(ns)); err != nil {
		handleK8sError(w, err)
		return
	}
	var items []sapv1alpha1.Build
	for i := range list.Items {
		if list.Items[i].Spec.Application == appName {
			items = append(items, list.Items[i])
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreationTimestamp.After(items[j].CreationTimestamp.Time)
	})
	out := make([]dto.BuildResponse, 0, len(items))
	for i := range items {
		out = append(out, buildToDTO(&items[i]))
	}
	response.JSON(w, http.StatusOK, out)
}

// CreateBuild POST .../builds — only creates Build CR (no Tekton).
func (a *API) CreateBuild(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	appName := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	var req dto.CreateBuildRequest
	_ = decodeJSON(r, &req) // optional body

	// Ensure application exists
	var app sapv1alpha1.Application
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: appName}, &app); err != nil {
		handleK8sError(w, err)
		return
	}

	gl := gitlab.NewClient(gitlab.LoadConfig())
	check := gl.CheckSource(app.Spec.Source.GitURL, app.Spec.Source.Branch, project, appName)
	if !check.Ready {
		response.Error(w, http.StatusBadRequest, "SOURCE_NOT_READY", check.Message+"。 "+check.Hint)
		return
	}

	buildName := appName + "-" + randomSuffix()
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{
			Name:      buildName,
			Namespace: ns,
			Labels: map[string]string{
				"sap.io/project":     project,
				"sap.io/application": appName,
			},
		},
		Spec: sapv1alpha1.BuildSpec{
			Application: appName,
			GitRevision: req.GitRevision,
			PipelineRef: "sap-build-standard",
		},
	}
	if b.Spec.GitRevision == "" {
		b.Spec.GitRevision = app.Spec.Source.Branch
	}
	if b.Spec.GitRevision == "" {
		b.Spec.GitRevision = "main"
	}

	if err := a.Client.Create(r.Context(), b); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, buildToDTO(b))
}

// GetBuild GET .../builds/{buildID}
func (a *API) GetBuild(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	buildID := chi.URLParam(r, "buildID")
	ns := k8s.ProjectNamespace(project)

	var b sapv1alpha1.Build
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: buildID}, &b); err != nil {
		handleK8sError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, buildToDTO(&b))
}

func defaultStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func (a *API) resolveFunctionGitBranch(fn *sapv1alpha1.Function, requested string) string {
	if branch := strings.TrimSpace(requested); branch != "" {
		return branch
	}
	if branch := strings.TrimSpace(fn.Spec.Source.Branch); branch != "" {
		return branch
	}
	repoURL := strings.TrimSpace(fn.Spec.Source.RepoURL)
	group, repo, ok := gitlab.ParseGitURL(repoURL)
	if ok {
		gl := gitlab.NewClient(gitlab.LoadConfig())
		if gl.Enabled() {
			if project, err := gl.GetProject(group, repo); err == nil && strings.TrimSpace(project.DefaultBranch) != "" {
				return strings.TrimSpace(project.DefaultBranch)
			}
		}
	}
	return "main"
}

func defaultInt32(v, def int32) int32 {
	if v == 0 {
		return def
	}
	return v
}

func randomSuffix() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func defaultPaths(paths []string) []string {
	if len(paths) == 0 {
		return []string{"/"}
	}
	return paths
}

func (a *API) writeFunctionWorkspaceSnapshot(ctx context.Context, fn *sapv1alpha1.Function, project string, generated fnlang.GeneratedProject, overwrite bool) (string, error) {
	name := functionWorkspaceConfigMapName(fn.Name)
	filesJSON, err := json.Marshal(generated.Files)
	if err != nil {
		return "", err
	}
	metadataJSON, err := json.Marshal(map[string]any{
		"name":        generated.Name,
		"project":     project,
		"language":    generated.Language,
		"runtime":     generated.Runtime,
		"description": generated.Description,
		"entrypoint":  generated.Entrypoint,
		"build":       generated.Build,
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", err
	}
	labels := map[string]string{
		"sap.io/project":        project,
		"sap.io/function":       fn.Name,
		"sap.io/workspace":      "function-draft",
		"sap.io/workspace-kind": "snapshot",
	}
	data := map[string]string{
		"files.json":    string(filesJSON),
		"metadata.json": string(metadataJSON),
	}

	var existing corev1.ConfigMap
	err = a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: name}, &existing)
	if apierrors.IsNotFound(err) {
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: fn.Namespace,
				Labels:    labels,
			},
			Data: data,
		}
		if err := a.Client.Create(ctx, cm); err != nil {
			return "", err
		}
		return name, nil
	}
	if err != nil {
		return "", err
	}
	if !overwrite {
		return "", apierrors.NewAlreadyExists(corev1.Resource("configmaps"), name)
	}
	if existing.Labels == nil {
		existing.Labels = map[string]string{}
	}
	for k, v := range labels {
		existing.Labels[k] = v
	}
	existing.Data = data
	if err := a.Client.Update(ctx, &existing); err != nil {
		return "", err
	}
	return name, nil
}

func (a *API) readFunctionWorkspaceFiles(ctx context.Context, fn *sapv1alpha1.Function, project string) ([]dto.GeneratedFunctionFileDTO, string, error) {
	serviceName := functionWorkspaceName(fn.Name)
	var svc corev1.Service
	if err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: serviceName}, &svc); err == nil {
		endpoint := fmt.Sprintf("http://%s.%s.svc.cluster.local:3100/snapshot", serviceName, fn.Namespace)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err == nil {
			client := &http.Client{Timeout: 5 * time.Second}
			res, err := client.Do(req)
			if err == nil {
				defer res.Body.Close()
				if res.StatusCode == http.StatusOK {
					body, err := io.ReadAll(res.Body)
					if err == nil {
						var files []dto.GeneratedFunctionFileDTO
						if err := json.Unmarshal(body, &files); err == nil {
							return normalizeGeneratedFiles(files), "", nil
						}
					}
				}
			}
		}
	}
	files, err := a.readFunctionWorkspaceSnapshot(ctx, fn)
	if err != nil {
		return nil, "", err
	}
	return files, "workspace sync sidecar unavailable; saved last generated snapshot", nil
}

func (a *API) readFunctionWorkspaceSnapshot(ctx context.Context, fn *sapv1alpha1.Function) ([]dto.GeneratedFunctionFileDTO, error) {
	var cm corev1.ConfigMap
	if err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: functionWorkspaceConfigMapName(fn.Name)}, &cm); err != nil {
		return nil, err
	}
	var files []dto.GeneratedFunctionFileDTO
	if err := json.Unmarshal([]byte(cm.Data["files.json"]), &files); err != nil {
		return nil, err
	}
	return normalizeGeneratedFiles(files), nil
}

func (a *API) saveFunctionWorkspaceSnapshot(ctx context.Context, fn *sapv1alpha1.Function, project string, files []dto.GeneratedFunctionFileDTO) (string, error) {
	files = normalizeGeneratedFiles(files)
	filesJSON, err := json.Marshal(files)
	if err != nil {
		return "", err
	}
	sha := functionFilesSHA(files)
	metadataJSON, err := json.Marshal(map[string]any{
		"name":        fn.Name,
		"project":     project,
		"language":    fn.Spec.Language,
		"runtime":     fn.Spec.Runtime,
		"entrypoint":  fn.Spec.Entrypoint,
		"snapshotSHA": sha,
		"savedAt":     time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", err
	}
	cmName := functionWorkspaceConfigMapName(fn.Name)
	var cm corev1.ConfigMap
	if err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: cmName}, &cm); err != nil {
		return "", err
	}
	if cm.Labels == nil {
		cm.Labels = map[string]string{}
	}
	cm.Labels["sap.io/project"] = project
	cm.Labels["sap.io/function"] = fn.Name
	cm.Labels["sap.io/workspace"] = "function-draft"
	cm.Labels["sap.io/workspace-kind"] = "snapshot"
	cm.Labels["sap.io/snapshot-sha"] = sha
	cm.Data = map[string]string{
		"files.json":    string(filesJSON),
		"metadata.json": string(metadataJSON),
	}
	if err := a.Client.Update(ctx, &cm); err != nil {
		return "", err
	}
	return sha, nil
}

func (a *API) upsertFunctionWorkspaceSnapshot(ctx context.Context, fn *sapv1alpha1.Function, project string, files []dto.GeneratedFunctionFileDTO) (string, error) {
	files = normalizeGeneratedFiles(files)
	filesJSON, err := json.Marshal(files)
	if err != nil {
		return "", err
	}
	sha := functionFilesSHA(files)
	metadataJSON, err := json.Marshal(map[string]any{
		"name":        fn.Name,
		"project":     project,
		"language":    fn.Spec.Language,
		"runtime":     fn.Spec.Runtime,
		"entrypoint":  fn.Spec.Entrypoint,
		"snapshotSHA": sha,
		"syncedAt":    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", err
	}
	cmName := functionWorkspaceConfigMapName(fn.Name)
	var cm corev1.ConfigMap
	err = a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: cmName}, &cm)
	if apierrors.IsNotFound(err) {
		cm = corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      cmName,
				Namespace: fn.Namespace,
				Labels: map[string]string{
					"sap.io/project":        project,
					"sap.io/function":       fn.Name,
					"sap.io/workspace":      "function-draft",
					"sap.io/workspace-kind": "snapshot",
					"sap.io/snapshot-sha":   sha,
				},
			},
			Data: map[string]string{
				"files.json":    string(filesJSON),
				"metadata.json": string(metadataJSON),
			},
		}
		if err := a.Client.Create(ctx, &cm); err != nil {
			return "", err
		}
		return sha, nil
	}
	if err != nil {
		return "", err
	}
	if cm.Labels == nil {
		cm.Labels = map[string]string{}
	}
	cm.Labels["sap.io/project"] = project
	cm.Labels["sap.io/function"] = fn.Name
	cm.Labels["sap.io/workspace"] = "function-draft"
	cm.Labels["sap.io/workspace-kind"] = "snapshot"
	cm.Labels["sap.io/snapshot-sha"] = sha
	cm.Data = map[string]string{
		"files.json":    string(filesJSON),
		"metadata.json": string(metadataJSON),
	}
	if err := a.Client.Update(ctx, &cm); err != nil {
		return "", err
	}
	return sha, nil
}

func gitFilesToWorkspaceFiles(files []gitlab.FileAction, sourcePath string) []dto.GeneratedFunctionFileDTO {
	prefix := strings.Trim(strings.TrimSpace(filepathToSlash(sourcePath)), "/")
	if prefix == "." {
		prefix = ""
	}
	out := make([]dto.GeneratedFunctionFileDTO, 0, len(files))
	for _, file := range files {
		path := strings.Trim(filepathToSlash(file.Path), "/")
		if prefix != "" {
			if path == prefix {
				continue
			}
			if !strings.HasPrefix(path, prefix+"/") {
				continue
			}
			path = strings.TrimPrefix(path, prefix+"/")
		}
		out = append(out, dto.GeneratedFunctionFileDTO{Path: path, Content: file.Content})
	}
	return normalizeGeneratedFiles(out)
}

func (a *API) restartFunctionWorkspaceDeployment(ctx context.Context, fn *sapv1alpha1.Function) (bool, error) {
	var dep appsv1.Deployment
	if err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: functionWorkspaceName(fn.Name)}, &dep); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	if dep.Spec.Template.Annotations == nil {
		dep.Spec.Template.Annotations = map[string]string{}
	}
	dep.Spec.Template.Annotations["sap.io/workspace-synced-at"] = time.Now().UTC().Format(time.RFC3339Nano)
	if err := a.Client.Update(ctx, &dep); err != nil {
		return false, err
	}
	return true, nil
}

func normalizeGeneratedFiles(files []dto.GeneratedFunctionFileDTO) []dto.GeneratedFunctionFileDTO {
	out := make([]dto.GeneratedFunctionFileDTO, 0, len(files))
	for _, file := range files {
		path := strings.TrimSpace(filepathToSlash(file.Path))
		if path == "" || strings.HasPrefix(path, "../") || strings.HasPrefix(path, "/") {
			continue
		}
		out = append(out, dto.GeneratedFunctionFileDTO{Path: path, Content: file.Content})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

func filepathToSlash(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}

func functionFilesSHA(files []dto.GeneratedFunctionFileDTO) string {
	h := sha1.New()
	files = normalizeGeneratedFiles(files)
	for _, file := range files {
		_, _ = h.Write([]byte(file.Path))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(file.Content))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (a *API) patchFunctionAfterSave(ctx context.Context, fn *sapv1alpha1.Function, snapshotSHA, commitSHA, gitURL, branch string) error {
	latest := &sapv1alpha1.Function{}
	if err := a.Client.Get(ctx, client.ObjectKeyFromObject(fn), latest); err != nil {
		return err
	}
	if latest.Annotations == nil {
		latest.Annotations = map[string]string{}
	}
	latest.Annotations["sap.io/workspace-snapshot-sha"] = snapshotSHA
	latest.Annotations["sap.io/workspace-saved-at"] = time.Now().UTC().Format(time.RFC3339)
	if gitURL != "" {
		latest.Spec.Source.Mode = "git"
		latest.Spec.Source.RepoURL = gitURL
		latest.Spec.Source.Branch = defaultStr(branch, "main")
		latest.Spec.Source.Path = defaultStr(latest.Spec.Source.Path, ".")
	}
	if err := a.Client.Update(ctx, latest); err != nil {
		return err
	}
	if commitSHA != "" {
		status := latest.DeepCopy()
		status.Status.CommitSHA = commitSHA
		return a.Client.Status().Update(ctx, status)
	}
	return nil
}

func (a *API) trySaveFunctionWorkspaceToGit(ctx context.Context, fn *sapv1alpha1.Function, project string, files []dto.GeneratedFunctionFileDTO, req dto.SaveFunctionWorkspaceRequest) (commitSHA, gitURL, warning string) {
	gl := gitlab.NewClient(gitlab.LoadConfig())
	if !gl.Enabled() {
		return "", "", "GitLab disabled; saved workspace snapshot only"
	}
	repoURL := strings.TrimSpace(fn.Spec.Source.RepoURL)
	if repoURL == "" {
		repoURL = fmt.Sprintf("%s/%s/%s.git", strings.TrimRight(gitlab.LoadConfig().BaseURL, "/"), project, fn.Name)
	}
	group, repo, ok := gitlab.ParseGitURL(repoURL)
	if !ok {
		return "", repoURL, "cannot parse function source repo; saved workspace snapshot only"
	}
	branch := a.resolveFunctionGitBranch(fn, req.Branch)
	message := defaultStr(strings.TrimSpace(req.Message), fmt.Sprintf("sap: save function %s", fn.Name))
	commit, err := gl.CommitFiles(ctx, group, repo, branch, message, filesToGitLab(files))
	if err != nil {
		return "", repoURL, "GitLab save failed: " + err.Error()
	}
	if err := gl.EnsureProjectHook(ctx, group, repo, gitLabWebhookURL(), strings.TrimSpace(os.Getenv("SAP_GITLAB_WEBHOOK_SECRET")), branch); err != nil {
		return commit, repoURL, "GitLab webhook setup failed: " + err.Error()
	}
	return commit, repoURL, ""
}

func gitLabWebhookURL() string {
	base := strings.TrimRight(firstNonEmptyStr(
		os.Getenv("SAP_WEBHOOK_BASE_URL"),
		os.Getenv("SAP_PUBLIC_BASE_URL"),
		os.Getenv("SAP_API_URL"),
		"http://console.candide.local",
	), "/")
	return base + "/api/v1/git/webhooks/gitlab"
}

func filesToGitLab(files []dto.GeneratedFunctionFileDTO) []gitlab.FileAction {
	out := make([]gitlab.FileAction, 0, len(files))
	for _, file := range normalizeGeneratedFiles(files) {
		out = append(out, gitlab.FileAction{Path: file.Path, Content: file.Content})
	}
	return out
}

func validateFunctionPublishFiles(fn *sapv1alpha1.Function, project string, files []dto.GeneratedFunctionFileDTO) error {
	registry := fnlang.NewRegistry()
	adapter, ok := registry.Get(fn.Spec.Language)
	if !ok {
		return fmt.Errorf("unsupported function language %q", fn.Spec.Language)
	}
	projectFiles := functionProjectFromFiles(fn, project, files)
	validation := adapter.Validate(projectFiles)
	if len(validation) == 0 {
		return nil
	}
	messages := make([]string, 0, len(validation))
	for _, item := range validation {
		messages = append(messages, item.Error())
	}
	return fmt.Errorf("%s", strings.Join(messages, "; "))
}

func functionProjectFromFiles(fn *sapv1alpha1.Function, project string, files []dto.GeneratedFunctionFileDTO) fnlang.FunctionProject {
	generated := make([]fnlang.GeneratedFile, 0, len(files))
	for _, file := range normalizeGeneratedFiles(files) {
		generated = append(generated, fnlang.GeneratedFile{Path: file.Path, Content: file.Content})
	}
	buildPlan := fnlang.BuildPlan{}
	if fn.Spec.Build != nil {
		buildPlan.Strategy = fn.Spec.Build.Strategy
	}
	return fnlang.FunctionProject{
		Name:       fn.Name,
		Project:    project,
		Language:   fn.Spec.Language,
		Runtime:    fn.Spec.Runtime,
		Entrypoint: fn.Spec.Entrypoint,
		Build:      buildPlan,
		Files:      generated,
	}
}

func (a *API) upsertFunctionApplication(ctx context.Context, fn *sapv1alpha1.Function, project, gitURL, branch string, req dto.PublishFunctionRequest) (*sapv1alpha1.Application, error) {
	ns := k8s.ProjectNamespace(project)
	route := req.Route
	if route == nil && fn.Spec.Route != nil {
		route = &dto.RouteDTO{
			Hosts: append([]string(nil), fn.Spec.Route.Hosts...),
			Paths: append([]string(nil), fn.Spec.Route.Paths...),
		}
	}
	if route == nil || len(route.Hosts) == 0 {
		route = &dto.RouteDTO{
			Hosts: []string{fmt.Sprintf("%s.%s.candide.local", fn.Name, project)},
			Paths: []string{"/"},
		}
	}
	scaling := req.Scaling
	sourcePath := defaultStr(strings.TrimSpace(fn.Spec.Source.Path), ".")
	appSpec := sapv1alpha1.ApplicationSpec{
		Project: project,
		Runtime: "http",
		Source: sapv1alpha1.ApplicationSource{
			GitURL:     gitlab.NormalizeGitURL(gitURL, gitlab.LoadConfig()),
			Branch:     defaultStr(branch, "main"),
			SubPath:    defaultStr(sourcePath, "./"),
			Dockerfile: functionDockerfile(fn),
		},
		Port:      defaultInt32(req.Port, 8080),
		Route:     &sapv1alpha1.ApplicationRoute{Hosts: append([]string(nil), route.Hosts...), Paths: defaultPaths(route.Paths)},
		Resources: fn.Spec.Resources,
		Env:       mergeFunctionPublishEnv(fn.Spec.Env, req.Env),
		Secrets:   append([]sapv1alpha1.SecretRef(nil), fn.Spec.Secrets...),
	}
	if scaling != nil {
		appSpec.Scaling = &sapv1alpha1.ApplicationScaling{
			MinScale:          scaling.MinScale,
			MaxScale:          scaling.MaxScale,
			TargetConcurrency: scaling.TargetConcurrency,
		}
	} else {
		appSpec.Scaling = &sapv1alpha1.ApplicationScaling{MinScale: 0, MaxScale: 10, TargetConcurrency: 100}
	}
	var app sapv1alpha1.Application
	key := client.ObjectKey{Namespace: ns, Name: fn.Name}
	if err := a.Client.Get(ctx, key, &app); err != nil {
		if !apierrors.IsNotFound(err) {
			return nil, err
		}
		app = sapv1alpha1.Application{
			ObjectMeta: metav1.ObjectMeta{
				Name:      fn.Name,
				Namespace: ns,
				Labels: map[string]string{
					"sap.io/project":     project,
					"sap.io/application": fn.Name,
					"sap.io/function":    fn.Name,
					"sap.io/runtime":     "http",
				},
				Annotations: map[string]string{
					"sap.io/function-source":  fn.Name,
					"sap.io/function-runtime": fn.Spec.Runtime,
				},
			},
			Spec: appSpec,
		}
		if err := a.Client.Create(ctx, &app); err != nil {
			return nil, err
		}
		return &app, nil
	}
	if app.Labels["sap.io/function"] != fn.Name {
		return nil, apierrors.NewAlreadyExists(sapv1alpha1.GroupVersion.WithResource("applications").GroupResource(), fn.Name)
	}
	if app.Labels == nil {
		app.Labels = map[string]string{}
	}
	app.Labels["sap.io/project"] = project
	app.Labels["sap.io/application"] = fn.Name
	app.Labels["sap.io/function"] = fn.Name
	app.Labels["sap.io/runtime"] = "http"
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	app.Annotations["sap.io/function-source"] = fn.Name
	app.Annotations["sap.io/function-runtime"] = fn.Spec.Runtime
	app.Spec = appSpec
	if err := a.Client.Update(ctx, &app); err != nil {
		return nil, err
	}
	return &app, nil
}

func applicationConfigMapName(appName string) string {
	return "sap-app-" + appName + "-config"
}

func applicationConfigFileRefs(app *sapv1alpha1.Application) []applicationConfigFileRef {
	if app == nil || app.Annotations == nil {
		return nil
	}
	raw := strings.TrimSpace(app.Annotations[applicationConfigFilesAnnotation])
	if raw == "" {
		return nil
	}
	var refs []applicationConfigFileRef
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil
	}
	out := make([]applicationConfigFileRef, 0, len(refs))
	for _, ref := range refs {
		if ref.ConfigMap == "" || ref.Key == "" || ref.MountPath == "" {
			continue
		}
		out = append(out, ref)
	}
	return out
}

func findConfigFileRef(refs []applicationConfigFileRef, mountPath string) (applicationConfigFileRef, bool) {
	for _, ref := range refs {
		if ref.MountPath == mountPath {
			return ref, true
		}
	}
	return applicationConfigFileRef{}, false
}

func normalizeConfigMountPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("mountPath is required")
	}
	if !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("mountPath must be an absolute container path")
	}
	if strings.Contains(path, "\x00") || strings.Contains(path, "..") {
		return "", fmt.Errorf("mountPath must not contain '..' or NUL")
	}
	if strings.HasSuffix(path, "/") {
		return "", fmt.Errorf("mountPath must point to a file, not a directory")
	}
	return path, nil
}

func configKeyForMountPath(path string) string {
	base := path
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	base = sanitizeConfigKeyPart(base)
	sum := sha1.Sum([]byte(path))
	short := hex.EncodeToString(sum[:])[:12]
	key := "file-" + short
	if base != "" {
		key += "-" + base
	}
	if len(key) > 253 {
		return key[:253]
	}
	return key
}

func sanitizeConfigKeyPart(in string) string {
	var b strings.Builder
	for _, r := range in {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

func (a *API) upsertApplicationConfigMap(ctx context.Context, app *sapv1alpha1.Application, cmName, key, content string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var cm corev1.ConfigMap
		err := a.Client.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: cmName}, &cm)
		if apierrors.IsNotFound(err) {
			cm = corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      cmName,
					Namespace: app.Namespace,
					Labels: map[string]string{
						"app.kubernetes.io/part-of": "sap",
						"sap.io/project":            app.Spec.Project,
						"sap.io/application":        app.Name,
					},
				},
				Data: map[string]string{key: content},
			}
			return a.Client.Create(ctx, &cm)
		}
		if err != nil {
			return err
		}
		if cm.Labels == nil {
			cm.Labels = map[string]string{}
		}
		cm.Labels["app.kubernetes.io/part-of"] = "sap"
		cm.Labels["sap.io/project"] = app.Spec.Project
		cm.Labels["sap.io/application"] = app.Name
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[key] = content
		return a.Client.Update(ctx, &cm)
	})
}

func (a *API) patchApplicationConfigRefs(ctx context.Context, app *sapv1alpha1.Application, ref applicationConfigFileRef) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Application{}
		if err := a.Client.Get(ctx, client.ObjectKeyFromObject(app), latest); err != nil {
			return err
		}
		refs := applicationConfigFileRefs(latest)
		replaced := false
		for i := range refs {
			if refs[i].MountPath == ref.MountPath {
				refs[i] = ref
				replaced = true
				break
			}
		}
		if !replaced {
			refs = append(refs, ref)
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i].MountPath < refs[j].MountPath })
		raw, err := json.Marshal(refs)
		if err != nil {
			return err
		}
		if latest.Annotations == nil {
			latest.Annotations = map[string]string{}
		}
		latest.Annotations[applicationConfigFilesAnnotation] = string(raw)
		latest.Annotations[applicationConfigRevisionAnnotation] = time.Now().UTC().Format(time.RFC3339Nano)
		return a.Client.Update(ctx, latest)
	})
}

func functionDockerfile(fn *sapv1alpha1.Function) string {
	if fn.Spec.Language == sapv1alpha1.FunctionLanguagePython ||
		fn.Spec.Language == sapv1alpha1.FunctionLanguageGolang ||
		fn.Spec.Language == sapv1alpha1.FunctionLanguageRust {
		return "Dockerfile"
	}
	return "Dockerfile"
}

func mergeFunctionPublishEnv(base []sapv1alpha1.EnvVar, override []dto.EnvVarDTO) []sapv1alpha1.EnvVar {
	out := append([]sapv1alpha1.EnvVar(nil), base...)
	for _, item := range override {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		out = append(out, sapv1alpha1.EnvVar{Name: name, Value: item.Value})
	}
	return out
}

func (a *API) ensureApplicationArgoApplication(ctx context.Context, app *sapv1alpha1.Application) error {
	name := k8s.ArgoApplicationName(app.Spec.Project, app.Name)
	desired := argoApplicationObject(name, app)
	existing := &unstructured.Unstructured{}
	existing.SetAPIVersion("argoproj.io/v1alpha1")
	existing.SetKind("Application")
	key := client.ObjectKey{Namespace: k8s.ArgoCDNamespace, Name: name}
	if err := a.Client.Get(ctx, key, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return a.Client.Create(ctx, desired)
		}
		return err
	}
	existing.SetLabels(desired.GetLabels())
	existing.SetFinalizers(desired.GetFinalizers())
	existing.Object["spec"] = desired.Object["spec"]
	return a.Client.Update(ctx, existing)
}

func argoApplicationObject(name string, app *sapv1alpha1.Application) *unstructured.Unstructured {
	labels := map[string]any{
		"app.kubernetes.io/part-of": "sap",
		"sap.io/project":            app.Spec.Project,
	}
	if fn := strings.TrimSpace(app.Labels["sap.io/function"]); fn != "" {
		labels["sap.io/function"] = fn
	}
	obj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "Application",
			"metadata": map[string]any{
				"name":       name,
				"namespace":  k8s.ArgoCDNamespace,
				"labels":     labels,
				"finalizers": []any{"resources-finalizer.argocd.argoproj.io"},
			},
			"spec": map[string]any{
				"project": argoProjectName(app.Spec.Project),
				"source": map[string]any{
					"repoURL":        deployRepoURL(),
					"targetRevision": deployRepoRevision(),
					"path":           fmt.Sprintf("projects/%s/apps/%s", app.Spec.Project, app.Name),
				},
				"destination": map[string]any{
					"server":    "https://kubernetes.default.svc",
					"namespace": app.Namespace,
				},
				"syncPolicy": map[string]any{
					"automated": map[string]any{
						"prune":    false,
						"selfHeal": true,
					},
					"syncOptions": []any{"CreateNamespace=false"},
				},
				"ignoreDifferences": []any{
					map[string]any{
						"group": "serving.knative.dev",
						"kind":  "Service",
						"jsonPointers": []any{
							"/spec/template/spec/containerConcurrency",
							"/spec/template/spec/timeoutSeconds",
							"/spec/template/spec/enableServiceLinks",
							"/spec/template/spec/containers/0/readinessProbe",
							"/spec/template/spec/containers/0/ports/0/protocol",
							"/metadata/annotations/argocd.argoproj.io~1tracking-id",
							"/metadata/annotations/kubectl.kubernetes.io~1last-applied-configuration",
							"/metadata/annotations/serving.knative.dev~1creator",
							"/metadata/annotations/serving.knative.dev~1lastModifier",
						},
					},
				},
			},
		},
	}
	return obj
}

func argoProjectName(project string) string {
	return "sap-" + project
}

func deployRepoURL() string {
	if v := strings.TrimSpace(os.Getenv("SAP_DEPLOY_REPO_URL")); v != "" {
		return v
	}
	return "http://gitlab.candide.local/sap/deploy.git"
}

func deployRepoRevision() string {
	if v := strings.TrimSpace(os.Getenv("SAP_DEPLOY_REPO_BRANCH")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("SAP_DEPLOY_REPO_REVISION")); v != "" {
		return v
	}
	return "main"
}

func (a *API) createFunctionBuild(ctx context.Context, fn *sapv1alpha1.Function, app *sapv1alpha1.Application, project, commitSHA string) (*sapv1alpha1.Build, error) {
	buildName := fn.Name + "-" + randomSuffix()
	build := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{
			Name:      buildName,
			Namespace: app.Namespace,
			Labels: map[string]string{
				"sap.io/project":     project,
				"sap.io/application": app.Name,
				"sap.io/function":    fn.Name,
			},
			Annotations: map[string]string{
				"sap.io/function-source": fn.Name,
			},
		},
		Spec: sapv1alpha1.BuildSpec{
			Application: app.Name,
			GitRevision: commitSHA,
			PipelineRef: "sap-build-standard",
		},
	}
	if err := a.Client.Create(ctx, build); err != nil {
		return nil, err
	}
	return build, nil
}

func (a *API) patchFunctionAfterPublish(ctx context.Context, fn *sapv1alpha1.Function, app *sapv1alpha1.Application, build *sapv1alpha1.Build) error {
	latest := &sapv1alpha1.Function{}
	if err := a.Client.Get(ctx, client.ObjectKeyFromObject(fn), latest); err != nil {
		return err
	}
	latest.Status.Phase = sapv1alpha1.FunctionPhaseBuilding
	latest.Status.LatestBuild = build.Name
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		latest.Status.URL = functionApplicationURL(app)
	} else {
		latest.Status.URL = ""
	}
	return a.Client.Status().Update(ctx, latest)
}

func functionApplicationURL(app *sapv1alpha1.Application) string {
	if app.Status.URL != "" {
		return app.Status.URL
	}
	if app.Spec.Route != nil && len(app.Spec.Route.Hosts) > 0 {
		return "http://" + app.Spec.Route.Hosts[0]
	}
	return ""
}

func (a *API) ensureFunctionWorkspaceDeployment(ctx context.Context, fn *sapv1alpha1.Function, project, image string) error {
	name := functionWorkspaceName(fn.Name)
	labels := functionWorkspaceLabels(project, fn.Name)
	replicas := int32(1)
	dep := &appsv1.Deployment{}
	err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: name}, dep)
	if apierrors.IsNotFound(err) {
		dep = functionWorkspaceDeployment(fn, project, image, replicas)
		return a.Client.Create(ctx, dep)
	}
	if err != nil {
		return err
	}
	if dep.Labels == nil {
		dep.Labels = map[string]string{}
	}
	for k, v := range labels {
		dep.Labels[k] = v
	}
	dep.Spec.Replicas = &replicas
	dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
	if dep.Spec.Template.Labels == nil {
		dep.Spec.Template.Labels = map[string]string{}
	}
	for k, v := range labels {
		dep.Spec.Template.Labels[k] = v
	}
	dep.Spec.Template.Spec.AutomountServiceAccountToken = boolPtr(false)
	dep.Spec.Template.Spec.SecurityContext = workspacePodSecurityContext()
	dep.Spec.Template.Spec.InitContainers = functionWorkspaceInitContainers(fn)
	dep.Spec.Template.Spec.Containers = functionWorkspaceContainers(fn, project, image)
	dep.Spec.Template.Spec.Volumes = functionWorkspaceVolumes(fn)
	return a.Client.Update(ctx, dep)
}

func (a *API) ensureFunctionWorkspaceService(ctx context.Context, fn *sapv1alpha1.Function, project string) error {
	name := functionWorkspaceName(fn.Name)
	labels := functionWorkspaceLabels(project, fn.Name)
	var svc corev1.Service
	err := a.Client.Get(ctx, client.ObjectKey{Namespace: fn.Namespace, Name: name}, &svc)
	if apierrors.IsNotFound(err) {
		svc = corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: fn.Namespace, Labels: labels},
			Spec: corev1.ServiceSpec{
				Selector: labels,
				Ports: []corev1.ServicePort{
					{Name: "http", Port: 3000, TargetPort: intstr.FromString("http")},
					{Name: "sync", Port: 3100, TargetPort: intstr.FromString("sync")},
				},
			},
		}
		return a.Client.Create(ctx, &svc)
	}
	if err != nil {
		return err
	}
	if svc.Labels == nil {
		svc.Labels = map[string]string{}
	}
	for k, v := range labels {
		svc.Labels[k] = v
	}
	svc.Spec.Selector = labels
	svc.Spec.Ports = []corev1.ServicePort{
		{Name: "http", Port: 3000, TargetPort: intstr.FromString("http")},
		{Name: "sync", Port: 3100, TargetPort: intstr.FromString("sync")},
	}
	return a.Client.Update(ctx, &svc)
}

func functionWorkspaceDeployment(fn *sapv1alpha1.Function, project, image string, replicas int32) *appsv1.Deployment {
	labels := functionWorkspaceLabels(project, fn.Name)
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: functionWorkspaceName(fn.Name), Namespace: fn.Namespace, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					AutomountServiceAccountToken: boolPtr(false),
					SecurityContext:              workspacePodSecurityContext(),
					InitContainers:               functionWorkspaceInitContainers(fn),
					Containers:                   functionWorkspaceContainers(fn, project, image),
					Volumes:                      functionWorkspaceVolumes(fn),
				},
			},
		},
	}
}

func functionWorkspaceInitContainers(fn *sapv1alpha1.Function) []corev1.Container {
	script := `import json, os
from pathlib import Path
root = Path("/workspace")
root.mkdir(parents=True, exist_ok=True)
for item in json.load(open("/snapshot/files.json")):
    rel = item["Path"] if "Path" in item else item["path"]
    content = item["Content"] if "Content" in item else item["content"]
    target = (root / rel).resolve()
    if not str(target).startswith(str(root.resolve())):
        raise SystemExit(f"unsafe path: {rel}")
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(content)
`
	return []corev1.Container{
		{
			Name:    "restore-snapshot",
			Image:   "python:3.12-alpine",
			Command: []string{"python", "-c", script},
			VolumeMounts: []corev1.VolumeMount{
				{Name: "workspace", MountPath: "/workspace"},
				{Name: "snapshot", MountPath: "/snapshot", ReadOnly: true},
			},
			Resources:       workspaceSmallResources(),
			SecurityContext: workspaceContainerSecurityContext(),
		},
	}
}

func functionWorkspaceContainers(fn *sapv1alpha1.Function, project, image string) []corev1.Container {
	basePath := functionWorkspaceProxyPath(project, fn.Name)
	entryFile := functionWorkspaceEntryFile(fn)
	editorArgs := []string{
		"--host=0.0.0.0",
		"--port=3000",
		"--without-connection-token",
		"--server-base-path=" + basePath,
		"--default-folder=/workspace",
	}
	if entryFile != "" {
		editorArgs = append(editorArgs, "/workspace/"+entryFile)
	}
	return []corev1.Container{
		{
			Name:           "editor",
			Image:          image,
			Args:           editorArgs,
			Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: 3000}},
			StartupProbe:   workspaceTCPProbe("http", 60),
			ReadinessProbe: workspaceTCPProbe("http", 3),
			VolumeMounts: []corev1.VolumeMount{
				{Name: "workspace", MountPath: "/workspace"},
			},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("100m"),
					corev1.ResourceMemory: resource.MustParse("256Mi"),
				},
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("1000m"),
					corev1.ResourceMemory: resource.MustParse("1Gi"),
				},
			},
			SecurityContext: workspaceContainerSecurityContext(),
		},
		{
			Name:           "sync",
			Image:          "python:3.12-alpine",
			Command:        []string{"python", "-c", workspaceSyncServerScript()},
			Ports:          []corev1.ContainerPort{{Name: "sync", ContainerPort: 3100}},
			StartupProbe:   workspaceTCPProbe("sync", 30),
			ReadinessProbe: workspaceTCPProbe("sync", 3),
			VolumeMounts: []corev1.VolumeMount{
				{Name: "workspace", MountPath: "/workspace"},
			},
			Resources:       workspaceSmallResources(),
			SecurityContext: workspaceContainerSecurityContext(),
		},
	}
}

func workspaceTCPProbe(port string, failureThreshold int32) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString(port)},
		},
		InitialDelaySeconds: 1,
		PeriodSeconds:       2,
		TimeoutSeconds:      1,
		FailureThreshold:    failureThreshold,
	}
}

func workspaceSyncServerScript() string {
	return `import json, os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

ROOT = Path("/workspace").resolve()
SKIP_DIRS = {".git", "node_modules", "__pycache__", ".venv", "vendor"}

def collect_files():
    files = []
    for root, dirs, names in os.walk(ROOT):
        dirs[:] = [d for d in dirs if d not in SKIP_DIRS]
        for name in names:
            path = (Path(root) / name).resolve()
            if not str(path).startswith(str(ROOT)):
                continue
            rel = path.relative_to(ROOT).as_posix()
            try:
                content = path.read_text()
            except UnicodeDecodeError:
                continue
            files.append({"path": rel, "content": content})
    files.sort(key=lambda item: item["path"])
    return files

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/snapshot":
            self.send_response(404)
            self.end_headers()
            return
        payload = json.dumps(collect_files()).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, fmt, *args):
        return

HTTPServer(("0.0.0.0", 3100), Handler).serve_forever()
`
}

func functionWorkspaceVolumes(fn *sapv1alpha1.Function) []corev1.Volume {
	return []corev1.Volume{
		{Name: "workspace", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{Name: "snapshot", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: functionWorkspaceConfigMapName(fn.Name)},
		}}},
	}
}

func workspaceSmallResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("25m"),
			corev1.ResourceMemory: resource.MustParse("64Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("200m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
	}
}

func workspacePodSecurityContext() *corev1.PodSecurityContext {
	return &corev1.PodSecurityContext{
		RunAsNonRoot: boolPtr(true),
		RunAsUser:    int64Ptr(1000),
		RunAsGroup:   int64Ptr(1000),
		FSGroup:      int64Ptr(1000),
		SeccompProfile: &corev1.SeccompProfile{
			Type: corev1.SeccompProfileTypeRuntimeDefault,
		},
	}
}

func workspaceContainerSecurityContext() *corev1.SecurityContext {
	return &corev1.SecurityContext{
		Privileged:               boolPtr(false),
		AllowPrivilegeEscalation: boolPtr(false),
		RunAsNonRoot:             boolPtr(true),
		Capabilities: &corev1.Capabilities{
			Drop: []corev1.Capability{"ALL"},
		},
	}
}

func functionWorkspaceLabels(project, functionName string) map[string]string {
	return map[string]string{
		"sap.io/project":   project,
		"sap.io/function":  functionName,
		"sap.io/workspace": "function-editor",
	}
}

func functionWorkspaceName(functionName string) string {
	base := "sap-fn-" + functionName + "-editor"
	if len(base) <= 63 {
		return base
	}
	sum := sha1.Sum([]byte(base))
	suffix := "-" + hex.EncodeToString(sum[:])[:10]
	keep := 63 - len(suffix)
	return strings.TrimRight(base[:keep], "-") + suffix
}

func functionWorkspaceProxyPath(project, functionName string) string {
	return fmt.Sprintf("/api/v1/projects/%s/functions/%s/workspace/proxy", project, functionName)
}

func functionWorkspaceEditorURL(project string, fn *sapv1alpha1.Function) string {
	values := url.Values{}
	values.Set("folder", "/workspace")
	if entryFile := functionWorkspaceEntryFile(fn); entryFile != "" {
		values.Set("file", "/workspace/"+entryFile)
	}
	return functionWorkspaceProxyPath(project, fn.Name) + "/?" + values.Encode()
}

func functionWorkspaceEntryFile(fn *sapv1alpha1.Function) string {
	switch fn.Spec.Language {
	case sapv1alpha1.FunctionLanguageGolang:
		return "main.go"
	case sapv1alpha1.FunctionLanguageRust:
		return "src/main.rs"
	case sapv1alpha1.FunctionLanguagePython:
		return "handler.py"
	default:
		return "README.md"
	}
}

func boolPtr(v bool) *bool {
	return &v
}

func int64Ptr(v int64) *int64 {
	return &v
}

func functionWorkspaceConfigMapName(functionName string) string {
	base := "sap-fn-" + functionName + "-workspace"
	if len(base) <= 63 {
		return base
	}
	sum := sha1.Sum([]byte(base))
	suffix := "-" + hex.EncodeToString(sum[:])[:10]
	keep := 63 - len(suffix)
	return strings.TrimRight(base[:keep], "-") + suffix
}

func validateFunctionDraftInput(req dto.CreateFunctionDraftRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if errs := k8svalidation.IsDNS1123Label(name); len(errs) > 0 {
		return fmt.Errorf("name must be a DNS label: %s", strings.Join(errs, "; "))
	}
	switch strings.ToLower(strings.TrimSpace(req.Language)) {
	case sapv1alpha1.FunctionLanguagePython, sapv1alpha1.FunctionLanguageGolang, sapv1alpha1.FunctionLanguageRust:
	default:
		return fmt.Errorf("language must be python, golang, or rust")
	}
	switch strings.ToLower(strings.TrimSpace(req.Runtime)) {
	case sapv1alpha1.FunctionRuntimeHTTP, sapv1alpha1.FunctionRuntimeWorker:
	default:
		return fmt.Errorf("runtime must be http or worker")
	}
	if mode := strings.TrimSpace(req.Source.Mode); mode != "" && mode != "workspace" && mode != "git" {
		return fmt.Errorf("source.mode must be workspace or git")
	}
	if req.Build != nil {
		switch strategy := strings.TrimSpace(req.Build.Strategy); strategy {
		case "", "buildpacks", "dockerfile":
		default:
			return fmt.Errorf("build.strategy must be buildpacks or dockerfile")
		}
	}
	return nil
}

func defaultFunctionEntrypoint(language, runtimeName, explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	switch language {
	case sapv1alpha1.FunctionLanguagePython:
		if runtimeName == sapv1alpha1.FunctionRuntimeWorker {
			return "handler.main"
		}
		return "handler.handler"
	case sapv1alpha1.FunctionLanguageGolang, sapv1alpha1.FunctionLanguageRust:
		return "main"
	default:
		return ""
	}
}

func defaultFunctionBuildStrategy(language, runtimeName string) string {
	if runtimeName == sapv1alpha1.FunctionRuntimeHTTP {
		return "dockerfile"
	}
	if language == sapv1alpha1.FunctionLanguageGolang || language == sapv1alpha1.FunctionLanguageRust {
		return "dockerfile"
	}
	return "buildpacks"
}

func validateScheduleInput(name, triggerType, cronExpr string, runAt *metav1.Time, runTimes []metav1.Time, applicationRef, functionRef string, tmpl *dto.JobTemplateDTO, job *dto.ScheduleJobDTO) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if errs := k8svalidation.IsDNS1123Label(name); len(errs) > 0 {
		return fmt.Errorf("name must be a DNS label: %s", strings.Join(errs, "; "))
	}
	switch triggerType {
	case sapv1alpha1.ScheduleTriggerCron:
		if !validCronExpression(cronExpr) {
			return fmt.Errorf("cron must be a valid 5-field expression or supported macro")
		}
	case sapv1alpha1.ScheduleTriggerOnce:
		if runAt == nil {
			return fmt.Errorf("runAt is required when triggerType is Once")
		}
	case sapv1alpha1.ScheduleTriggerTimes:
		if len(runTimes) == 0 {
			return fmt.Errorf("runTimes is required when triggerType is Times")
		}
	default:
		return fmt.Errorf("triggerType must be Cron, Once, or Times")
	}
	hasImage := tmpl != nil && strings.TrimSpace(tmpl.Image) != ""
	if !hasImage && strings.TrimSpace(applicationRef) == "" && strings.TrimSpace(functionRef) == "" {
		return fmt.Errorf("template.image, applicationRef, or functionRef is required")
	}
	if strings.TrimSpace(applicationRef) != "" && strings.TrimSpace(functionRef) != "" {
		return fmt.Errorf("applicationRef and functionRef cannot both be set")
	}
	if tmpl != nil {
		for _, env := range tmpl.Env {
			if strings.TrimSpace(env.Name) == "" {
				return fmt.Errorf("template.env.name is required")
			}
			if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil && strings.TrimSpace(env.ValueFrom.SecretKeyRef.Name) == "" {
				return fmt.Errorf("template.env.valueFrom.secretKeyRef.name is required")
			}
		}
		for _, s := range tmpl.Secrets {
			if strings.TrimSpace(s.Name) == "" {
				return fmt.Errorf("template.secrets.name is required")
			}
		}
	}
	if job != nil {
		if job.TimeoutSeconds < 0 {
			return fmt.Errorf("jobTemplate.timeoutSeconds must be >= 0")
		}
		if job.Parallelism < 0 {
			return fmt.Errorf("jobTemplate.parallelism must be >= 0")
		}
		if job.BackoffLimit < 0 {
			return fmt.Errorf("jobTemplate.backoffLimit must be >= 0")
		}
	}
	return nil
}

func normalizeScheduleTriggerType(triggerType, cronExpr, runAt string, runTimes []string) string {
	switch strings.ToLower(strings.TrimSpace(triggerType)) {
	case "", "cron":
		if strings.TrimSpace(triggerType) == "" {
			if strings.TrimSpace(runAt) != "" {
				return sapv1alpha1.ScheduleTriggerOnce
			}
			if len(runTimes) > 0 {
				return sapv1alpha1.ScheduleTriggerTimes
			}
			_ = cronExpr
		}
		return sapv1alpha1.ScheduleTriggerCron
	case "once":
		return sapv1alpha1.ScheduleTriggerOnce
	case "times":
		return sapv1alpha1.ScheduleTriggerTimes
	default:
		return strings.TrimSpace(triggerType)
	}
}

func parseScheduleTriggerTimes(triggerType, runAt string, runTimes []string, timezone string) (*metav1.Time, []metav1.Time, error) {
	switch triggerType {
	case sapv1alpha1.ScheduleTriggerOnce:
		t, err := parseScheduleTime(runAt, timezone)
		if err != nil {
			return nil, nil, err
		}
		return t, nil, nil
	case sapv1alpha1.ScheduleTriggerTimes:
		times, err := parseScheduleTimeList(runTimes, timezone)
		if err != nil {
			return nil, nil, err
		}
		return nil, times, nil
	default:
		return nil, nil, nil
	}
}

func parseScheduleTimeList(values []string, timezone string) ([]metav1.Time, error) {
	out := make([]metav1.Time, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		t, err := parseScheduleTime(value, timezone)
		if err != nil {
			return nil, err
		}
		key := t.Format(time.RFC3339)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Before(&out[j])
	})
	return out, nil
}

func parseScheduleTime(value, timezone string) (*metav1.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("schedule time is required")
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		mt := metav1.NewTime(t)
		return &mt, nil
	}
	loc := time.UTC
	if strings.TrimSpace(timezone) != "" {
		loaded, err := time.LoadLocation(strings.TrimSpace(timezone))
		if err != nil {
			return nil, fmt.Errorf("timezone: %w", err)
		}
		loc = loaded
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, value, loc); err == nil {
			mt := metav1.NewTime(t)
			return &mt, nil
		}
	}
	return nil, fmt.Errorf("schedule time %q must be RFC3339 or yyyy-mm-ddThh:mm", value)
}

func validCronExpression(expr string) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return false
	}
	switch expr {
	case "@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly":
		return true
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false
	}
	for _, f := range fields {
		if f == "" || strings.ContainsAny(f, "\n\r\t") {
			return false
		}
	}
	return true
}

func trimStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if s := strings.TrimSpace(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func validateProjectParam(project string) error {
	project = strings.TrimSpace(project)
	if project == "" {
		return fmt.Errorf("project is required")
	}
	if errs := k8svalidation.IsDNS1123Label(project); len(errs) > 0 {
		return fmt.Errorf("project must be a DNS label: %s", strings.Join(errs, "; "))
	}
	return nil
}

func validateOperationInput(req dto.CreateOperationRequest) error {
	name := strings.TrimSpace(req.Name)
	if name != "" {
		if errs := k8svalidation.IsDNS1123Label(name); len(errs) > 0 {
			return fmt.Errorf("name must be a DNS label: %s", strings.Join(errs, "; "))
		}
	}
	ownerKind := strings.TrimSpace(req.Owner.Kind)
	ownerName := strings.TrimSpace(req.Owner.Name)
	if ownerKind == "" {
		return fmt.Errorf("owner.kind is required")
	}
	if ownerName == "" {
		return fmt.Errorf("owner.name is required")
	}
	if errs := k8svalidation.IsDNS1123Label(ownerName); len(errs) > 0 {
		return fmt.Errorf("owner.name must be a DNS label: %s", strings.Join(errs, "; "))
	}
	switch ownerKind {
	case sapv1alpha1.KindApplication, sapv1alpha1.KindFunction:
	default:
		return fmt.Errorf("owner.kind must be Application or Function")
	}
	if strings.TrimSpace(req.OperationType) == "" {
		return fmt.Errorf("operationType is required")
	}
	if errs := k8svalidation.IsValidLabelValue(strings.TrimSpace(req.OperationType)); len(errs) > 0 {
		return fmt.Errorf("operationType must be a Kubernetes label value: %s", strings.Join(errs, "; "))
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return fmt.Errorf("idempotencyKey is required")
	}
	templateRef := defaultStr(strings.TrimSpace(req.WorkflowTemplateRef), sapv1alpha1.DefaultWorkflowTemplateRef)
	if templateRef != sapv1alpha1.DefaultWorkflowTemplateRef {
		return fmt.Errorf("workflowTemplateRef must be %s", sapv1alpha1.DefaultWorkflowTemplateRef)
	}
	if req.TimeoutSeconds < 0 {
		return fmt.Errorf("timeoutSeconds must be >= 0")
	}
	if req.RetryLimit < 0 {
		return fmt.Errorf("retryLimit must be >= 0")
	}
	for _, env := range req.Env {
		if strings.TrimSpace(env.Name) == "" {
			return fmt.Errorf("env.name is required")
		}
		if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil && strings.TrimSpace(env.ValueFrom.SecretKeyRef.Name) == "" {
			return fmt.Errorf("env.valueFrom.secretKeyRef.name is required")
		}
	}
	for _, s := range req.Secrets {
		if strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("secrets.name is required")
		}
	}
	for _, f := range req.ConfigFiles {
		if strings.TrimSpace(f.ConfigMap) == "" {
			return fmt.Errorf("configFiles.configMap is required")
		}
		if strings.TrimSpace(f.Key) == "" {
			return fmt.Errorf("configFiles.key is required")
		}
		if strings.TrimSpace(f.MountPath) == "" {
			return fmt.Errorf("configFiles.mountPath is required")
		}
	}
	return nil
}

func (a *API) validateOperationOwner(ctx context.Context, namespace, project string, owner dto.OperationOwnerDTO) error {
	ownerKind := strings.TrimSpace(owner.Kind)
	ownerName := strings.TrimSpace(owner.Name)
	switch ownerKind {
	case sapv1alpha1.KindApplication:
		var app sapv1alpha1.Application
		if err := a.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ownerName}, &app); err != nil {
			return fmt.Errorf("owner application %q not found: %w", ownerName, err)
		}
		if app.Labels["sap.io/project"] != "" && app.Labels["sap.io/project"] != project {
			return fmt.Errorf("owner application %q is not in project %q", ownerName, project)
		}
		if app.Spec.Project != "" && app.Spec.Project != project {
			return fmt.Errorf("owner application %q is not in project %q", ownerName, project)
		}
	case sapv1alpha1.KindFunction:
		var fn sapv1alpha1.Function
		if err := a.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ownerName}, &fn); err != nil {
			return fmt.Errorf("owner function %q not found: %w", ownerName, err)
		}
		if fn.Labels["sap.io/project"] != "" && fn.Labels["sap.io/project"] != project {
			return fmt.Errorf("owner function %q is not in project %q", ownerName, project)
		}
		if fn.Spec.Project != "" && fn.Spec.Project != project {
			return fmt.Errorf("owner function %q is not in project %q", ownerName, project)
		}
	default:
		return fmt.Errorf("owner.kind must be Application or Function")
	}
	return nil
}

func (a *API) findOperationByIdempotencyKey(ctx context.Context, namespace, project string, owner dto.OperationOwnerDTO, operationType, idempotencyKey string) (*sapv1alpha1.AsyncOperation, error) {
	var list sapv1alpha1.AsyncOperationList
	if err := a.Client.List(ctx, &list, client.InNamespace(namespace)); err != nil {
		return nil, err
	}
	matches := make([]sapv1alpha1.AsyncOperation, 0, 1)
	for i := range list.Items {
		if operationMatchesIdempotency(&list.Items[i], project, owner, operationType, idempotencyKey) {
			matches = append(matches, list.Items[i])
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].CreationTimestamp.Before(&matches[j].CreationTimestamp)
	})
	return &matches[0], nil
}

func operationMatchesIdempotency(op *sapv1alpha1.AsyncOperation, project string, owner dto.OperationOwnerDTO, operationType, idempotencyKey string) bool {
	return strings.TrimSpace(op.Spec.Project) == strings.TrimSpace(project) &&
		strings.TrimSpace(op.Spec.Owner.Kind) == strings.TrimSpace(owner.Kind) &&
		strings.TrimSpace(op.Spec.Owner.Name) == strings.TrimSpace(owner.Name) &&
		strings.TrimSpace(op.Spec.OperationType) == strings.TrimSpace(operationType) &&
		strings.TrimSpace(op.Spec.IdempotencyKey) == strings.TrimSpace(idempotencyKey)
}

func (a *API) writeIdempotentOperationResponse(w http.ResponseWriter, project string, op *sapv1alpha1.AsyncOperation) {
	phase := operationPhase(op)
	if operationPhaseBlocksReuse(phase) {
		response.Error(
			w,
			http.StatusConflict,
			"OPERATION_ALREADY_FAILED",
			fmt.Sprintf("operation %q already exists with phase %s; retry is not implemented yet", op.Name, phase),
		)
		return
	}
	response.JSON(w, http.StatusOK, a.enrichOperationDTO(context.Background(), project, op))
}

func operationPhase(op *sapv1alpha1.AsyncOperation) string {
	if op == nil {
		return sapv1alpha1.AsyncOperationPhasePending
	}
	return defaultStr(strings.TrimSpace(op.Status.Phase), sapv1alpha1.AsyncOperationPhasePending)
}

func operationPhaseBlocksReuse(phase string) bool {
	switch phase {
	case sapv1alpha1.AsyncOperationPhaseFailed,
		sapv1alpha1.AsyncOperationPhaseError,
		sapv1alpha1.AsyncOperationPhaseTimeout,
		sapv1alpha1.AsyncOperationPhaseCanceled:
		return true
	default:
		return false
	}
}

func operationConfigFilesFromDTO(in []dto.OperationConfigFileDTO) []sapv1alpha1.AsyncOperationConfigFile {
	if len(in) == 0 {
		return nil
	}
	out := make([]sapv1alpha1.AsyncOperationConfigFile, 0, len(in))
	for _, f := range in {
		out = append(out, sapv1alpha1.AsyncOperationConfigFile{
			ConfigMap: strings.TrimSpace(f.ConfigMap),
			Key:       strings.TrimSpace(f.Key),
			MountPath: strings.TrimSpace(f.MountPath),
		})
	}
	return out
}

func resourceRequirementsFromDTO(in *dto.ResourceRequirementsDTO) *sapv1alpha1.ResourceRequirements {
	if in == nil {
		return nil
	}
	return &sapv1alpha1.ResourceRequirements{
		CPU:    strings.TrimSpace(in.CPU),
		Memory: strings.TrimSpace(in.Memory),
	}
}

func operationIdempotencyHash(project string, owner dto.OperationOwnerDTO, operationType, idempotencyKey string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(project) + "\x00" +
		strings.TrimSpace(owner.Kind) + "\x00" +
		strings.TrimSpace(owner.Name) + "\x00" +
		strings.TrimSpace(operationType) + "\x00" +
		strings.TrimSpace(idempotencyKey)))
	return hex.EncodeToString(sum[:])[:16]
}

func operationResourceName(ownerName, operationType, idempotencyKey string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(ownerName) + "\x00" + strings.TrimSpace(operationType) + "\x00" + strings.TrimSpace(idempotencyKey)))
	suffix := hex.EncodeToString(sum[:])[:10]
	base := sanitizeDNSPart(strings.TrimSpace(ownerName) + "-" + strings.TrimSpace(operationType))
	if base == "" {
		base = "operation"
	}
	if len(base) > 52 {
		base = strings.TrimRight(base[:52], "-")
	}
	return fmt.Sprintf("%s-%s", base, suffix)
}

func sanitizeDNSPart(in string) string {
	in = strings.ToLower(in)
	var b strings.Builder
	lastDash := false
	for _, r := range in {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
