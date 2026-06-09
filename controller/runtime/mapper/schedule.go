package mapper

import (
	"fmt"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

// ScheduleToRuntimeSpec maps Schedule (+ optional Application/Function for inheritance) to RuntimeSpec.
func ScheduleToRuntimeSpec(sch *sapv1alpha1.Schedule, app *sapv1alpha1.Application, fn *sapv1alpha1.Function) (runtime.RuntimeSpec, error) {
	if sch == nil {
		return runtime.RuntimeSpec{}, fmt.Errorf("schedule is nil")
	}

	spec := runtime.RuntimeSpec{
		Name:      sch.Name,
		Namespace: sch.Namespace,
		Runtime:   runtime.RuntimeCron,
		Schedule: runtime.ScheduleSpec{
			Cron:     sch.Spec.Cron,
			Timezone: sch.Spec.Timezone,
		},
		Labels: map[string]string{
			"sap.io/runtime": "cron",
		},
		Annotations: copyMap(sch.Annotations),
	}

	if sch.Labels != nil {
		for k, v := range sch.Labels {
			spec.Labels[k] = v
		}
	}
	spec.Labels["sap.io/schedule"] = sch.Name
	if project := sch.Labels["sap.io/project"]; project != "" {
		spec.Project = project
	}

	// Image: template > functionRef > applicationRef status/spec
	if sch.Spec.Template != nil && sch.Spec.Template.Image != "" {
		spec.Image = sch.Spec.Template.Image
		spec.Command = append([]string(nil), sch.Spec.Template.Command...)
		spec.Args = append([]string(nil), sch.Spec.Template.Args...)
		spec.Env = mapEnvVars(sch.Spec.Template.Env)
		spec.Secrets = mapSecretRefs(sch.Spec.Template.Secrets)
	} else if sch.Spec.FunctionRef != "" {
		if fn == nil {
			return runtime.RuntimeSpec{}, fmt.Errorf("functionRef %q requires Function for image inheritance", sch.Spec.FunctionRef)
		}
		spec.Project = fn.Spec.Project
		spec.Labels["sap.io/project"] = fn.Spec.Project
		spec.Labels["sap.io/function"] = fn.Name
		spec.Image = fn.Status.Image
		spec.Env = mapEnvVars(fn.Spec.Env)
		spec.Secrets = mapSecretRefs(fn.Spec.Secrets)
		if spec.Image == "" {
			return runtime.RuntimeSpec{}, fmt.Errorf("function %q has no published image", sch.Spec.FunctionRef)
		}
	} else if sch.Spec.ApplicationRef != "" {
		if app == nil {
			return runtime.RuntimeSpec{}, fmt.Errorf("applicationRef %q requires Application for image inheritance", sch.Spec.ApplicationRef)
		}
		spec.Project = app.Spec.Project
		spec.Labels["sap.io/project"] = app.Spec.Project
		spec.Labels["sap.io/application"] = app.Name
		spec.Image = firstNonEmpty(app.Status.Image, app.Spec.Image)
		spec.Env = mapEnvVars(app.Spec.Env)
		spec.Secrets = mapSecretRefs(app.Spec.Secrets)
		if spec.Image == "" {
			return runtime.RuntimeSpec{}, fmt.Errorf("application %q has no image in spec or status", sch.Spec.ApplicationRef)
		}
		// Do not inherit HTTP command/args
	} else {
		return runtime.RuntimeSpec{}, fmt.Errorf("schedule must set spec.template.image, spec.functionRef, or spec.applicationRef")
	}

	if sch.Spec.JobTemplate != nil {
		jt := sch.Spec.JobTemplate
		spec.Job = runtime.JobSpec{
			TimeoutSeconds: jt.TimeoutSeconds,
			Parallelism:    jt.Parallelism,
			BackoffLimit:   jt.BackoffLimit,
		}
		if jt.Resources != nil {
			spec.Resources = runtime.ResourceRequirements{
				CPU:    jt.Resources.CPU,
				Memory: jt.Resources.Memory,
			}
		}
	} else {
		spec.Job = runtime.JobSpec{TimeoutSeconds: 3600, Parallelism: 1, BackoffLimit: 2}
	}

	return spec, nil
}
