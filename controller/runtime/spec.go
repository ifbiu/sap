// Package runtime defines the internal RuntimeSpec contract and renderers.
package runtime

// RuntimeType identifies the target renderer.
type RuntimeType string

const (
	RuntimeHTTP  RuntimeType = "http"
	RuntimeCron  RuntimeType = "cron"
	RuntimeAsync RuntimeType = "async" // Phase 3

	DefaultWorkflowServiceAccountName = "sap-workflow-worker"
)

// RuntimeSpec is the unified input for all Renderers.
type RuntimeSpec struct {
	Name      string
	Namespace string
	Project   string
	Runtime   RuntimeType

	Image   string
	Command []string
	Args    []string
	Env     []EnvVar
	Secrets []SecretRef
	Configs []ConfigFileMount

	Resources ResourceRequirements
	Health    HealthChecks
	Scaling   ScalingSpec
	Network   NetworkSpec
	Traffic   []TrafficTarget
	Job       JobSpec
	Schedule  ScheduleSpec
	Workflow  WorkflowSpec

	Labels              map[string]string
	Annotations         map[string]string
	TemplateAnnotations map[string]string
}

type EnvVar struct {
	Name      string
	Value     string
	SecretRef *SecretKeyRef
}

type SecretKeyRef struct {
	Name string
	Key  string
}

type SecretRef struct {
	Name string
}

type ConfigFileMount struct {
	ConfigMap string
	Key       string
	MountPath string
}

type ResourceRequirements struct {
	CPU    string
	Memory string
}

type HealthChecks struct {
	Readiness *ProbeSpec
	Liveness  *ProbeSpec
}

type ProbeSpec struct {
	Type                string
	Path                string
	Port                int32
	InitialDelaySeconds int32
	PeriodSeconds       int32
	TimeoutSeconds      int32
	FailureThreshold    int32
}

type ScalingSpec struct {
	MinScale          int32
	MaxScale          int32
	TargetConcurrency int64
	ScaleToZeroGrace  string
}

type NetworkSpec struct {
	Port  int32
	Hosts []string
	Paths []string
}

type TrafficTarget struct {
	RevisionName   string
	Percent        int32
	LatestRevision bool
}

type JobSpec struct {
	TimeoutSeconds int32
	Parallelism    int32
	BackoffLimit   int32
}

type ScheduleSpec struct {
	Cron     string
	Timezone string
}

type WorkflowSpec struct {
	TemplateRef        string
	RetryLimit         int32
	ServiceAccountName string
}
