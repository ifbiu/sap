package reconciler

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapruntime "github.com/candide/sap/controller/runtime"
	"github.com/candide/sap/internal/buildsecrets"
	harborprovision "github.com/candide/sap/internal/harbor"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/tektoninstall"
)

const (
	projectFinalizer      = "sap.ifbiu.com/project"
	argoCDNamespace       = "argocd"
	defaultQuotaCPU       = "20"
	defaultQuotaMemory    = "40Gi"
	defaultQuotaPods      = int64(50)
	defaultQuotaFunctions = int64(20)
	defaultQuotaSchedules = int64(50)
	resourceQuotaName     = "sap-quota"
	workflowWorkerRole    = "sap-workflow-worker"
)

var appProjectGVK = schema.GroupVersionKind{
	Group:   "argoproj.io",
	Version: "v1alpha1",
	Kind:    "AppProject",
}

// ProjectReconciler provisions namespace, quota, and Argo AppProject for a Project CR.
type ProjectReconciler struct {
	client.Client
}

// Reconcile ensures project infrastructure exists.
func (r *ProjectReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("project", req.Name)

	var proj sapv1alpha1.Project
	if err := r.Get(ctx, req.NamespacedName, &proj); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	ns := k8s.ProjectNamespace(proj.Name)

	if !proj.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	if !controllerutil.ContainsFinalizer(&proj, projectFinalizer) {
		controllerutil.AddFinalizer(&proj, projectFinalizer)
		if err := r.Update(ctx, &proj); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	if proj.Status.Phase != "Active" {
		if err := r.patchStatus(ctx, &proj, "Pending", ns, nil); err != nil {
			return ctrl.Result{}, err
		}
	}

	if err := r.ensureNamespace(ctx, &proj, ns); err != nil {
		logger.Error(err, "ensure namespace")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := r.ensureResourceQuota(ctx, &proj, ns); err != nil {
		logger.Error(err, "ensure resource quota")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := r.ensureLimitRange(ctx, &proj, ns); err != nil {
		logger.Error(err, "ensure limit range")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := r.ensureAppProject(ctx, &proj, ns); err != nil {
		logger.Error(err, "ensure app project")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := r.ensureWorkflowWorkerRBAC(ctx, &proj, ns); err != nil {
		logger.Error(err, "ensure workflow worker rbac")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := tektoninstall.Install(ctx, r.Client, ns); err != nil {
		logger.Error(err, "ensure tekton pipeline")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := buildsecrets.Ensure(ctx, r.Client, ns); err != nil {
		logger.Error(err, "ensure build secrets")
		return r.fail(ctx, &proj, ns, err)
	}
	if err := harborprovision.EnsureProject(ctx, harborprovision.ConfigFromEnv(), proj.Name); err != nil {
		logger.Error(err, "ensure harbor project")
		return r.fail(ctx, &proj, ns, err)
	}

	logger.Info("project provisioned", "namespace", ns)
	if err := r.patchStatus(ctx, &proj, "Active", ns, nil); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *ProjectReconciler) ensureNamespace(ctx context.Context, proj *sapv1alpha1.Project, ns string) error {
	var existing corev1.Namespace
	err := r.Get(ctx, client.ObjectKey{Name: ns}, &existing)
	if err == nil {
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	n := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: ns,
			Labels: map[string]string{
				"sap.io/project":            proj.Name,
				"sap.io/managed-by":         "sap-controller-manager",
				"app.kubernetes.io/part-of": "sap",
			},
		},
	}
	return r.Create(ctx, n)
}

func (r *ProjectReconciler) ensureResourceQuota(ctx context.Context, proj *sapv1alpha1.Project, ns string) error {
	cpu, memory, maxPods, maxApps, maxFunctions, maxSchedules := quotaFromProject(proj)

	hard := corev1.ResourceList{
		corev1.ResourceRequestsCPU:                           resource.MustParse(cpu),
		corev1.ResourceRequestsMemory:                        resource.MustParse(memory),
		corev1.ResourcePods:                                  *resource.NewQuantity(maxPods, resource.DecimalSI),
		corev1.ResourceName("count/functions.sap.ifbiu.com"): *resource.NewQuantity(maxFunctions, resource.DecimalSI),
		corev1.ResourceName("count/schedules.sap.ifbiu.com"): *resource.NewQuantity(maxSchedules, resource.DecimalSI),
	}
	if maxApps > 0 {
		hard[corev1.ResourceName("count/applications.sap.ifbiu.com")] = *resource.NewQuantity(maxApps, resource.DecimalSI)
	}

	rq := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      resourceQuotaName,
			Namespace: ns,
			Labels: map[string]string{
				"sap.io/project": proj.Name,
			},
		},
		Spec: corev1.ResourceQuotaSpec{Hard: hard},
	}

	var existing corev1.ResourceQuota
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: resourceQuotaName}, &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, rq)
	}
	if err != nil {
		return err
	}
	existing.Spec.Hard = hard
	return r.Update(ctx, &existing)
}

func quotaFromProject(proj *sapv1alpha1.Project) (cpu, memory string, maxPods, maxApps, maxFunctions, maxSchedules int64) {
	cpu = defaultQuotaCPU
	memory = defaultQuotaMemory
	maxPods = defaultQuotaPods
	maxFunctions = defaultQuotaFunctions
	maxSchedules = defaultQuotaSchedules
	if proj.Spec.Quota != nil {
		if proj.Spec.Quota.CPU != "" {
			cpu = proj.Spec.Quota.CPU
		}
		if proj.Spec.Quota.Memory != "" {
			memory = proj.Spec.Quota.Memory
		}
		if proj.Spec.Quota.MaxApplications > 0 {
			maxApps = int64(proj.Spec.Quota.MaxApplications)
			maxPods = maxApps
		}
		if proj.Spec.Quota.MaxFunctions > 0 {
			maxFunctions = int64(proj.Spec.Quota.MaxFunctions)
		}
		if proj.Spec.Quota.MaxSchedules > 0 {
			maxSchedules = int64(proj.Spec.Quota.MaxSchedules)
		}
	}
	return cpu, memory, maxPods, maxApps, maxFunctions, maxSchedules
}

func (r *ProjectReconciler) ensureLimitRange(ctx context.Context, proj *sapv1alpha1.Project, ns string) error {
	lr := &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "sap-defaults",
			Namespace: ns,
			Labels:    map[string]string{"sap.io/project": proj.Name},
		},
		Spec: corev1.LimitRangeSpec{
			Limits: []corev1.LimitRangeItem{
				{
					Type: corev1.LimitTypeContainer,
					DefaultRequest: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("100m"),
						corev1.ResourceMemory: resource.MustParse("128Mi"),
					},
					Default: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("500m"),
						corev1.ResourceMemory: resource.MustParse("512Mi"),
					},
				},
			},
		},
	}
	var existing corev1.LimitRange
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: "sap-defaults"}, &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, lr)
	}
	if err != nil {
		return err
	}
	existing.Spec = lr.Spec
	return r.Update(ctx, &existing)
}

func (r *ProjectReconciler) ensureAppProject(ctx context.Context, proj *sapv1alpha1.Project, ns string) error {
	name := k8s.ProjectNamespace(proj.Name) // sap-myteam

	ap := &unstructured.Unstructured{}
	ap.SetGroupVersionKind(appProjectGVK)
	ap.SetName(name)
	ap.SetNamespace(argoCDNamespace)

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, ap, func() error {
		if err := unstructured.SetNestedField(ap.Object, fmt.Sprintf("SAP project %s", proj.Name), "spec", "description"); err != nil {
			return err
		}
		destinations := []interface{}{
			map[string]interface{}{
				"namespace": ns,
				"server":    "https://kubernetes.default.svc",
			},
		}
		if err := unstructured.SetNestedSlice(ap.Object, destinations, "spec", "destinations"); err != nil {
			return err
		}
		if err := unstructured.SetNestedSlice(ap.Object, []interface{}{"*"}, "spec", "sourceRepos"); err != nil {
			return err
		}
		nsWhitelist := []interface{}{
			map[string]interface{}{"group": "*", "kind": "*"},
		}
		if err := unstructured.SetNestedSlice(ap.Object, nsWhitelist, "spec", "namespaceResourceWhitelist"); err != nil {
			return err
		}
		labels := map[string]interface{}{
			"sap.io/project": proj.Name,
		}
		return unstructured.SetNestedMap(ap.Object, labels, "metadata", "labels")
	})
	return err
}

func (r *ProjectReconciler) ensureWorkflowWorkerRBAC(ctx context.Context, proj *sapv1alpha1.Project, ns string) error {
	labels := map[string]string{
		"sap.io/project":            proj.Name,
		"app.kubernetes.io/part-of": "sap",
	}
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sapruntime.DefaultWorkflowServiceAccountName,
			Namespace: ns,
			Labels:    labels,
		},
	}
	if err := r.createOrUpdateServiceAccount(ctx, sa); err != nil {
		return err
	}

	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      workflowWorkerRole,
			Namespace: ns,
			Labels:    labels,
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{""},
				Resources: []string{
					"configmaps",
					"secrets",
				},
				Verbs: []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{"argoproj.io"},
				Resources: []string{
					"workflowtaskresults",
				},
				Verbs: []string{"create", "patch"},
			},
		},
	}
	if err := r.createOrUpdateRole(ctx, role); err != nil {
		return err
	}

	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      workflowWorkerRole,
			Namespace: ns,
			Labels:    labels,
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     "Role",
			Name:     workflowWorkerRole,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      sapruntime.DefaultWorkflowServiceAccountName,
				Namespace: ns,
			},
		},
	}
	return r.createOrUpdateRoleBinding(ctx, binding)
}

func (r *ProjectReconciler) createOrUpdateServiceAccount(ctx context.Context, desired *corev1.ServiceAccount) error {
	var existing corev1.ServiceAccount
	err := r.Get(ctx, client.ObjectKeyFromObject(desired), &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Labels = mergeLabels(existing.Labels, desired.Labels)
	return r.Update(ctx, &existing)
}

func (r *ProjectReconciler) createOrUpdateRole(ctx context.Context, desired *rbacv1.Role) error {
	var existing rbacv1.Role
	err := r.Get(ctx, client.ObjectKeyFromObject(desired), &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Labels = mergeLabels(existing.Labels, desired.Labels)
	existing.Rules = desired.Rules
	return r.Update(ctx, &existing)
}

func (r *ProjectReconciler) createOrUpdateRoleBinding(ctx context.Context, desired *rbacv1.RoleBinding) error {
	var existing rbacv1.RoleBinding
	err := r.Get(ctx, client.ObjectKeyFromObject(desired), &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Labels = mergeLabels(existing.Labels, desired.Labels)
	existing.RoleRef = desired.RoleRef
	existing.Subjects = desired.Subjects
	return r.Update(ctx, &existing)
}

func mergeLabels(existing, desired map[string]string) map[string]string {
	if len(existing) == 0 && len(desired) == 0 {
		return nil
	}
	out := make(map[string]string, len(existing)+len(desired))
	for k, v := range existing {
		out[k] = v
	}
	for k, v := range desired {
		out[k] = v
	}
	return out
}

func (r *ProjectReconciler) fail(ctx context.Context, proj *sapv1alpha1.Project, ns string, err error) (ctrl.Result, error) {
	_ = r.patchStatus(ctx, proj, "Failed", ns, err)
	return ctrl.Result{RequeueAfter: 30 * time.Second}, err
}

func (r *ProjectReconciler) patchStatus(ctx context.Context, proj *sapv1alpha1.Project, phase, ns string, err error) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.Project{}
		if getErr := r.Get(ctx, client.ObjectKey{Name: proj.Name}, latest); getErr != nil {
			return getErr
		}
		cond := metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionFalse,
			Reason:             "Provisioning",
			Message:            "Project infrastructure is being provisioned",
			LastTransitionTime: metav1.Now(),
		}
		if phase == "Active" {
			cond.Status = metav1.ConditionTrue
			cond.Reason = "Provisioned"
			cond.Message = "Namespace, quota, AppProject, workflow worker RBAC, Tekton pipeline, and build secrets are ready"
		}
		if phase == "Failed" && err != nil {
			cond.Reason = "ProvisionFailed"
			cond.Message = err.Error()
		}
		cond.ObservedGeneration = latest.Generation
		if latest.Status.Phase == phase &&
			latest.Status.Namespace == ns &&
			projectConditionMatches(latest.Status.Conditions, cond) {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Namespace = ns
		setProjectCondition(latest, cond)
		return r.Status().Update(ctx, latest)
	})
}

func projectConditionMatches(conditions []metav1.Condition, desired metav1.Condition) bool {
	for _, cond := range conditions {
		if cond.Type != desired.Type {
			continue
		}
		return cond.Status == desired.Status &&
			cond.Reason == desired.Reason &&
			cond.Message == desired.Message &&
			cond.ObservedGeneration == desired.ObservedGeneration
	}
	return false
}

func setProjectCondition(proj *sapv1alpha1.Project, cond metav1.Condition) {
	cond.ObservedGeneration = proj.Generation
	for i, c := range proj.Status.Conditions {
		if c.Type == cond.Type {
			if c.Status == cond.Status && c.Reason == cond.Reason && c.Message == cond.Message {
				return
			}
			proj.Status.Conditions[i] = cond
			return
		}
	}
	proj.Status.Conditions = append(proj.Status.Conditions, cond)
}

// SetupProjectReconciler registers the Project reconciler.
func SetupProjectReconciler(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&sapv1alpha1.Project{}).
		Complete(&ProjectReconciler{Client: mgr.GetClient()})
}
