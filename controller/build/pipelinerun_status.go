package build

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// PipelineRunState summarizes Tekton PipelineRun status.
type PipelineRunState struct {
	Phase   string // Pending, Running, Succeeded, Failed
	Message string
	Image   string // repo@sha256:... when succeeded
}

// ParsePipelineRunStatus maps Tekton status to Build phase + image.
func ParsePipelineRunStatus(pr *unstructured.Unstructured) PipelineRunState {
	if pr == nil {
		return PipelineRunState{Phase: "Pending", Message: "PipelineRun not created"}
	}
	conds, _, _ := unstructured.NestedSlice(pr.Object, "status", "conditions")
	for _, c := range conds {
		m, _ := c.(map[string]interface{})
		if m == nil {
			continue
		}
		typ := fmt.Sprint(m["type"])
		status := fmt.Sprint(m["status"])
		reason := fmt.Sprint(m["reason"])
		msg := fmt.Sprint(m["message"])
		switch typ {
		case "Succeeded":
			if status == "True" {
				return PipelineRunState{
					Phase:   "Succeeded",
					Message: "PipelineRun completed",
					Image:   extractImage(pr),
				}
			}
			if status == "False" {
				return PipelineRunState{
					Phase:   "Failed",
					Message: firstNonEmpty(msg, reason, "PipelineRun failed"),
				}
			}
		case "Completed":
			if status == "False" && reason == "Failed" {
				return PipelineRunState{
					Phase:   "Failed",
					Message: firstNonEmpty(msg, reason, "PipelineRun failed"),
				}
			}
		}
	}
	return PipelineRunState{Phase: "Running", Message: "PipelineRun in progress"}
}

func extractImage(pr *unstructured.Unstructured) string {
	if results, ok, _ := unstructured.NestedSlice(pr.Object, "status", "pipelineResults"); ok {
		for _, r := range results {
			m, _ := r.(map[string]interface{})
			if m == nil {
				continue
			}
			if fmt.Sprint(m["name"]) == "image" {
				if v := strings.TrimSpace(fmt.Sprint(m["value"])); v != "" && v != "<nil>" {
					return v
				}
			}
		}
	}
	digest := findResultValue(pr, "IMAGE_DIGEST")
	repoName := FindParam(pr, "image-repo")
	if digest != "" && repoName != "" {
		if strings.HasPrefix(digest, "sha256:") {
			return repoName + "@" + digest
		}
		return repoName + "@sha256:" + digest
	}
	return ""
}

// FindParam reads a PipelineRun spec param value.
func FindParam(pr *unstructured.Unstructured, name string) string {
	return findParam(pr, name)
}

// FindImageFromPipelineRun returns image@sha256 digest from PipelineRun status.
func FindImageFromPipelineRun(pr *unstructured.Unstructured) string {
	return extractImage(pr)
}

// ImageFromTaskRun builds repo@sha256 from Tekton TaskRun results and image-repo param.
func ImageFromTaskRun(tr *unstructured.Unstructured, imageRepo string) string {
	if tr == nil {
		return ""
	}
	digest := findResultValue(tr, "IMAGE_DIGEST")
	if digest == "" || imageRepo == "" {
		return ""
	}
	if strings.HasPrefix(digest, "sha256:") {
		return imageRepo + "@" + digest
	}
	return imageRepo + "@sha256:" + digest
}

func findParam(pr *unstructured.Unstructured, name string) string {
	params, ok, _ := unstructured.NestedSlice(pr.Object, "spec", "params")
	if !ok {
		return ""
	}
	for _, p := range params {
		m, _ := p.(map[string]interface{})
		if m == nil {
			continue
		}
		if fmt.Sprint(m["name"]) == name {
			return strings.TrimSpace(fmt.Sprint(m["value"]))
		}
	}
	return ""
}

func findResultValue(obj *unstructured.Unstructured, name string) string {
	results, ok, _ := unstructured.NestedSlice(obj.Object, "status", "results")
	if !ok {
		results, ok, _ = unstructured.NestedSlice(obj.Object, "status", "pipelineResults")
	}
	if !ok {
		return ""
	}
	for _, r := range results {
		m, _ := r.(map[string]interface{})
		if m == nil {
			continue
		}
		if fmt.Sprint(m["name"]) == name {
			return strings.TrimSpace(fmt.Sprint(m["value"]))
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" && v != "<nil>" {
			return v
		}
	}
	return ""
}
