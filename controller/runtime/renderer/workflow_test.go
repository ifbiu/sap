package renderer

import (
	"encoding/json"
	"testing"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

func TestWorkflowRendererRender(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name:      "ckbackup-backup-abc",
		Namespace: "sap-bill",
		Project:   "bill",
		Runtime:   runtime.RuntimeAsync,
		Image:     "registry.local/ckbackup:worker",
		Command:   []string{"/ckbackup"},
		Args:      []string{"backup", "--task-id", "42"},
		Env: []runtime.EnvVar{
			{Name: "MODE", Value: "backup"},
			{Name: "PASSWORD", SecretRef: &runtime.SecretKeyRef{Name: "ckbackup-secret", Key: "password"}},
		},
		Secrets: []runtime.SecretRef{{Name: "ckbackup-env"}},
		Configs: []runtime.ConfigFileMount{{
			ConfigMap: "sap-app-ckbackup-config",
			Key:       "file-conf.yaml",
			MountPath: "/app/conf.yaml",
		}},
		Resources: runtime.ResourceRequirements{CPU: "1", Memory: "1Gi"},
		Job:       runtime.JobSpec{TimeoutSeconds: 1200},
		Workflow:  runtime.WorkflowSpec{TemplateRef: sapv1alpha1.DefaultWorkflowTemplateRef, RetryLimit: 1},
		Labels: map[string]string{
			"sap.io/project":        "bill",
			"sap.io/application":    "ckbackup",
			"sap.io/operation":      "ckbackup-backup-abc",
			"sap.io/operation-type": "clickhouse-backup",
			"sap.io/runtime":        "workflow",
		},
	}

	objs, err := (&WorkflowRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 1 {
		t.Fatalf("objects=%d", len(objs))
	}
	obj := objs[0].Object
	if obj["apiVersion"] != "argoproj.io/v1alpha1" || obj["kind"] != "Workflow" {
		t.Fatalf("unexpected object=%+v", obj)
	}
	metadata := obj["metadata"].(map[string]interface{})
	labels := metadata["labels"].(map[string]interface{})
	if labels["sap.io/runtime"] != "workflow" || labels["sap.io/application"] != "ckbackup" {
		t.Fatalf("labels=%v", labels)
	}

	workflowSpec := obj["spec"].(map[string]interface{})
	templateRef := workflowSpec["workflowTemplateRef"].(map[string]interface{})
	if templateRef["name"] != sapv1alpha1.DefaultWorkflowTemplateRef {
		t.Fatalf("workflowTemplateRef=%v", templateRef)
	}
	if templateRef["clusterScope"] != true {
		t.Fatalf("workflowTemplateRef should use clusterScope, got %v", templateRef)
	}
	if workflowSpec["serviceAccountName"] != runtime.DefaultWorkflowServiceAccountName {
		t.Fatalf("serviceAccountName=%v", workflowSpec["serviceAccountName"])
	}
	if workflowSpec["activeDeadlineSeconds"] != int64(1200) {
		t.Fatalf("activeDeadlineSeconds=%v", workflowSpec["activeDeadlineSeconds"])
	}
	podMetadata := workflowSpec["podMetadata"].(map[string]interface{})
	podLabels := podMetadata["labels"].(map[string]interface{})
	if podLabels["sap.io/operation"] != "ckbackup-backup-abc" {
		t.Fatalf("pod labels=%v", podLabels)
	}

	params := workflowParams(t, workflowSpec)
	if params["image"] != "registry.local/ckbackup:worker" {
		t.Fatalf("image param=%q", params["image"])
	}
	if params["timeoutSeconds"] != "1200" || params["retryLimit"] != "1" {
		t.Fatalf("timeout/retry params=%v", params)
	}
	var command []string
	if err := json.Unmarshal([]byte(params["commandJson"]), &command); err != nil {
		t.Fatalf("decode commandJson: %v", err)
	}
	if len(command) != 1 || command[0] != "/ckbackup" {
		t.Fatalf("command=%v", command)
	}
	var envPayload map[string][]map[string]interface{}
	if err := json.Unmarshal([]byte(params["envJson"]), &envPayload); err != nil {
		t.Fatalf("decode envJson: %v", err)
	}
	if len(envPayload["env"]) != 2 || len(envPayload["envFrom"]) != 1 {
		t.Fatalf("env payload=%v", envPayload)
	}
	var configPayload map[string][]map[string]interface{}
	if err := json.Unmarshal([]byte(params["configFilesJson"]), &configPayload); err != nil {
		t.Fatalf("decode configFilesJson: %v", err)
	}
	if len(configPayload["volumes"]) != 1 || len(configPayload["volumeMounts"]) != 1 {
		t.Fatalf("config payload=%v", configPayload)
	}
	var resources map[string]map[string]string
	if err := json.Unmarshal([]byte(params["resourcesJson"]), &resources); err != nil {
		t.Fatalf("decode resourcesJson: %v", err)
	}
	if resources["requests"]["cpu"] != "1" || resources["limits"]["memory"] != "1Gi" {
		t.Fatalf("resources=%v", resources)
	}
	var podSpecPatch map[string]interface{}
	if err := json.Unmarshal([]byte(params["podSpecPatchJson"]), &podSpecPatch); err != nil {
		t.Fatalf("decode podSpecPatchJson: %v", err)
	}
	containers := podSpecPatch["containers"].([]interface{})
	container := containers[0].(map[string]interface{})
	if container["name"] != "main" {
		t.Fatalf("container patch=%v", container)
	}
	patchCommand := container["command"].([]interface{})
	if len(patchCommand) != 1 || patchCommand[0] != "/ckbackup" {
		t.Fatalf("patch command=%v", patchCommand)
	}
	if len(container["envFrom"].([]interface{})) != 1 {
		t.Fatalf("patch envFrom=%v", container["envFrom"])
	}
	if len(podSpecPatch["volumes"].([]interface{})) != 1 {
		t.Fatalf("patch volumes=%v", podSpecPatch["volumes"])
	}
	if _, ok := workflowSpec["templates"]; ok {
		t.Fatalf("renderer should not accept inline user templates: %v", workflowSpec["templates"])
	}
}

func TestWorkflowRendererRejectsUnsupportedTemplate(t *testing.T) {
	_, err := (&WorkflowRenderer{}).Render(runtime.RuntimeSpec{
		Name:     "bad",
		Runtime:  runtime.RuntimeAsync,
		Image:    "worker:latest",
		Workflow: runtime.WorkflowSpec{TemplateRef: "custom-template"},
	})
	if err == nil {
		t.Fatal("expected unsupported template error")
	}
}

func TestWorkflowRendererRegistered(t *testing.T) {
	r, err := Get(runtime.RuntimeAsync)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.(*WorkflowRenderer); !ok {
		t.Fatalf("renderer=%T", r)
	}
}

func workflowParams(t *testing.T, workflowSpec map[string]interface{}) map[string]string {
	t.Helper()
	args := workflowSpec["arguments"].(map[string]interface{})
	rawParams := args["parameters"].([]interface{})
	params := map[string]string{}
	for _, raw := range rawParams {
		param := raw.(map[string]interface{})
		params[param["name"].(string)] = param["value"].(string)
	}
	return params
}
