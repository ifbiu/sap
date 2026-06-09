package reconciler

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/gitops"
	sapruntime "github.com/candide/sap/controller/runtime"
	"github.com/candide/sap/controller/runtime/mapper"
	"github.com/candide/sap/controller/runtime/renderer"
)

const (
	scheduleRequeueInterval = 30 * time.Second
	scheduleFinalizer       = "sap.ifbiu.com/schedule"
)

// ScheduleReconciler watches Schedule CRs and renders CronJob manifests.
type ScheduleReconciler struct {
	client.Client
	GitOps *gitops.Client
	Scheme *runtime.Scheme
}

// Reconcile implements the Schedule control loop.
func (r *ScheduleReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("kind", "Schedule", "namespacedName", req.NamespacedName)

	var sch sapv1alpha1.Schedule
	if err := r.Get(ctx, req.NamespacedName, &sch); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	project := scheduleProject(&sch)
	if project == "" {
		err := fmt.Errorf("metadata.labels[sap.io/project] is required for Schedule")
		_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", err.Error(), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}

	if !sch.DeletionTimestamp.IsZero() {
		if r.GitOps != nil && r.GitOps.Enabled() {
			if _, err := r.GitOps.RemoveSchedule(ctx, project, sch.Spec.ApplicationRef, sch.Name, sch.Generation); err != nil {
				logger.Info("gitops remove on delete", "error", err.Error())
			}
		}
		if controllerutil.ContainsFinalizer(&sch, scheduleFinalizer) {
			controllerutil.RemoveFinalizer(&sch, scheduleFinalizer)
			if err := r.Update(ctx, &sch); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	if !controllerutil.ContainsFinalizer(&sch, scheduleFinalizer) {
		controllerutil.AddFinalizer(&sch, scheduleFinalizer)
		if err := r.Update(ctx, &sch); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	logger.Info("reconciling",
		"generation", sch.Generation,
		"cron", sch.Spec.Cron,
		"applicationRef", sch.Spec.ApplicationRef,
		"functionRef", sch.Spec.FunctionRef,
	)

	var app *sapv1alpha1.Application
	if sch.Spec.ApplicationRef != "" {
		var ref sapv1alpha1.Application
		if err := r.Get(ctx, client.ObjectKey{Name: sch.Spec.ApplicationRef, Namespace: sch.Namespace}, &ref); err != nil {
			msg := fmt.Sprintf("applicationRef %q not found: %v", sch.Spec.ApplicationRef, err)
			_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", msg, failedCondition(msg))
			return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
		}
		app = &ref
	}
	var fn *sapv1alpha1.Function
	if sch.Spec.FunctionRef != "" {
		var ref sapv1alpha1.Function
		if err := r.Get(ctx, client.ObjectKey{Name: sch.Spec.FunctionRef, Namespace: sch.Namespace}, &ref); err != nil {
			msg := fmt.Sprintf("functionRef %q not found: %v", sch.Spec.FunctionRef, err)
			_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", msg, failedCondition(msg))
			return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
		}
		fn = &ref
	}

	spec, err := mapper.ScheduleToRuntimeSpec(&sch, app, fn)
	if err != nil {
		logger.Error(err, "map schedule")
		_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", err.Error(), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}
	if spec.Project == "" {
		spec.Project = project
		spec.Labels["sap.io/project"] = project
	}
	spec.Labels["sap.io/schedule"] = sch.Name
	spec.Labels["sap.io/runtime"] = "cron"
	if sch.Spec.FunctionRef != "" {
		spec.Labels["sap.io/function"] = sch.Spec.FunctionRef
	}

	triggerType := scheduleTriggerType(sch.Spec)
	if triggerType != sapv1alpha1.ScheduleTriggerCron {
		spec.Labels["sap.io/runtime"] = "job"
		return r.reconcileFiniteSchedule(ctx, &sch, spec, project, triggerType)
	}
	if sch.Spec.FunctionRef != "" {
		return r.reconcileDirectCronSchedule(ctx, &sch, spec)
	}

	if r.GitOps == nil || !r.GitOps.Enabled() {
		logger.Info("reconcile", "generation", sch.Generation, "gitops", "disabled")
		return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
	}
	manifest, err := gitops.RenderCronJobManifest(spec, sch.Name, project, string(sch.UID), sch.Generation)
	if err != nil {
		logger.Error(err, "render cronjob manifest")
		_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", err.Error(), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}
	commit, err := r.GitOps.SyncSchedule(ctx, project, sch.Spec.ApplicationRef, sch.Name, sch.Namespace, sch.Generation, manifest)
	if err != nil {
		logger.Error(err, "gitops sync schedule")
		_ = r.patchScheduleStatus(ctx, &sch, "", "Failed", err.Error(), failedCondition(err.Error()))
		return ctrl.Result{}, err
	}
	if commit != "" {
		logger.Info("gitops commit", "commit", commit, "schedule", sch.Name)
	}

	lastTime, phase, msg := r.observeScheduleJobs(ctx, &sch)
	cond := scheduleCondition(phase, msg)
	_ = r.patchScheduleStatus(ctx, &sch, lastTime, phase, msg, cond)
	return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
}

func (r *ScheduleReconciler) reconcileDirectCronSchedule(ctx context.Context, sch *sapv1alpha1.Schedule, spec sapruntime.RuntimeSpec) (ctrl.Result, error) {
	cronRenderer := renderer.CronJobRenderer{}
	objects, err := cronRenderer.Render(spec)
	if err != nil {
		_ = r.patchScheduleStatus(ctx, sch, "", "Failed", err.Error(), failedCondition(err.Error()))
		return ctrl.Result{}, nil
	}
	if len(objects) == 0 {
		return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
	}
	desired := &objects[0]
	if r.Scheme != nil {
		if err := controllerutil.SetControllerReference(sch, desired, r.Scheme); err != nil {
			return ctrl.Result{}, err
		}
	}
	var existing unstructured.Unstructured
	existing.SetGroupVersionKind(desired.GroupVersionKind())
	err = r.Get(ctx, client.ObjectKey{Name: desired.GetName(), Namespace: desired.GetNamespace()}, &existing)
	if apierrors.IsNotFound(err) {
		if err := r.Create(ctx, desired); err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, err
		}
	} else if err != nil {
		return ctrl.Result{}, err
	} else {
		existing.SetLabels(desired.GetLabels())
		existing.SetAnnotations(desired.GetAnnotations())
		existing.Object["spec"] = desired.Object["spec"]
		if err := r.Update(ctx, &existing); err != nil {
			return ctrl.Result{}, err
		}
	}
	lastTime, phase, msg := r.observeScheduleJobs(ctx, sch)
	cond := scheduleCondition(phase, msg)
	_ = r.patchScheduleStatus(ctx, sch, lastTime, phase, msg, cond)
	return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
}

// SetupScheduleReconciler registers the reconciler with the manager.
func SetupScheduleReconciler(mgr ctrl.Manager) error {
	gitClient, err := gitops.NewClient()
	if err != nil {
		setupLog := log.Log.WithName("schedule-setup")
		setupLog.Error(err, "GitOps client init failed; Schedule reconcile will skip deploy writes")
		gitClient = &gitops.Client{}
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&sapv1alpha1.Schedule{}).
		Complete(&ScheduleReconciler{Client: mgr.GetClient(), GitOps: gitClient, Scheme: mgr.GetScheme()})
}

func scheduleProject(s *sapv1alpha1.Schedule) string {
	if s.Labels != nil && s.Labels["sap.io/project"] != "" {
		return s.Labels["sap.io/project"]
	}
	return strings.TrimPrefix(s.Namespace, "sap-")
}

func scheduleTriggerType(spec sapv1alpha1.ScheduleSpec) string {
	if spec.TriggerType != "" {
		return spec.TriggerType
	}
	if spec.RunAt != nil {
		return sapv1alpha1.ScheduleTriggerOnce
	}
	if len(spec.RunTimes) > 0 {
		return sapv1alpha1.ScheduleTriggerTimes
	}
	return sapv1alpha1.ScheduleTriggerCron
}

func (r *ScheduleReconciler) reconcileFiniteSchedule(ctx context.Context, sch *sapv1alpha1.Schedule, spec sapruntime.RuntimeSpec, project, triggerType string) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	if r.GitOps != nil && r.GitOps.Enabled() {
		if _, err := r.GitOps.RemoveSchedule(ctx, project, sch.Spec.ApplicationRef, sch.Name, sch.Generation); err != nil {
			logger.Info("gitops remove cron manifest for finite schedule", "error", err.Error())
		}
	}

	runTimes := finiteScheduleTimes(sch)
	if len(runTimes) == 0 {
		msg := "finite schedule has no run time"
		_ = r.patchScheduleStatus(ctx, sch, "", "Failed", msg, failedCondition(msg))
		return ctrl.Result{}, nil
	}

	now := time.Now()
	var next *metav1.Time
	for i := range runTimes {
		runTime := runTimes[i]
		if runTime.After(now) {
			if next == nil || runTime.Before(next) {
				t := runTime
				next = &t
			}
			continue
		}
		name := finiteJobName(sch.Name, runTime.Time)
		var existing batchv1.Job
		err := r.Get(ctx, client.ObjectKey{Name: name, Namespace: sch.Namespace}, &existing)
		if err == nil {
			continue
		}
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		job, err := r.buildFiniteJob(sch, spec, name, runTime.Time, triggerType)
		if err != nil {
			_ = r.patchScheduleStatus(ctx, sch, "", "Failed", err.Error(), failedCondition(err.Error()))
			return ctrl.Result{}, nil
		}
		if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, err
		}
	}

	lastTime, phase, msg := r.observeScheduleJobs(ctx, sch)
	if phase == "Unknown" && next != nil {
		msg = fmt.Sprintf("等待 %s 执行", next.Format(time.RFC3339))
	}
	cond := scheduleCondition(phase, msg)
	_ = r.patchScheduleStatus(ctx, sch, lastTime, phase, msg, cond)
	if next != nil {
		return ctrl.Result{RequeueAfter: boundedRequeue(next.Sub(now))}, nil
	}
	return ctrl.Result{RequeueAfter: scheduleRequeueInterval}, nil
}

func finiteScheduleTimes(sch *sapv1alpha1.Schedule) []metav1.Time {
	if scheduleTriggerType(sch.Spec) == sapv1alpha1.ScheduleTriggerOnce {
		if sch.Spec.RunAt == nil {
			return nil
		}
		return []metav1.Time{*sch.Spec.RunAt}
	}
	out := append([]metav1.Time(nil), sch.Spec.RunTimes...)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Before(&out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func boundedRequeue(d time.Duration) time.Duration {
	if d < time.Second {
		return time.Second
	}
	if d > scheduleRequeueInterval {
		return scheduleRequeueInterval
	}
	return d
}

func finiteJobName(scheduleName string, runTime time.Time) string {
	sum := sha1.Sum([]byte(runTime.UTC().Format(time.RFC3339Nano)))
	suffix := hex.EncodeToString(sum[:])[:10]
	base := scheduleName
	if len(base) > 52 {
		base = base[:52]
	}
	return fmt.Sprintf("%s-%s", strings.TrimRight(base, "-"), suffix)
}

func (r *ScheduleReconciler) buildFiniteJob(sch *sapv1alpha1.Schedule, spec sapruntime.RuntimeSpec, name string, runTime time.Time, triggerType string) (*batchv1.Job, error) {
	if spec.Image == "" {
		return nil, fmt.Errorf("image is required")
	}
	labels := copyStringMap(spec.Labels)
	labels["sap.io/schedule"] = sch.Name
	labels["sap.io/schedule-trigger"] = triggerType
	labels["sap.io/schedule-run"] = finiteJobName(sch.Name, runTime)
	annotations := copyStringMap(spec.Annotations)
	annotations["sap.io/schedule-time"] = runTime.UTC().Format(time.RFC3339)

	parallelism := defaultInt32(spec.Job.Parallelism, 1)
	backoffLimit := defaultInt32(spec.Job.BackoffLimit, 2)
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   sch.Namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: batchv1.JobSpec{
			Parallelism:  &parallelism,
			BackoffLimit: &backoffLimit,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					AutomountServiceAccountToken: boolPtr(false),
					RestartPolicy:                corev1.RestartPolicyNever,
					SecurityContext:              restrictedJobPodSecurityContext(),
					Containers: []corev1.Container{
						{
							Name:            "job",
							Image:           spec.Image,
							Command:         append([]string(nil), spec.Command...),
							Args:            append([]string(nil), spec.Args...),
							Env:             podEnvVars(spec.Env),
							EnvFrom:         podEnvFrom(spec.Secrets),
							Resources:       podResources(spec.Resources),
							SecurityContext: restrictedJobContainerSecurityContext(),
						},
					},
				},
			},
		},
	}
	if spec.Job.TimeoutSeconds > 0 {
		seconds := int64(spec.Job.TimeoutSeconds)
		job.Spec.ActiveDeadlineSeconds = &seconds
	}
	if r.Scheme != nil {
		if err := controllerutil.SetControllerReference(sch, job, r.Scheme); err != nil {
			return nil, err
		}
	}
	return job, nil
}

func restrictedJobPodSecurityContext() *corev1.PodSecurityContext {
	return &corev1.PodSecurityContext{
		SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
	}
}

func restrictedJobContainerSecurityContext() *corev1.SecurityContext {
	return &corev1.SecurityContext{
		Privileged:               boolPtr(false),
		AllowPrivilegeEscalation: boolPtr(false),
	}
}

func boolPtr(v bool) *bool {
	return &v
}

func podEnvVars(in []sapruntime.EnvVar) []corev1.EnvVar {
	if len(in) == 0 {
		return nil
	}
	out := make([]corev1.EnvVar, 0, len(in))
	for _, e := range in {
		item := corev1.EnvVar{Name: e.Name, Value: e.Value}
		if e.SecretRef != nil {
			item.ValueFrom = &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: e.SecretRef.Name},
					Key:                  secretKeyOrDefault(e.SecretRef.Key),
				},
			}
		}
		out = append(out, item)
	}
	return out
}

func podEnvFrom(in []sapruntime.SecretRef) []corev1.EnvFromSource {
	if len(in) == 0 {
		return nil
	}
	out := make([]corev1.EnvFromSource, 0, len(in))
	for _, s := range in {
		out = append(out, corev1.EnvFromSource{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: s.Name}}})
	}
	return out
}

func podResources(in sapruntime.ResourceRequirements) corev1.ResourceRequirements {
	reqCPU, reqMem, limCPU, limMem := "100m", "128Mi", "500m", "512Mi"
	if in.CPU != "" {
		reqCPU, limCPU = in.CPU, in.CPU
	}
	if in.Memory != "" {
		reqMem, limMem = in.Memory, in.Memory
	}
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(reqCPU),
			corev1.ResourceMemory: resource.MustParse(reqMem),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(limCPU),
			corev1.ResourceMemory: resource.MustParse(limMem),
		},
	}
}

func defaultInt32(value, fallback int32) int32 {
	if value > 0 {
		return value
	}
	return fallback
}

func secretKeyOrDefault(key string) string {
	if key == "" {
		return "value"
	}
	return key
}

func copyStringMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (r *ScheduleReconciler) observeScheduleJobs(ctx context.Context, sch *sapv1alpha1.Schedule) (lastTime, phase, message string) {
	var cj batchv1.CronJob
	if err := r.Get(ctx, client.ObjectKey{Name: sch.Name, Namespace: sch.Namespace}, &cj); err == nil {
		if cj.Status.LastScheduleTime != nil {
			lastTime = cj.Status.LastScheduleTime.Format(time.RFC3339)
		}
	}

	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(sch.Namespace), client.MatchingLabels{"sap.io/schedule": sch.Name}); err != nil {
		return lastTime, "Unknown", err.Error()
	}
	if len(jobs.Items) == 0 {
		return lastTime, "Unknown", "等待首次执行"
	}
	sortJobsByCreation(jobs.Items)
	j := jobs.Items[0]
	if j.Status.StartTime != nil {
		lastTime = j.Status.StartTime.Format(time.RFC3339)
	}
	if j.Status.Succeeded > 0 {
		return lastTime, "Succeeded", fmt.Sprintf("job %s completed", j.Name)
	}
	if j.Status.Failed > 0 {
		return lastTime, "Failed", fmt.Sprintf("job %s failed", j.Name)
	}
	if j.Status.Active > 0 {
		return lastTime, "Running", fmt.Sprintf("job %s running", j.Name)
	}
	return lastTime, "Unknown", fmt.Sprintf("job %s has no terminal status", j.Name)
}

func sortJobsByCreation(items []batchv1.Job) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].CreationTimestamp.After(items[i].CreationTimestamp.Time) {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

func (r *ScheduleReconciler) patchScheduleStatus(ctx context.Context, sch *sapv1alpha1.Schedule, lastTime, phase, message string, cond metav1.Condition) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Schedule{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(sch), latest); err != nil {
			return err
		}
		if lastTime != "" {
			latest.Status.LastScheduleTime = lastTime
		}
		if phase != "" {
			latest.Status.LastRunStatus = phase
		}
		latest.Status.LastRunMessage = message
		setScheduleCondition(latest, cond)
		return r.Status().Update(ctx, latest)
	})
}

func scheduleCondition(phase, message string) metav1.Condition {
	status := metav1.ConditionFalse
	reason := "Waiting"
	switch phase {
	case "Succeeded":
		status = metav1.ConditionTrue
		reason = "LastRunSucceeded"
	case "Failed":
		reason = "LastRunFailed"
	case "Running":
		reason = "LastRunRunning"
	default:
		reason = "LastRunUnknown"
	}
	return metav1.Condition{
		Type:               "Ready",
		Status:             status,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.Now(),
	}
}

func setScheduleCondition(s *sapv1alpha1.Schedule, cond metav1.Condition) {
	cond.ObservedGeneration = s.Generation
	for i, c := range s.Status.Conditions {
		if c.Type == cond.Type {
			if c.Status == cond.Status && c.Reason == cond.Reason && c.Message == cond.Message {
				return
			}
			s.Status.Conditions[i] = cond
			return
		}
	}
	s.Status.Conditions = append(s.Status.Conditions, cond)
}
