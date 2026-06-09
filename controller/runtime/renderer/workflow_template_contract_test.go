package renderer

import (
	"os"
	"testing"

	"sigs.k8s.io/yaml"
)

func TestSingleContainerWorkflowTemplateContract(t *testing.T) {
	raw, err := os.ReadFile("../../../../../manifests/argo-workflows/clusterworkflowtemplate-sap-single-container-v1.yaml")
	if err != nil {
		t.Fatalf("read workflow template: %v", err)
	}
	var doc map[string]interface{}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse workflow template: %v", err)
	}
	if doc["kind"] != "ClusterWorkflowTemplate" {
		t.Fatalf("kind=%v", doc["kind"])
	}
	metadata := doc["metadata"].(map[string]interface{})
	if metadata["name"] != "sap-single-container-v1" {
		t.Fatalf("name=%v", metadata["name"])
	}

	spec := doc["spec"].(map[string]interface{})
	if spec["entrypoint"] != "main" {
		t.Fatalf("entrypoint=%v", spec["entrypoint"])
	}
	args := spec["arguments"].(map[string]interface{})
	params := parameterNames(args["parameters"].([]interface{}))
	for _, name := range []string{
		"image",
		"commandJson",
		"argsJson",
		"envJson",
		"configFilesJson",
		"resourcesJson",
		"podSpecPatchJson",
		"timeoutSeconds",
		"retryLimit",
	} {
		if !params[name] {
			t.Fatalf("missing argument parameter %q in %v", name, params)
		}
	}

	templates := spec["templates"].([]interface{})
	mainTemplate := templates[0].(map[string]interface{})
	if mainTemplate["name"] != "main" {
		t.Fatalf("template name=%v", mainTemplate["name"])
	}
	if mainTemplate["podSpecPatch"] != "{{inputs.parameters.podSpecPatchJson}}" {
		t.Fatalf("podSpecPatch=%v", mainTemplate["podSpecPatch"])
	}
	retry := mainTemplate["retryStrategy"].(map[string]interface{})
	if retry["limit"] != "{{inputs.parameters.retryLimit}}" {
		t.Fatalf("retry limit=%v", retry["limit"])
	}
	container := mainTemplate["container"].(map[string]interface{})
	if container["image"] != "{{inputs.parameters.image}}" {
		t.Fatalf("container image=%v", container["image"])
	}
	if _, ok := mainTemplate["dag"]; ok {
		t.Fatal("template should remain single-container, found dag")
	}
	if _, ok := mainTemplate["steps"]; ok {
		t.Fatal("template should remain single-container, found steps")
	}
}

func parameterNames(raw []interface{}) map[string]bool {
	out := map[string]bool{}
	for _, item := range raw {
		param := item.(map[string]interface{})
		if name, ok := param["name"].(string); ok {
			out[name] = true
		}
	}
	return out
}
