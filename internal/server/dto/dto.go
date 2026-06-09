package dto

// ProjectResponse is the API view of a Project.
type ProjectResponse struct {
	Name        string           `json:"name"`
	DisplayName string           `json:"displayName,omitempty"`
	Domain      string           `json:"domain,omitempty"`
	Phase       string           `json:"phase,omitempty"`
	Namespace   string           `json:"namespace,omitempty"`
	Build       *ProjectBuildDTO `json:"build,omitempty"`
	Counts      ProjectCountsDTO `json:"counts"`
	CanDelete   bool             `json:"canDelete"`
}

type ProjectCountsDTO struct {
	Applications int `json:"applications"`
	Functions    int `json:"functions"`
	Schedules    int `json:"schedules"`
	Builds       int `json:"builds"`
}

// CreateProjectRequest creates a Project.
type CreateProjectRequest struct {
	Name        string           `json:"name"`
	DisplayName string           `json:"displayName"`
	Domain      string           `json:"domain,omitempty"`
	Quota       *ProjectQuotaDTO `json:"quota,omitempty"`
	Build       *ProjectBuildDTO `json:"build,omitempty"`
}

type ProjectQuotaDTO struct {
	CPU             string `json:"cpu,omitempty"`
	Memory          string `json:"memory,omitempty"`
	MaxApplications int    `json:"maxApplications,omitempty"`
}

type ProjectBuildDTO struct {
	Args map[string]string `json:"args,omitempty"`
}

// PatchProjectRequest updates mutable project-level settings.
type PatchProjectRequest struct {
	DisplayName *string          `json:"displayName,omitempty"`
	Domain      *string          `json:"domain,omitempty"`
	Quota       *ProjectQuotaDTO `json:"quota,omitempty"`
	Build       *ProjectBuildDTO `json:"build,omitempty"`
}

// ApplicationResponse is the API view of an Application.
type ApplicationResponse struct {
	Name         string                   `json:"name"`
	Project      string                   `json:"project"`
	Runtime      string                   `json:"runtime"`
	Phase        string                   `json:"phase,omitempty"`
	URL          string                   `json:"url,omitempty"`
	Image        string                   `json:"image,omitempty"`
	Build        string                   `json:"build,omitempty"`
	Ready        bool                     `json:"ready"`
	Synced       bool                     `json:"synced"`
	Source       *SourceDTO               `json:"source,omitempty"`
	Port         int32                    `json:"port,omitempty"`
	Scaling      *ScalingDTO              `json:"scaling,omitempty"`
	Resources    *ResourceRequirementsDTO `json:"resources,omitempty"`
	HealthChecks *HealthChecksDTO         `json:"healthChecks,omitempty"`
	Route        *RouteDTO                `json:"route,omitempty"`
}

// ApplicationConfigFile is one application-level file mounted into the runtime container.
type ApplicationConfigFile struct {
	MountPath string `json:"mountPath"`
	Key       string `json:"key,omitempty"`
	Size      int    `json:"size"`
	Content   string `json:"content,omitempty"`
}

type ApplicationConfigFilesResponse struct {
	ConfigMap string                  `json:"configMap"`
	Files     []ApplicationConfigFile `json:"files"`
}

type SaveApplicationConfigFileRequest struct {
	MountPath string `json:"mountPath"`
	Content   string `json:"content"`
}

type SourceDTO struct {
	GitURL     string `json:"gitUrl"`
	Branch     string `json:"branch,omitempty"`
	SubPath    string `json:"subPath,omitempty"`
	Dockerfile string `json:"dockerfile,omitempty"`
}

type ScalingDTO struct {
	MinScale          int32 `json:"minScale,omitempty"`
	MaxScale          int32 `json:"maxScale,omitempty"`
	TargetConcurrency int64 `json:"targetConcurrency,omitempty"`
}

type RouteDTO struct {
	Hosts []string `json:"hosts,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

type HealthChecksDTO struct {
	Readiness *ProbeDTO `json:"readiness,omitempty"`
	Liveness  *ProbeDTO `json:"liveness,omitempty"`
}

type ProbeDTO struct {
	Type                string `json:"type,omitempty"`
	Path                string `json:"path,omitempty"`
	Port                int32  `json:"port,omitempty"`
	InitialDelaySeconds int32  `json:"initialDelaySeconds,omitempty"`
	PeriodSeconds       int32  `json:"periodSeconds,omitempty"`
	TimeoutSeconds      int32  `json:"timeoutSeconds,omitempty"`
	FailureThreshold    int32  `json:"failureThreshold,omitempty"`
}

// CreateApplicationRequest creates an Application.
type CreateApplicationRequest struct {
	Name         string                   `json:"name"`
	Source       SourceDTO                `json:"source"`
	Port         int32                    `json:"port,omitempty"`
	Route        *RouteDTO                `json:"route,omitempty"`
	Scaling      *ScalingDTO              `json:"scaling,omitempty"`
	Resources    *ResourceRequirementsDTO `json:"resources,omitempty"`
	HealthChecks *HealthChecksDTO         `json:"healthChecks,omitempty"`
}

// PatchApplicationRequest updates an Application.
type PatchApplicationRequest struct {
	Source       *SourceDTO               `json:"source,omitempty"`
	Port         *int32                   `json:"port,omitempty"`
	Route        *RouteDTO                `json:"route,omitempty"`
	Scaling      *ScalingDTO              `json:"scaling,omitempty"`
	Resources    *ResourceRequirementsDTO `json:"resources,omitempty"`
	HealthChecks *HealthChecksDTO         `json:"healthChecks,omitempty"`
}

// DeleteApplicationCleanupOptions selects resources to remove with the application.
type DeleteApplicationCleanupOptions struct {
	Application bool `json:"application"`
	DeployGit   bool `json:"deployGit"`
	Tekton      bool `json:"tekton"`
	ArgoCD      bool `json:"argocd"`
	Runtime     bool `json:"runtime"`
	GitLab      bool `json:"gitlab"`
	Harbor      bool `json:"harbor"`
}

// DeleteApplicationRequest is the body for DELETE application with cleanup.
type DeleteApplicationRequest struct {
	Cleanup DeleteApplicationCleanupOptions `json:"cleanup"`
}

// DeleteApplicationResult reports one cleanup step.
type DeleteApplicationResult struct {
	Item    string `json:"item"`
	Deleted bool   `json:"deleted,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// DeleteApplicationResponse summarizes cleanup.
type DeleteApplicationResponse struct {
	Results []DeleteApplicationResult `json:"results"`
}

// DeleteFunctionCleanupOptions selects resources to remove with the function.
type DeleteFunctionCleanupOptions struct {
	Function    bool `json:"function"`
	Application bool `json:"application"`
	Workspace   bool `json:"workspace"`
	Schedules   bool `json:"schedules"`
	DeployGit   bool `json:"deployGit"`
	Tekton      bool `json:"tekton"`
	ArgoCD      bool `json:"argocd"`
	Runtime     bool `json:"runtime"`
	GitLab      bool `json:"gitlab"`
	Harbor      bool `json:"harbor"`
}

// DeleteFunctionRequest is the body for DELETE function with cleanup.
type DeleteFunctionRequest struct {
	Cleanup DeleteFunctionCleanupOptions `json:"cleanup"`
}

// DeleteFunctionResult reports one cleanup step.
type DeleteFunctionResult = DeleteApplicationResult

// DeleteFunctionResponse summarizes function cleanup.
type DeleteFunctionResponse struct {
	Results []DeleteFunctionResult `json:"results"`
}

// FunctionResponse is the API view of a Function.
type FunctionResponse struct {
	Name         string            `json:"name"`
	Project      string            `json:"project"`
	Language     string            `json:"language"`
	Runtime      string            `json:"runtime"`
	Phase        string            `json:"phase,omitempty"`
	Image        string            `json:"image,omitempty"`
	URL          string            `json:"url,omitempty"`
	LatestBuild  string            `json:"latestBuild,omitempty"`
	CommitSHA    string            `json:"commitSHA,omitempty"`
	Source       FunctionSourceDTO `json:"source"`
	Entrypoint   string            `json:"entrypoint,omitempty"`
	Build        *FunctionBuildDTO `json:"build,omitempty"`
	Route        *RouteDTO         `json:"route,omitempty"`
	ScheduleRefs []string          `json:"scheduleRefs,omitempty"`
}

type FunctionSourceDTO struct {
	Mode    string `json:"mode,omitempty"`
	RepoURL string `json:"repoURL,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Path    string `json:"path,omitempty"`
}

type FunctionBuildDTO struct {
	Strategy   string `json:"strategy,omitempty"`
	Dockerfile string `json:"dockerfile,omitempty"`
}

// CreateFunctionDraftRequest creates a draft Function.
type CreateFunctionDraftRequest struct {
	Name        string            `json:"name"`
	Language    string            `json:"language"`
	Runtime     string            `json:"runtime"`
	Description string            `json:"description,omitempty"`
	Entrypoint  string            `json:"entrypoint,omitempty"`
	Source      FunctionSourceDTO `json:"source,omitempty"`
	Build       *FunctionBuildDTO `json:"build,omitempty"`
	Route       *RouteDTO         `json:"route,omitempty"`
}

// GenerateFunctionRequest renders a function template into the draft workspace.
type GenerateFunctionRequest struct {
	Language    string `json:"language,omitempty"`
	Runtime     string `json:"runtime,omitempty"`
	Description string `json:"description,omitempty"`
	Template    string `json:"template,omitempty"`
	Overwrite   bool   `json:"overwrite,omitempty"`
}

// GenerateFunctionResponse is returned after deterministic template generation.
type GenerateFunctionResponse struct {
	Name        string                       `json:"name"`
	Project     string                       `json:"project"`
	Language    string                       `json:"language"`
	Runtime     string                       `json:"runtime"`
	Description string                       `json:"description,omitempty"`
	Entrypoint  string                       `json:"entrypoint"`
	Build       FunctionBuildDTO             `json:"build"`
	Workspace   FunctionWorkspaceDTO         `json:"workspace"`
	Files       []GeneratedFunctionFileDTO   `json:"files"`
	Validation  []FunctionValidationErrorDTO `json:"validation,omitempty"`
}

type FunctionWorkspaceDTO struct {
	ConfigMap string `json:"configMap"`
}

// StartFunctionWorkspaceRequest starts or returns a Web VSCode workspace.
type StartFunctionWorkspaceRequest struct {
	Image string `json:"image,omitempty"`
}

// StartFunctionWorkspaceResponse describes the workspace access endpoint.
type StartFunctionWorkspaceResponse struct {
	Function   string `json:"function"`
	Project    string `json:"project"`
	Deployment string `json:"deployment"`
	Service    string `json:"service"`
	ConfigMap  string `json:"configMap"`
	EditorURL  string `json:"editorUrl"`
	Status     string `json:"status"`
}

// SyncFunctionWorkspaceRequest refreshes a workspace snapshot from Git.
type SyncFunctionWorkspaceRequest struct {
	Branch string `json:"branch,omitempty"`
}

type SyncFunctionWorkspaceResponse struct {
	Function    string `json:"function"`
	Project     string `json:"project"`
	ConfigMap   string `json:"configMap"`
	Branch      string `json:"branch"`
	CommitSHA   string `json:"commitSHA,omitempty"`
	SnapshotSHA string `json:"snapshotSHA"`
	Files       int    `json:"files"`
	Restarted   bool   `json:"restarted"`
}

// SaveFunctionWorkspaceRequest persists current workspace contents.
type SaveFunctionWorkspaceRequest struct {
	Message string `json:"message,omitempty"`
	Branch  string `json:"branch,omitempty"`
}

// SaveFunctionWorkspaceResponse reports the saved snapshot and optional Git commit.
type SaveFunctionWorkspaceResponse struct {
	Function    string                     `json:"function"`
	Project     string                     `json:"project"`
	ConfigMap   string                     `json:"configMap"`
	SnapshotSHA string                     `json:"snapshotSHA"`
	CommitSHA   string                     `json:"commitSHA,omitempty"`
	GitURL      string                     `json:"gitUrl,omitempty"`
	GitSaved    bool                       `json:"gitSaved"`
	Warning     string                     `json:"warning,omitempty"`
	Files       []GeneratedFunctionFileDTO `json:"files"`
}

// PublishFunctionRequest saves source and publishes an HTTP function.
type PublishFunctionRequest struct {
	Message       string      `json:"message,omitempty"`
	Runtime       string      `json:"runtime,omitempty"`
	BuildStrategy string      `json:"buildStrategy,omitempty"`
	Branch        string      `json:"branch,omitempty"`
	Port          int32       `json:"port,omitempty"`
	Route         *RouteDTO   `json:"route,omitempty"`
	Scaling       *ScalingDTO `json:"scaling,omitempty"`
	Env           []EnvVarDTO `json:"env,omitempty"`
}

// PublishFunctionResponse reports the Function publishing handoff.
type PublishFunctionResponse struct {
	Function    string               `json:"function"`
	Project     string               `json:"project"`
	Application *ApplicationResponse `json:"application,omitempty"`
	Build       BuildResponse        `json:"build"`
	SnapshotSHA string               `json:"snapshotSHA"`
	CommitSHA   string               `json:"commitSHA"`
	GitURL      string               `json:"gitUrl"`
	URL         string               `json:"url,omitempty"`
	Warning     string               `json:"warning,omitempty"`
}

type TriggerFunctionBuildRequest struct {
	GitRevision string `json:"gitRevision,omitempty"`
}

type GitLabWebhookResponse struct {
	Project string          `json:"project,omitempty"`
	Branch  string          `json:"branch,omitempty"`
	Commit  string          `json:"commit,omitempty"`
	Builds  []BuildResponse `json:"builds"`
	Skipped string          `json:"skipped,omitempty"`
}

type CreateFunctionScheduleRequest struct {
	Name        string          `json:"name"`
	TriggerType string          `json:"triggerType,omitempty"`
	Cron        string          `json:"cron,omitempty"`
	RunAt       string          `json:"runAt,omitempty"`
	RunTimes    []string        `json:"runTimes,omitempty"`
	Timezone    string          `json:"timezone,omitempty"`
	Template    *JobTemplateDTO `json:"template,omitempty"`
	JobTemplate *ScheduleJobDTO `json:"jobTemplate,omitempty"`
}

type GeneratedFunctionFileDTO struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type FunctionValidationErrorDTO struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

type EnvVarDTO struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

// BuildResponse is the API view of a Build.
type BuildResponse struct {
	Name        string `json:"name"`
	Application string `json:"application"`
	Phase       string `json:"phase,omitempty"`
	Image       string `json:"image,omitempty"`
	GitRevision string `json:"gitRevision,omitempty"`
	PipelineRun string `json:"pipelineRun,omitempty"`
	Message     string `json:"message,omitempty"`
}

// CreateBuildRequest triggers a build.
type CreateBuildRequest struct {
	GitRevision string `json:"gitRevision,omitempty"`
}

// ScheduleResponse is the API view of a Schedule.
type ScheduleResponse struct {
	Name             string          `json:"name"`
	Project          string          `json:"project"`
	TriggerType      string          `json:"triggerType,omitempty"`
	Cron             string          `json:"cron,omitempty"`
	RunAt            string          `json:"runAt,omitempty"`
	RunTimes         []string        `json:"runTimes,omitempty"`
	Timezone         string          `json:"timezone,omitempty"`
	ApplicationRef   string          `json:"applicationRef,omitempty"`
	FunctionRef      string          `json:"functionRef,omitempty"`
	Template         *JobTemplateDTO `json:"template,omitempty"`
	JobTemplate      *ScheduleJobDTO `json:"jobTemplate,omitempty"`
	LastScheduleTime string          `json:"lastScheduleTime,omitempty"`
	LastRunStatus    string          `json:"lastRunStatus,omitempty"`
	LastRunMessage   string          `json:"lastRunMessage,omitempty"`
}

type JobTemplateDTO struct {
	Image   string      `json:"image,omitempty"`
	Command []string    `json:"command,omitempty"`
	Args    []string    `json:"args,omitempty"`
	Env     []EnvDTO    `json:"env,omitempty"`
	Secrets []SecretDTO `json:"secrets,omitempty"`
}

type EnvDTO struct {
	Name      string           `json:"name"`
	Value     string           `json:"value,omitempty"`
	ValueFrom *EnvVarSourceDTO `json:"valueFrom,omitempty"`
}

type EnvVarSourceDTO struct {
	SecretKeyRef *SecretKeySelectorDTO `json:"secretKeyRef,omitempty"`
}

type SecretKeySelectorDTO struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"`
}

type SecretDTO struct {
	Name string `json:"name"`
}

type ScheduleJobDTO struct {
	TimeoutSeconds int32                    `json:"timeoutSeconds,omitempty"`
	Parallelism    int32                    `json:"parallelism,omitempty"`
	BackoffLimit   int32                    `json:"backoffLimit,omitempty"`
	Resources      *ResourceRequirementsDTO `json:"resources,omitempty"`
}

type ResourceRequirementsDTO struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
}

// OperationBusinessDTO is live task status aggregated from a business application.
type OperationBusinessDTO struct {
	TaskType           string  `json:"taskType,omitempty"`
	TaskID             string  `json:"taskId,omitempty"`
	Status             string  `json:"status,omitempty"`
	ProcessedShards    int32   `json:"processedShards,omitempty"`
	TotalShards        int32   `json:"totalShards,omitempty"`
	ProgressPercentage float64 `json:"progressPercentage,omitempty"`
	BackupVersion      string  `json:"backupVersion,omitempty"`
	RestoreVersion     string  `json:"restoreVersion,omitempty"`
	ErrorMessage       string  `json:"errorMessage,omitempty"`
	SuspectedOrphan    bool    `json:"suspectedOrphan,omitempty"`
	OrphanReason       string  `json:"orphanReason,omitempty"`
	StatusMismatch     bool    `json:"statusMismatch,omitempty"`
	FetchError         string  `json:"fetchError,omitempty"`
	UpdatedAt          string  `json:"updatedAt,omitempty"`
}

// OperationResponse is the API view of an AsyncOperation.
type OperationResponse struct {
	Name                string                   `json:"name"`
	Project             string                   `json:"project"`
	Owner               OperationOwnerDTO        `json:"owner"`
	OperationType       string                   `json:"operationType"`
	IdempotencyKey      string                   `json:"idempotencyKey"`
	WorkflowTemplateRef string                   `json:"workflowTemplateRef,omitempty"`
	Image               string                   `json:"image"`
	Command             []string                 `json:"command,omitempty"`
	Args                []string                 `json:"args,omitempty"`
	Env                 []EnvDTO                 `json:"env,omitempty"`
	Secrets             []SecretDTO              `json:"secrets,omitempty"`
	ConfigFiles         []OperationConfigFileDTO `json:"configFiles,omitempty"`
	Resources           *ResourceRequirementsDTO `json:"resources,omitempty"`
	TimeoutSeconds      int32                    `json:"timeoutSeconds,omitempty"`
	RetryLimit          int32                    `json:"retryLimit,omitempty"`
	Phase               string                   `json:"phase,omitempty"`
	WorkflowName        string                   `json:"workflowName,omitempty"`
	BusinessStatus      string                   `json:"businessStatus,omitempty"`
	Business            *OperationBusinessDTO    `json:"business,omitempty"`
	Message             string                   `json:"message,omitempty"`
	StartedAt           string                   `json:"startedAt,omitempty"`
	FinishedAt          string                   `json:"finishedAt,omitempty"`
}

type OperationOwnerDTO struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type OperationConfigFileDTO struct {
	ConfigMap string `json:"configMap"`
	Key       string `json:"key"`
	MountPath string `json:"mountPath"`
}

// CreateOperationRequest creates an AsyncOperation.
type CreateOperationRequest struct {
	Name                string                   `json:"name,omitempty"`
	Owner               OperationOwnerDTO        `json:"owner"`
	OperationType       string                   `json:"operationType"`
	IdempotencyKey      string                   `json:"idempotencyKey"`
	WorkflowTemplateRef string                   `json:"workflowTemplateRef,omitempty"`
	Image               string                   `json:"image"`
	Command             []string                 `json:"command,omitempty"`
	Args                []string                 `json:"args,omitempty"`
	Env                 []EnvDTO                 `json:"env,omitempty"`
	Secrets             []SecretDTO              `json:"secrets,omitempty"`
	ConfigFiles         []OperationConfigFileDTO `json:"configFiles,omitempty"`
	Resources           *ResourceRequirementsDTO `json:"resources,omitempty"`
	TimeoutSeconds      int32                    `json:"timeoutSeconds,omitempty"`
	RetryLimit          int32                    `json:"retryLimit,omitempty"`
}

// CreateScheduleRequest creates a Schedule.
type CreateScheduleRequest struct {
	Name           string          `json:"name"`
	TriggerType    string          `json:"triggerType,omitempty"`
	Cron           string          `json:"cron,omitempty"`
	RunAt          string          `json:"runAt,omitempty"`
	RunTimes       []string        `json:"runTimes,omitempty"`
	Timezone       string          `json:"timezone,omitempty"`
	ApplicationRef string          `json:"applicationRef,omitempty"`
	FunctionRef    string          `json:"functionRef,omitempty"`
	Template       *JobTemplateDTO `json:"template,omitempty"`
	JobTemplate    *ScheduleJobDTO `json:"jobTemplate,omitempty"`
}

// PatchScheduleRequest updates a Schedule.
type PatchScheduleRequest struct {
	TriggerType    *string         `json:"triggerType,omitempty"`
	Cron           *string         `json:"cron,omitempty"`
	RunAt          *string         `json:"runAt,omitempty"`
	RunTimes       []string        `json:"runTimes,omitempty"`
	Timezone       *string         `json:"timezone,omitempty"`
	ApplicationRef *string         `json:"applicationRef,omitempty"`
	FunctionRef    *string         `json:"functionRef,omitempty"`
	Template       *JobTemplateDTO `json:"template,omitempty"`
	JobTemplate    *ScheduleJobDTO `json:"jobTemplate,omitempty"`
}

// TriggerScheduleResponse reports an ad-hoc schedule debug run.
type TriggerScheduleResponse struct {
	Project  string `json:"project"`
	Schedule string `json:"schedule"`
	Job      string `json:"job"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
	Started  string `json:"started,omitempty"`
}

// LogsLinkResponse is returned by GET .../logs/link.
type LogsLinkResponse struct {
	Project         string `json:"project"`
	Application     string `json:"application,omitempty"`
	Function        string `json:"function,omitempty"`
	Schedule        string `json:"schedule,omitempty"`
	Operation       string `json:"operation,omitempty"`
	Build           string `json:"build,omitempty"`
	Namespace       string `json:"namespace"`
	LogQL           string `json:"logql"`
	GrafanaURL      string `json:"grafanaUrl"`
	TektonURL       string `json:"tektonUrl,omitempty"`
	PipelineRun     string `json:"pipelineRun,omitempty"`
	WorkflowName    string `json:"workflowName,omitempty"`
	ArgoWorkflowURL string `json:"argoWorkflowUrl,omitempty"`
}

// LogLine is one log entry.
type LogLine struct {
	Timestamp string `json:"timestamp"`
	Line      string `json:"line"`
}

// GitGroupResponse is a GitLab group (namespace).
type GitGroupResponse struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	FullPath string `json:"fullPath"`
}

// GitProjectResponse is a GitLab project (repo).
type GitProjectResponse struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	PathWithNS    string `json:"pathWithNamespace,omitempty"`
	HTTPURLToRepo string `json:"httpUrlToRepo,omitempty"`
	WebURL        string `json:"webUrl,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	EmptyRepo     bool   `json:"emptyRepo"`
}

// SourceStatusResponse is pre-deploy Git source readiness.
type SourceStatusResponse struct {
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

// LogsResponse is returned by GET .../logs.
type LogsResponse struct {
	Project         string    `json:"project"`
	Application     string    `json:"application,omitempty"`
	Function        string    `json:"function,omitempty"`
	Schedule        string    `json:"schedule,omitempty"`
	Operation       string    `json:"operation,omitempty"`
	Build           string    `json:"build,omitempty"`
	PipelineRun     string    `json:"pipelineRun,omitempty"`
	WorkflowName    string    `json:"workflowName,omitempty"`
	ArgoWorkflowURL string    `json:"argoWorkflowUrl,omitempty"`
	LogQL           string    `json:"logql"`
	GrafanaURL      string    `json:"grafanaUrl"`
	Lines           []LogLine `json:"lines"`
}
