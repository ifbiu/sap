package reconciler

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapruntime "github.com/candide/sap/controller/runtime"
	"github.com/candide/sap/internal/k8s"
)

func TestProjectResourceQuotaIncludesFunctionLimits(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	r := &ProjectReconciler{Client: cl}
	proj := &sapv1alpha1.Project{
		Spec: sapv1alpha1.ProjectSpec{
			Quota: &sapv1alpha1.ProjectQuota{
				MaxFunctions: 7,
				MaxSchedules: 9,
			},
		},
	}

	if err := r.ensureResourceQuota(context.Background(), proj, "sap-myteam"); err != nil {
		t.Fatal(err)
	}

	var rq corev1.ResourceQuota
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-myteam", Name: resourceQuotaName}, &rq); err != nil {
		t.Fatal(err)
	}
	functions := rq.Spec.Hard[corev1.ResourceName("count/functions.sap.ifbiu.com")]
	if got := functions.Value(); got != 7 {
		t.Fatalf("function quota=%d", got)
	}
	schedules := rq.Spec.Hard[corev1.ResourceName("count/schedules.sap.ifbiu.com")]
	if got := schedules.Value(); got != 9 {
		t.Fatalf("schedule quota=%d", got)
	}
}

func TestProjectEnsuresWorkflowWorkerRBAC(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	r := &ProjectReconciler{Client: cl}
	proj := &sapv1alpha1.Project{}
	proj.Name = "bill"

	if err := r.ensureWorkflowWorkerRBAC(context.Background(), proj, "sap-bill"); err != nil {
		t.Fatal(err)
	}

	var sa corev1.ServiceAccount
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: sapruntime.DefaultWorkflowServiceAccountName}, &sa); err != nil {
		t.Fatalf("get serviceaccount: %v", err)
	}
	if sa.Labels["sap.io/project"] != "bill" {
		t.Fatalf("serviceaccount labels=%v", sa.Labels)
	}

	var role rbacv1.Role
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: workflowWorkerRole}, &role); err != nil {
		t.Fatalf("get role: %v", err)
	}
	if len(role.Rules) != 2 {
		t.Fatalf("rules=%v", role.Rules)
	}
	if !hasPolicyRule(role.Rules, "", "configmaps", "get") || !hasPolicyRule(role.Rules, "", "secrets", "watch") {
		t.Fatalf("missing config/secret read rule: %v", role.Rules)
	}
	if !hasPolicyRule(role.Rules, "argoproj.io", "workflowtaskresults", "create") || !hasPolicyRule(role.Rules, "argoproj.io", "workflowtaskresults", "patch") {
		t.Fatalf("missing workflowtaskresults rule: %v", role.Rules)
	}
	if hasPolicyRule(role.Rules, "", "pods", "create") || hasPolicyRule(role.Rules, "*", "*", "*") {
		t.Fatalf("worker role should not grant broad pod or wildcard permissions: %v", role.Rules)
	}

	var binding rbacv1.RoleBinding
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: workflowWorkerRole}, &binding); err != nil {
		t.Fatalf("get rolebinding: %v", err)
	}
	if binding.RoleRef.Kind != "Role" || binding.RoleRef.Name != workflowWorkerRole {
		t.Fatalf("roleRef=%+v", binding.RoleRef)
	}
	if len(binding.Subjects) != 1 ||
		binding.Subjects[0].Kind != "ServiceAccount" ||
		binding.Subjects[0].Name != sapruntime.DefaultWorkflowServiceAccountName ||
		binding.Subjects[0].Namespace != "sap-bill" {
		t.Fatalf("subjects=%+v", binding.Subjects)
	}
}

func hasPolicyRule(rules []rbacv1.PolicyRule, apiGroup, resourceName, verbName string) bool {
	for _, rule := range rules {
		if !containsString(rule.APIGroups, apiGroup) {
			continue
		}
		if !containsString(rule.Resources, resourceName) {
			continue
		}
		if !containsString(rule.Verbs, verbName) {
			continue
		}
		return true
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
