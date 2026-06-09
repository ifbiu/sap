package renderer

import (
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/candide/sap/controller/runtime"
)

// CronJobRenderer renders a batch/v1 CronJob from a Cron RuntimeSpec.
type CronJobRenderer struct{}

func (c *CronJobRenderer) Render(spec runtime.RuntimeSpec) ([]unstructured.Unstructured, error) {
	if spec.Runtime != runtime.RuntimeCron {
		return nil, fmt.Errorf("cronjob renderer: expected cron runtime, got %s", spec.Runtime)
	}
	if spec.Image == "" {
		return nil, fmt.Errorf("cronjob renderer: image is required")
	}

	container := map[string]interface{}{
		"name":            "job",
		"image":           spec.Image,
		"securityContext": restrictedContainerSecurityContext(),
	}
	if len(spec.Command) > 0 {
		container["command"] = toSliceInterface(spec.Command)
	}
	if len(spec.Args) > 0 {
		container["args"] = toSliceInterface(spec.Args)
	}
	if len(spec.Env) > 0 {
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
		container["env"] = env
	}
	if len(spec.Secrets) > 0 {
		envFrom := make([]interface{}, 0, len(spec.Secrets))
		for _, s := range spec.Secrets {
			envFrom = append(envFrom, map[string]interface{}{
				"secretRef": map[string]interface{}{"name": s.Name},
			})
		}
		container["envFrom"] = envFrom
	}
	reqCPU, reqMem, limCPU, limMem := resourceRequestsLimits(spec.Resources)
	container["resources"] = map[string]interface{}{
		"requests": map[string]interface{}{
			"cpu":    reqCPU,
			"memory": reqMem,
		},
		"limits": map[string]interface{}{
			"cpu":    limCPU,
			"memory": limMem,
		},
	}

	jobSpec := map[string]interface{}{
		"backoffLimit": spec.Job.BackoffLimit,
		"parallelism":  spec.Job.Parallelism,
		"template": map[string]interface{}{
			"metadata": map[string]interface{}{
				"labels": toMapString(spec.Labels),
			},
			"spec": map[string]interface{}{
				"automountServiceAccountToken": false,
				"restartPolicy":                "Never",
				"securityContext":              restrictedPodSecurityContext(),
				"containers":                   []interface{}{container},
			},
		},
	}
	if spec.Job.TimeoutSeconds > 0 {
		jobSpec["activeDeadlineSeconds"] = spec.Job.TimeoutSeconds
	}
	cronSpec := map[string]interface{}{
		"schedule":                   spec.Schedule.Cron,
		"concurrencyPolicy":          "Forbid",
		"successfulJobsHistoryLimit": int64(3),
		"failedJobsHistoryLimit":     int64(3),
		"jobTemplate": map[string]interface{}{
			"metadata": map[string]interface{}{
				"labels": toMapString(spec.Labels),
			},
			"spec": jobSpec,
		},
	}
	if spec.Schedule.Timezone != "" {
		cronSpec["timeZone"] = spec.Schedule.Timezone
	}

	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "batch/v1",
			"kind":       "CronJob",
			"metadata": map[string]interface{}{
				"name":        spec.Name,
				"namespace":   spec.Namespace,
				"labels":      toMapString(spec.Labels),
				"annotations": toMapString(spec.Annotations),
			},
			"spec": cronSpec,
		},
	}

	return []unstructured.Unstructured{*obj}, nil
}

func toSliceInterface(ss []string) []interface{} {
	out := make([]interface{}, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
