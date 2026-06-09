package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=sapproj

// Project is a tenant boundary.
type Project struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProjectSpec   `json:"spec,omitempty"`
	Status ProjectStatus `json:"status,omitempty"`
}

type ProjectSpec struct {
	DisplayName string        `json:"displayName"`
	Domain      string        `json:"domain,omitempty"`
	Quota       *ProjectQuota `json:"quota,omitempty"`
	Build       *ProjectBuild `json:"build,omitempty"`
}

type ProjectQuota struct {
	CPU             string `json:"cpu,omitempty"`
	Memory          string `json:"memory,omitempty"`
	MaxApplications int    `json:"maxApplications,omitempty"`
	MaxFunctions    int    `json:"maxFunctions,omitempty"`
	MaxSchedules    int    `json:"maxSchedules,omitempty"`
}

type ProjectBuild struct {
	Args map[string]string `json:"args,omitempty"`
}

type ProjectStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Namespace  string             `json:"namespace,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type ProjectList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Project `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sapapp

// Application is an HTTP serverless application.
type Application struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ApplicationSpec   `json:"spec,omitempty"`
	Status ApplicationStatus `json:"status,omitempty"`
}

type ApplicationSpec struct {
	Project       string                `json:"project"`
	Runtime       string                `json:"runtime"`
	Source        ApplicationSource     `json:"source"`
	Image         string                `json:"image,omitempty"`
	Port          int32                 `json:"port,omitempty"`
	Route         *ApplicationRoute     `json:"route,omitempty"`
	Scaling       *ApplicationScaling   `json:"scaling,omitempty"`
	Traffic       []TrafficTarget       `json:"traffic,omitempty"`
	Resources     *ResourceRequirements `json:"resources,omitempty"`
	HealthChecks  *HealthChecks         `json:"healthChecks,omitempty"`
	Env           []EnvVar              `json:"env,omitempty"`
	Secrets       []SecretRef           `json:"secrets,omitempty"`
	Observability *ObservabilitySpec    `json:"observability,omitempty"`
}

type ApplicationSource struct {
	GitURL     string `json:"gitUrl"`
	Branch     string `json:"branch,omitempty"`
	SubPath    string `json:"subPath,omitempty"`
	Dockerfile string `json:"dockerfile,omitempty"`
}

type ApplicationRoute struct {
	Hosts []string `json:"hosts,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

type ApplicationScaling struct {
	MinScale               int32  `json:"minScale,omitempty"`
	MaxScale               int32  `json:"maxScale,omitempty"`
	TargetConcurrency      int64  `json:"targetConcurrency,omitempty"`
	ScaleToZeroGracePeriod string `json:"scaleToZeroGracePeriod,omitempty"`
}

type TrafficTarget struct {
	RevisionName   string `json:"revisionName,omitempty"`
	Percent        int32  `json:"percent"`
	LatestRevision bool   `json:"latestRevision,omitempty"`
}

type ResourceRequirements struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
}

type HealthChecks struct {
	Readiness *ProbeSpec `json:"readiness,omitempty"`
	Liveness  *ProbeSpec `json:"liveness,omitempty"`
}

type ProbeSpec struct {
	Type                string `json:"type,omitempty"`
	Path                string `json:"path,omitempty"`
	Port                int32  `json:"port,omitempty"`
	InitialDelaySeconds int32  `json:"initialDelaySeconds,omitempty"`
	PeriodSeconds       int32  `json:"periodSeconds,omitempty"`
	TimeoutSeconds      int32  `json:"timeoutSeconds,omitempty"`
	FailureThreshold    int32  `json:"failureThreshold,omitempty"`
}

type EnvVar struct {
	Name      string        `json:"name"`
	Value     string        `json:"value,omitempty"`
	ValueFrom *EnvVarSource `json:"valueFrom,omitempty"`
}

type EnvVarSource struct {
	SecretKeyRef *SecretKeySelector `json:"secretKeyRef,omitempty"`
}

type SecretKeySelector struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"`
}

type SecretRef struct {
	Name string `json:"name"`
}

type ObservabilitySpec struct {
	TraceSampleRate float64 `json:"traceSampleRate,omitempty"`
}

type ApplicationStatus struct {
	Phase      string             `json:"phase,omitempty"`
	URL        string             `json:"url,omitempty"`
	Image      string             `json:"image,omitempty"`
	Build      string             `json:"build,omitempty"`
	Ready      bool               `json:"ready,omitempty"`
	Synced     bool               `json:"synced,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type ApplicationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Application `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sapfn

// Function is a source-first function computing workload.
type Function struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   FunctionSpec   `json:"spec,omitempty"`
	Status FunctionStatus `json:"status,omitempty"`
}

const (
	FunctionLanguagePython = "python"
	FunctionLanguageGolang = "golang"
	FunctionLanguageRust   = "rust"

	FunctionRuntimeHTTP   = "http"
	FunctionRuntimeWorker = "worker"

	FunctionPhaseDraft     = "Draft"
	FunctionPhaseBuilding  = "Building"
	FunctionPhaseDeploying = "Deploying"
	FunctionPhaseActive    = "Active"
	FunctionPhaseFailed    = "Failed"
)

type FunctionSpec struct {
	Project      string                `json:"project"`
	Language     string                `json:"language"`
	Runtime      string                `json:"runtime"`
	Source       FunctionSource        `json:"source"`
	Entrypoint   string                `json:"entrypoint,omitempty"`
	Build        *FunctionBuildSpec    `json:"build,omitempty"`
	Route        *ApplicationRoute     `json:"route,omitempty"`
	Resources    *ResourceRequirements `json:"resources,omitempty"`
	Env          []EnvVar              `json:"env,omitempty"`
	Secrets      []SecretRef           `json:"secrets,omitempty"`
	ScheduleRefs []string              `json:"scheduleRefs,omitempty"`
}

type FunctionSource struct {
	Mode    string `json:"mode,omitempty"`
	RepoURL string `json:"repoURL,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Path    string `json:"path,omitempty"`
}

type FunctionBuildSpec struct {
	Strategy string `json:"strategy,omitempty"`
}

type FunctionStatus struct {
	Phase       string             `json:"phase,omitempty"`
	Image       string             `json:"image,omitempty"`
	URL         string             `json:"url,omitempty"`
	LatestBuild string             `json:"latestBuild,omitempty"`
	CommitSHA   string             `json:"commitSHA,omitempty"`
	Conditions  []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type FunctionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Function `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sapsch

// Schedule is a cron job or a finite batch trigger.
type Schedule struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ScheduleSpec   `json:"spec,omitempty"`
	Status ScheduleStatus `json:"status,omitempty"`
}

const (
	ScheduleTriggerCron  = "Cron"
	ScheduleTriggerOnce  = "Once"
	ScheduleTriggerTimes = "Times"
)

type ScheduleSpec struct {
	TriggerType    string           `json:"triggerType,omitempty"`
	Cron           string           `json:"cron,omitempty"`
	RunAt          *metav1.Time     `json:"runAt,omitempty"`
	RunTimes       []metav1.Time    `json:"runTimes,omitempty"`
	Timezone       string           `json:"timezone,omitempty"`
	ApplicationRef string           `json:"applicationRef,omitempty"`
	FunctionRef    string           `json:"functionRef,omitempty"`
	Template       *JobPodTemplate  `json:"template,omitempty"`
	JobTemplate    *ScheduleJobSpec `json:"jobTemplate,omitempty"`
}

type JobPodTemplate struct {
	Image   string      `json:"image,omitempty"`
	Command []string    `json:"command,omitempty"`
	Args    []string    `json:"args,omitempty"`
	Env     []EnvVar    `json:"env,omitempty"`
	Secrets []SecretRef `json:"secrets,omitempty"`
}

type ScheduleJobSpec struct {
	TimeoutSeconds int32                 `json:"timeoutSeconds,omitempty"`
	Parallelism    int32                 `json:"parallelism,omitempty"`
	BackoffLimit   int32                 `json:"backoffLimit,omitempty"`
	Resources      *ResourceRequirements `json:"resources,omitempty"`
}

type ScheduleStatus struct {
	LastScheduleTime string             `json:"lastScheduleTime,omitempty"`
	LastRunStatus    string             `json:"lastRunStatus,omitempty"`
	LastRunMessage   string             `json:"lastRunMessage,omitempty"`
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type ScheduleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Schedule `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sapop

// AsyncOperation is a request-triggered asynchronous execution.
type AsyncOperation struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AsyncOperationSpec   `json:"spec,omitempty"`
	Status AsyncOperationStatus `json:"status,omitempty"`
}

const (
	AsyncOperationPhasePending   = "Pending"
	AsyncOperationPhaseSubmitted = "Submitted"
	AsyncOperationPhaseRunning   = "Running"
	AsyncOperationPhaseSucceeded = "Succeeded"
	AsyncOperationPhaseFailed    = "Failed"
	AsyncOperationPhaseError     = "Error"
	AsyncOperationPhaseTimeout   = "Timeout"
	AsyncOperationPhaseCanceled  = "Canceled"

	DefaultWorkflowTemplateRef       = "sap-single-container-v1"
	DefaultOperationTimeoutSeconds   = int32(7200)
	DefaultOperationRetryLimit       = int32(0)
	DefaultOperationSuccessRetention = int32(7)
	DefaultOperationFailureRetention = int32(14)
)

type AsyncOperationSpec struct {
	Project             string                     `json:"project"`
	Owner               AsyncOperationOwner        `json:"owner"`
	OperationType       string                     `json:"operationType"`
	IdempotencyKey      string                     `json:"idempotencyKey"`
	WorkflowTemplateRef string                     `json:"workflowTemplateRef,omitempty"`
	Image               string                     `json:"image"`
	Command             []string                   `json:"command,omitempty"`
	Args                []string                   `json:"args,omitempty"`
	Env                 []EnvVar                   `json:"env,omitempty"`
	Secrets             []SecretRef                `json:"secrets,omitempty"`
	ConfigFiles         []AsyncOperationConfigFile `json:"configFiles,omitempty"`
	Resources           *ResourceRequirements      `json:"resources,omitempty"`
	TimeoutSeconds      int32                      `json:"timeoutSeconds,omitempty"`
	RetryLimit          int32                      `json:"retryLimit,omitempty"`
}

type AsyncOperationOwner struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type AsyncOperationConfigFile struct {
	ConfigMap string `json:"configMap"`
	Key       string `json:"key"`
	MountPath string `json:"mountPath"`
}

type AsyncOperationStatus struct {
	Phase          string             `json:"phase,omitempty"`
	WorkflowName   string             `json:"workflowName,omitempty"`
	BusinessStatus string             `json:"businessStatus,omitempty"`
	Message        string             `json:"message,omitempty"`
	StartedAt      *metav1.Time       `json:"startedAt,omitempty"`
	FinishedAt     *metav1.Time       `json:"finishedAt,omitempty"`
	Conditions     []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type AsyncOperationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AsyncOperation `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sapbuild

// Build is one Tekton build run.
type Build struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BuildSpec   `json:"spec,omitempty"`
	Status BuildStatus `json:"status,omitempty"`
}

type BuildSpec struct {
	Application string `json:"application"`
	GitRevision string `json:"gitRevision,omitempty"`
	PipelineRef string `json:"pipelineRef,omitempty"`
}

type BuildStatus struct {
	Phase       string             `json:"phase,omitempty"`
	PipelineRun string             `json:"pipelineRun,omitempty"`
	Image       string             `json:"image,omitempty"`
	Message     string             `json:"message,omitempty"`
	StartedAt   *metav1.Time       `json:"startedAt,omitempty"`
	FinishedAt  *metav1.Time       `json:"finishedAt,omitempty"`
	Conditions  []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type BuildList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Build `json:"items"`
}
