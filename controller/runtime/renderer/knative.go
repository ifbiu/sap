package renderer

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/candide/sap/controller/runtime"
)

const knativeServiceAPIVersion = "serving.knative.dev/v1"

// DefaultHTTPImage is used when Application has no built image yet (pre-build GitOps placeholder).
const DefaultHTTPImage = "ghcr.io/knative/helloworld-go:latest"

// KnativeRenderer renders a Knative Service from an HTTP RuntimeSpec.
type KnativeRenderer struct{}

func (k *KnativeRenderer) Render(spec runtime.RuntimeSpec) ([]unstructured.Unstructured, error) {
	if spec.Runtime != runtime.RuntimeHTTP {
		return nil, fmt.Errorf("knative renderer: expected http runtime, got %s", spec.Runtime)
	}

	container := map[string]interface{}{
		"name":            "user-container",
		"ports":           []interface{}{map[string]interface{}{"containerPort": spec.Network.Port}},
		"securityContext": restrictedContainerSecurityContext(),
	}
	image := spec.Image
	if image == "" {
		image = DefaultHTTPImage
	}
	container["image"] = image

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
	if probe := renderProbe(spec.Health.Readiness, spec.Network.Port); probe != nil {
		container["readinessProbe"] = probe
	}
	if probe := renderProbe(spec.Health.Liveness, spec.Network.Port); probe != nil {
		container["livenessProbe"] = probe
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

	volumes := configVolumes(spec.Configs)
	if len(spec.Configs) > 0 {
		mounts := make([]interface{}, 0, len(spec.Configs))
		for _, cfg := range spec.Configs {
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
		if len(mounts) > 0 {
			container["volumeMounts"] = mounts
		}
	}

	metaAnn := copyStringMap(spec.Annotations)
	if len(spec.Network.Hosts) > 0 {
		if metaAnn == nil {
			metaAnn = map[string]string{}
		}
		metaAnn["sap.ifbiu.com/route-hosts"] = joinHosts(spec.Network.Hosts)
	}
	templateAnn := mergeStringMaps(knativeScalingAnnotations(spec.Scaling), spec.TemplateAnnotations)

	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": knativeServiceAPIVersion,
			"kind":       "Service",
			"metadata": map[string]interface{}{
				"name":        spec.Name,
				"namespace":   spec.Namespace,
				"labels":      toMapString(spec.Labels),
				"annotations": toMapString(metaAnn),
			},
			"spec": map[string]interface{}{
				"template": map[string]interface{}{
					"metadata": map[string]interface{}{
						"labels":      toMapString(spec.Labels),
						"annotations": toMapString(templateAnn),
					},
					"spec": map[string]interface{}{
						"automountServiceAccountToken": false,
						"containers":                   []interface{}{container},
					},
				},
			},
		},
	}
	if len(volumes) > 0 {
		templateSpec := obj.Object["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})
		templateSpec["volumes"] = volumes
	}

	if len(spec.Traffic) > 0 {
		traffic := make([]interface{}, 0, len(spec.Traffic))
		for _, t := range spec.Traffic {
			entry := map[string]interface{}{
				"percent": t.Percent,
			}
			if t.RevisionName != "" {
				entry["revisionName"] = t.RevisionName
			}
			if t.LatestRevision {
				entry["latestRevision"] = true
			}
			traffic = append(traffic, entry)
		}
		obj.Object["spec"].(map[string]interface{})["traffic"] = traffic
	}

	out := []unstructured.Unstructured{*obj}
	for _, host := range spec.Network.Hosts {
		if host == "" || isKnativeBuiltInHost(host, spec) {
			continue
		}
		out = append(out, domainMappingObject(host, spec))
	}
	return out, nil
}

func renderProbe(probe *runtime.ProbeSpec, defaultPort int32) map[string]interface{} {
	if probe == nil {
		return nil
	}
	port := probe.Port
	if port <= 0 {
		port = defaultPort
	}
	if port <= 0 {
		port = 8080
	}
	out := map[string]interface{}{}
	switch strings.ToLower(strings.TrimSpace(probe.Type)) {
	case "http", "httpget", "http-get":
		path := strings.TrimSpace(probe.Path)
		if path == "" {
			path = "/"
		}
		out["httpGet"] = map[string]interface{}{
			"path": path,
			"port": port,
		}
	default:
		out["tcpSocket"] = map[string]interface{}{
			"port": port,
		}
	}
	if probe.InitialDelaySeconds > 0 {
		out["initialDelaySeconds"] = probe.InitialDelaySeconds
	}
	if probe.PeriodSeconds > 0 {
		out["periodSeconds"] = probe.PeriodSeconds
	}
	if probe.TimeoutSeconds > 0 {
		out["timeoutSeconds"] = probe.TimeoutSeconds
	}
	if probe.FailureThreshold > 0 {
		out["failureThreshold"] = probe.FailureThreshold
	}
	return out
}

func configVolumes(configs []runtime.ConfigFileMount) []interface{} {
	seen := map[string]bool{}
	volumes := make([]interface{}, 0, len(configs))
	for _, cfg := range configs {
		if cfg.ConfigMap == "" || seen[cfg.ConfigMap] {
			continue
		}
		seen[cfg.ConfigMap] = true
		volumes = append(volumes, map[string]interface{}{
			"name": configVolumeName(cfg.ConfigMap),
			"configMap": map[string]interface{}{
				"name": cfg.ConfigMap,
			},
		})
	}
	return volumes
}

func configVolumeName(configMap string) string {
	name := "config-" + strings.ToLower(configMap)
	name = strings.ReplaceAll(name, "_", "-")
	name = strings.ReplaceAll(name, ".", "-")
	if len(name) <= 63 {
		return name
	}
	return name[:63]
}

const domainMappingAPIVersion = "serving.knative.dev/v1beta1"

func domainMappingObject(host string, spec runtime.RuntimeSpec) unstructured.Unstructured {
	labels := copyStringMap(spec.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels["sap.io/domain-mapping"] = "true"
	return unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": domainMappingAPIVersion,
			"kind":       "DomainMapping",
			"metadata": map[string]interface{}{
				"name":      host,
				"namespace": spec.Namespace,
				"labels":    toMapString(labels),
			},
			"spec": map[string]interface{}{
				"ref": map[string]interface{}{
					"apiVersion": knativeServiceAPIVersion,
					"kind":       "Service",
					"name":       spec.Name,
				},
			},
		},
	}
}

// isKnativeBuiltInHost skips hosts net-istio already adds for the Service.
func isKnativeBuiltInHost(host string, spec runtime.RuntimeSpec) bool {
	base := spec.Name + "." + spec.Namespace
	switch host {
	case base,
		base + ".svc",
		base + ".svc.cluster.local",
		base + ".candide.local":
		return true
	}
	return strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".svc.cluster.local")
}

func knativeScalingAnnotations(s runtime.ScalingSpec) map[string]string {
	ann := map[string]string{}
	if s.MinScale >= 0 {
		ann["autoscaling.knative.dev/min-scale"] = fmt.Sprintf("%d", s.MinScale)
	}
	if s.MaxScale > 0 {
		ann["autoscaling.knative.dev/max-scale"] = fmt.Sprintf("%d", s.MaxScale)
	}
	if s.TargetConcurrency > 0 {
		ann["autoscaling.knative.dev/target"] = fmt.Sprintf("%d", s.TargetConcurrency)
	}
	if s.ScaleToZeroGrace != "" {
		ann["autoscaling.knative.dev/scale-to-zero-pod-retention-period"] = s.ScaleToZeroGrace
	}
	return ann
}

func toMapString(m map[string]string) map[string]interface{} {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func copyStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func mergeStringMaps(base map[string]string, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	out := copyStringMap(base)
	if out == nil {
		out = map[string]string{}
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func resourceRequestsLimits(r runtime.ResourceRequirements) (reqCPU, reqMem, limCPU, limMem string) {
	reqCPU, reqMem = "100m", "128Mi"
	limCPU, limMem = "500m", "512Mi"
	if r.CPU != "" {
		reqCPU = r.CPU
		limCPU = r.CPU
	}
	if r.Memory != "" {
		reqMem = r.Memory
		limMem = r.Memory
	}
	return reqCPU, reqMem, limCPU, limMem
}

func secretKeyOrDefault(key string) string {
	if key == "" {
		return "value"
	}
	return key
}

func joinHosts(hosts []string) string {
	if len(hosts) == 0 {
		return ""
	}
	out := hosts[0]
	for i := 1; i < len(hosts); i++ {
		out += "," + hosts[i]
	}
	return out
}
