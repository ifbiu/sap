package mapper

import (
	"fmt"
	"strings"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

// ApplicationWorkerImage is the container image used for async Operation workers.
func ApplicationWorkerImage(app *sapv1alpha1.Application) string {
	if app == nil {
		return ""
	}
	return firstNonEmpty(strings.TrimSpace(app.Status.Image), strings.TrimSpace(app.Spec.Image))
}

// FunctionWorkerImage is the container image used for async Operation workers.
func FunctionWorkerImage(fn *sapv1alpha1.Function) string {
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn.Status.Image)
}

// ApplicationOperationConfigFiles maps sap.io/config-files annotation to Operation mounts.
func ApplicationOperationConfigFiles(app *sapv1alpha1.Application) []sapv1alpha1.AsyncOperationConfigFile {
	if app == nil {
		return nil
	}
	mounts := mapConfigFileMounts(app.Annotations)
	if len(mounts) == 0 {
		return nil
	}
	out := make([]sapv1alpha1.AsyncOperationConfigFile, 0, len(mounts))
	for _, m := range mounts {
		out = append(out, sapv1alpha1.AsyncOperationConfigFile{
			ConfigMap: m.ConfigMap,
			Key:       m.Key,
			MountPath: m.MountPath,
		})
	}
	return out
}

// OperationToRuntimeSpec maps AsyncOperation to RuntimeSpec for Workflow rendering.
func OperationToRuntimeSpec(op *sapv1alpha1.AsyncOperation) (runtime.RuntimeSpec, error) {
	if op == nil {
		return runtime.RuntimeSpec{}, fmt.Errorf("operation is nil")
	}
	image := strings.TrimSpace(op.Spec.Image)
	if image == "" {
		return runtime.RuntimeSpec{}, fmt.Errorf("operation image is required")
	}

	project := strings.TrimSpace(op.Spec.Project)
	if project == "" {
		project = strings.TrimSpace(op.Labels["sap.io/project"])
	}

	templateRef := strings.TrimSpace(op.Spec.WorkflowTemplateRef)
	if templateRef == "" {
		templateRef = sapv1alpha1.DefaultWorkflowTemplateRef
	}

	timeoutSeconds := op.Spec.TimeoutSeconds
	if timeoutSeconds <= 0 {
		timeoutSeconds = sapv1alpha1.DefaultOperationTimeoutSeconds
	}
	retryLimit := op.Spec.RetryLimit
	if retryLimit < 0 {
		retryLimit = sapv1alpha1.DefaultOperationRetryLimit
	}

	spec := runtime.RuntimeSpec{
		Name:      op.Name,
		Namespace: op.Namespace,
		Project:   project,
		Runtime:   runtime.RuntimeAsync,
		Image:     image,
		Command:   append([]string(nil), op.Spec.Command...),
		Args:      append([]string(nil), op.Spec.Args...),
		Env:       mapEnvVars(op.Spec.Env),
		Secrets:   mapSecretRefs(op.Spec.Secrets),
		Configs:   mapOperationConfigFiles(op.Spec.ConfigFiles),
		Job: runtime.JobSpec{
			TimeoutSeconds: timeoutSeconds,
		},
		Workflow: runtime.WorkflowSpec{
			TemplateRef:        templateRef,
			RetryLimit:         retryLimit,
			ServiceAccountName: runtime.DefaultWorkflowServiceAccountName,
		},
		Labels:      operationWorkflowLabels(op),
		Annotations: copyMap(filterSAPAnnotations(op.Annotations)),
	}
	if op.Spec.Resources != nil {
		spec.Resources = runtime.ResourceRequirements{
			CPU:    op.Spec.Resources.CPU,
			Memory: op.Spec.Resources.Memory,
		}
	}
	return spec, nil
}

func operationWorkflowLabels(op *sapv1alpha1.AsyncOperation) map[string]string {
	labels := copyMap(op.Labels)
	if labels == nil {
		labels = make(map[string]string)
	}
	if project := strings.TrimSpace(op.Spec.Project); project != "" {
		labels["sap.io/project"] = project
	} else if labels["sap.io/project"] == "" {
		labels["sap.io/project"] = strings.TrimSpace(op.Labels["sap.io/project"])
	}
	labels["sap.io/operation"] = op.Name
	if opType := strings.TrimSpace(op.Spec.OperationType); opType != "" {
		labels["sap.io/operation-type"] = opType
	}
	labels["sap.io/runtime"] = "workflow"

	ownerKind := strings.TrimSpace(op.Spec.Owner.Kind)
	ownerName := strings.TrimSpace(op.Spec.Owner.Name)
	switch ownerKind {
	case sapv1alpha1.KindApplication:
		if ownerName != "" {
			labels["sap.io/application"] = ownerName
		}
	case sapv1alpha1.KindFunction:
		if ownerName != "" {
			labels["sap.io/function"] = ownerName
		}
	}
	return labels
}

func mapOperationConfigFiles(in []sapv1alpha1.AsyncOperationConfigFile) []runtime.ConfigFileMount {
	out := make([]runtime.ConfigFileMount, 0, len(in))
	for _, f := range in {
		if strings.TrimSpace(f.ConfigMap) == "" || strings.TrimSpace(f.Key) == "" || strings.TrimSpace(f.MountPath) == "" {
			continue
		}
		out = append(out, runtime.ConfigFileMount{
			ConfigMap: strings.TrimSpace(f.ConfigMap),
			Key:       strings.TrimSpace(f.Key),
			MountPath: strings.TrimSpace(f.MountPath),
		})
	}
	return out
}
