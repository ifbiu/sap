package renderer

import (
	"encoding/json"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

// WorkflowRenderer renders an Argo Workflow from an Async RuntimeSpec.
type WorkflowRenderer struct{}

func (w *WorkflowRenderer) Render(spec runtime.RuntimeSpec) ([]unstructured.Unstructured, error) {
	if spec.Runtime != runtime.RuntimeAsync {
		return nil, fmt.Errorf("workflow renderer: expected async runtime, got %s", spec.Runtime)
	}
	if spec.Image == "" {
		return nil, fmt.Errorf("workflow renderer: image is required")
	}
	templateRef := spec.Workflow.TemplateRef
	if templateRef == "" {
		templateRef = sapv1alpha1.DefaultWorkflowTemplateRef
	}
	if templateRef != sapv1alpha1.DefaultWorkflowTemplateRef {
		return nil, fmt.Errorf("workflow renderer: unsupported workflowTemplateRef %q", templateRef)
	}

	params, err := workflowParameters(spec, templateRef)
	if err != nil {
		return nil, err
	}
	workflowSpec := map[string]interface{}{
		"workflowTemplateRef": map[string]interface{}{
			"name":         templateRef,
			"clusterScope": true,
		},
		"serviceAccountName": workflowServiceAccountName(spec),
		"arguments": map[string]interface{}{
			"parameters": params,
		},
		"podMetadata": map[string]interface{}{
			"labels": toMapString(spec.Labels),
		},
	}
	if spec.Job.TimeoutSeconds > 0 {
		workflowSpec["activeDeadlineSeconds"] = int64(spec.Job.TimeoutSeconds)
	}

	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "Workflow",
			"metadata": map[string]interface{}{
				"name":        spec.Name,
				"namespace":   spec.Namespace,
				"labels":      toMapString(spec.Labels),
				"annotations": toMapString(spec.Annotations),
			},
			"spec": workflowSpec,
		},
	}

	return []unstructured.Unstructured{*obj}, nil
}

func workflowServiceAccountName(spec runtime.RuntimeSpec) string {
	if spec.Workflow.ServiceAccountName != "" {
		return spec.Workflow.ServiceAccountName
	}
	return runtime.DefaultWorkflowServiceAccountName
}

func workflowParameters(spec runtime.RuntimeSpec, templateRef string) ([]interface{}, error) {
	commandJSON, err := marshalWorkflowParam(spec.Command)
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal commandJson: %w", err)
	}
	argsJSON, err := marshalWorkflowParam(spec.Args)
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal argsJson: %w", err)
	}
	envJSON, err := marshalWorkflowParam(workflowEnvPayload(spec))
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal envJson: %w", err)
	}
	configFilesJSON, err := marshalWorkflowParam(workflowConfigPayload(spec.Configs))
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal configFilesJson: %w", err)
	}
	resourcesJSON, err := marshalWorkflowParam(workflowResourcePayload(spec.Resources))
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal resourcesJson: %w", err)
	}
	podSpecPatchJSON, err := marshalWorkflowParam(workflowPodSpecPatch(spec))
	if err != nil {
		return nil, fmt.Errorf("workflow renderer: marshal podSpecPatchJson: %w", err)
	}
	return []interface{}{
		workflowParam("image", spec.Image),
		workflowParam("commandJson", commandJSON),
		workflowParam("argsJson", argsJSON),
		workflowParam("envJson", envJSON),
		workflowParam("configFilesJson", configFilesJSON),
		workflowParam("resourcesJson", resourcesJSON),
		workflowParam("podSpecPatchJson", podSpecPatchJSON),
		workflowParam("timeoutSeconds", fmt.Sprintf("%d", spec.Job.TimeoutSeconds)),
		workflowParam("retryLimit", fmt.Sprintf("%d", spec.Workflow.RetryLimit)),
	}, nil
}

func workflowParam(name, value string) map[string]interface{} {
	return map[string]interface{}{
		"name":  name,
		"value": value,
	}
}

func marshalWorkflowParam(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func workflowEnvPayload(spec runtime.RuntimeSpec) map[string]interface{} {
	env := make([]interface{}, 0, len(spec.Env))
	for _, e := range spec.Env {
		entry := map[string]interface{}{"name": e.Name}
		if e.Value != "" {
			entry["value"] = e.Value
		}
		if e.SecretRef != nil {
			entry["valueFrom"] = map[string]interface{}{
				"secretKeyRef": map[string]interface{}{
					"name": e.SecretRef.Name,
					"key":  secretKeyOrDefault(e.SecretRef.Key),
				},
			}
		}
		env = append(env, entry)
	}
	envFrom := make([]interface{}, 0, len(spec.Secrets))
	for _, s := range spec.Secrets {
		envFrom = append(envFrom, map[string]interface{}{
			"secretRef": map[string]interface{}{"name": s.Name},
		})
	}
	return map[string]interface{}{
		"env":     env,
		"envFrom": envFrom,
	}
}

func workflowConfigPayload(configs []runtime.ConfigFileMount) map[string]interface{} {
	mounts := make([]interface{}, 0, len(configs))
	for _, cfg := range configs {
		if cfg.ConfigMap == "" || cfg.Key == "" || cfg.MountPath == "" {
			continue
		}
		mounts = append(mounts, map[string]interface{}{
			"name":      configVolumeName(cfg.ConfigMap),
			"mountPath": cfg.MountPath,
			"subPath":   cfg.Key,
			"readOnly":  true,
		})
	}
	return map[string]interface{}{
		"volumes":      configVolumes(configs),
		"volumeMounts": mounts,
	}
}

func workflowResourcePayload(resources runtime.ResourceRequirements) map[string]interface{} {
	reqCPU, reqMem, limCPU, limMem := resourceRequestsLimits(resources)
	return map[string]interface{}{
		"requests": map[string]interface{}{
			"cpu":    reqCPU,
			"memory": reqMem,
		},
		"limits": map[string]interface{}{
			"cpu":    limCPU,
			"memory": limMem,
		},
	}
}

func workflowPodSpecPatch(spec runtime.RuntimeSpec) map[string]interface{} {
	envPayload := workflowEnvPayload(spec)
	configPayload := workflowConfigPayload(spec.Configs)
	container := map[string]interface{}{
		"name":      "main",
		"resources": workflowResourcePayload(spec.Resources),
	}
	if len(spec.Command) > 0 {
		container["command"] = toSliceInterface(spec.Command)
	}
	if len(spec.Args) > 0 {
		container["args"] = toSliceInterface(spec.Args)
	}
	if env, ok := envPayload["env"].([]interface{}); ok && len(env) > 0 {
		container["env"] = env
	}
	if envFrom, ok := envPayload["envFrom"].([]interface{}); ok && len(envFrom) > 0 {
		container["envFrom"] = envFrom
	}
	if mounts, ok := configPayload["volumeMounts"].([]interface{}); ok && len(mounts) > 0 {
		container["volumeMounts"] = mounts
	}
	patch := map[string]interface{}{
		"containers": []interface{}{container},
	}
	if volumes, ok := configPayload["volumes"].([]interface{}); ok && len(volumes) > 0 {
		patch["volumes"] = volumes
	}
	return patch
}
