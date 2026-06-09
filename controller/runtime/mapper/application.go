package mapper

import (
	"encoding/json"
	"fmt"
	"strings"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

const (
	applicationConfigFilesAnnotation    = "sap.io/config-files"
	applicationConfigRevisionAnnotation = "sap.io/config-revision"
	runtimeConfigRevisionAnnotation     = "sap.ifbiu.com/config-revision"
)

type applicationConfigFileRef struct {
	ConfigMap string `json:"configMap"`
	Key       string `json:"key"`
	MountPath string `json:"mountPath"`
}

// ApplicationToRuntimeSpec maps an Application CR to RuntimeSpec.
func ApplicationToRuntimeSpec(app *sapv1alpha1.Application) (runtime.RuntimeSpec, error) {
	if app == nil {
		return runtime.RuntimeSpec{}, fmt.Errorf("application is nil")
	}
	if app.Spec.Runtime != "http" {
		return runtime.RuntimeSpec{}, fmt.Errorf("unsupported runtime %q (only http is supported)", app.Spec.Runtime)
	}

	spec := runtime.RuntimeSpec{
		Name:      app.Name,
		Namespace: app.Namespace,
		Project:   app.Spec.Project,
		Runtime:   runtime.RuntimeHTTP,
		Image:     firstNonEmpty(app.Status.Image, app.Spec.Image),
		Labels: map[string]string{
			"sap.io/project":     app.Spec.Project,
			"sap.io/application": app.Name,
			"sap.io/runtime":     "http",
		},
		Annotations:         copyMap(filterSAPAnnotations(app.Annotations)),
		TemplateAnnotations: configTemplateAnnotations(app.Annotations),
	}

	if app.Spec.Port > 0 {
		spec.Network.Port = app.Spec.Port
	} else {
		spec.Network.Port = 8080
	}
	if app.Spec.Route != nil {
		spec.Network.Hosts = append([]string(nil), app.Spec.Route.Hosts...)
		spec.Network.Paths = append([]string(nil), app.Spec.Route.Paths...)
	}
	if len(spec.Network.Paths) == 0 {
		spec.Network.Paths = []string{"/"}
	}

	if app.Spec.Scaling != nil {
		spec.Scaling = runtime.ScalingSpec{
			MinScale:          app.Spec.Scaling.MinScale,
			MaxScale:          app.Spec.Scaling.MaxScale,
			TargetConcurrency: app.Spec.Scaling.TargetConcurrency,
			ScaleToZeroGrace:  app.Spec.Scaling.ScaleToZeroGracePeriod,
		}
	} else {
		spec.Scaling = runtime.ScalingSpec{MinScale: 0, MaxScale: 10, TargetConcurrency: 100, ScaleToZeroGrace: "30s"}
	}

	for _, t := range app.Spec.Traffic {
		spec.Traffic = append(spec.Traffic, runtime.TrafficTarget{
			RevisionName:   t.RevisionName,
			Percent:        t.Percent,
			LatestRevision: t.LatestRevision,
		})
	}
	if len(spec.Traffic) == 0 {
		spec.Traffic = []runtime.TrafficTarget{{
			Percent:        100,
			LatestRevision: true,
		}}
	}

	if app.Spec.Resources != nil {
		spec.Resources = runtime.ResourceRequirements{
			CPU:    app.Spec.Resources.CPU,
			Memory: app.Spec.Resources.Memory,
		}
	}
	spec.Health = mapHealthChecks(app.Spec.HealthChecks, spec.Network.Port)

	spec.Env = mapEnvVars(app.Spec.Env)
	spec.Secrets = mapSecretRefs(app.Spec.Secrets)
	spec.Configs = mapConfigFileMounts(app.Annotations)

	return spec, nil
}

func mapHealthChecks(in *sapv1alpha1.HealthChecks, defaultPort int32) runtime.HealthChecks {
	if in == nil {
		return runtime.HealthChecks{}
	}
	return runtime.HealthChecks{
		Readiness: mapProbeSpec(in.Readiness, defaultPort),
		Liveness:  mapProbeSpec(in.Liveness, defaultPort),
	}
}

func mapProbeSpec(in *sapv1alpha1.ProbeSpec, defaultPort int32) *runtime.ProbeSpec {
	if in == nil {
		return nil
	}
	port := in.Port
	if port <= 0 {
		port = defaultPort
	}
	return &runtime.ProbeSpec{
		Type:                in.Type,
		Path:                in.Path,
		Port:                port,
		InitialDelaySeconds: in.InitialDelaySeconds,
		PeriodSeconds:       in.PeriodSeconds,
		TimeoutSeconds:      in.TimeoutSeconds,
		FailureThreshold:    in.FailureThreshold,
	}
}

func mapConfigFileMounts(annotations map[string]string) []runtime.ConfigFileMount {
	raw := strings.TrimSpace(annotations[applicationConfigFilesAnnotation])
	if raw == "" {
		return nil
	}
	var refs []applicationConfigFileRef
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil
	}
	out := make([]runtime.ConfigFileMount, 0, len(refs))
	for _, ref := range refs {
		if ref.ConfigMap == "" || ref.Key == "" || ref.MountPath == "" {
			continue
		}
		out = append(out, runtime.ConfigFileMount{
			ConfigMap: ref.ConfigMap,
			Key:       ref.Key,
			MountPath: ref.MountPath,
		})
	}
	return out
}

func configTemplateAnnotations(annotations map[string]string) map[string]string {
	revision := strings.TrimSpace(annotations[applicationConfigRevisionAnnotation])
	if revision == "" {
		return nil
	}
	return map[string]string{runtimeConfigRevisionAnnotation: revision}
}

func mapEnvVars(in []sapv1alpha1.EnvVar) []runtime.EnvVar {
	out := make([]runtime.EnvVar, 0, len(in))
	for _, e := range in {
		ev := runtime.EnvVar{Name: e.Name, Value: e.Value}
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			ev.SecretRef = &runtime.SecretKeyRef{
				Name: e.ValueFrom.SecretKeyRef.Name,
				Key:  e.ValueFrom.SecretKeyRef.Key,
			}
		}
		out = append(out, ev)
	}
	return out
}

func mapSecretRefs(in []sapv1alpha1.SecretRef) []runtime.SecretRef {
	out := make([]runtime.SecretRef, 0, len(in))
	for _, s := range in {
		out = append(out, runtime.SecretRef{Name: s.Name})
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func filterSAPAnnotations(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string)
	for k, v := range m {
		if strings.HasPrefix(k, "sap.io/") {
			continue
		}
		out[k] = v
	}
	return out
}

func copyMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
