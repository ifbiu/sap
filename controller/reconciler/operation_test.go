package reconciler

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestOperationReconcilerCreatesWorkflowAndUpdatesStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixture()
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	if err := cl.Get(context.Background(), client.ObjectKey{Name: op.Name, Namespace: op.Namespace}, workflow); err != nil {
		t.Fatalf("get workflow: %v", err)
	}
	if workflow.GetLabels()["sap.io/runtime"] != "workflow" {
		t.Fatalf("workflow labels=%v", workflow.GetLabels())
	}
	if len(workflow.GetOwnerReferences()) != 1 || workflow.GetOwnerReferences()[0].Name != op.Name {
		t.Fatalf("ownerRefs=%v", workflow.GetOwnerReferences())
	}
	templateRef, ok, _ := unstructured.NestedString(workflow.Object, "spec", "workflowTemplateRef", "name")
	if !ok || templateRef != sapv1alpha1.DefaultWorkflowTemplateRef {
		t.Fatalf("templateRef=%q ok=%v", templateRef, ok)
	}
	clusterScope, ok, _ := unstructured.NestedBool(workflow.Object, "spec", "workflowTemplateRef", "clusterScope")
	if !ok || !clusterScope {
		t.Fatalf("clusterScope=%v ok=%v", clusterScope, ok)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseSubmitted {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if latest.Status.WorkflowName != op.Name {
		t.Fatalf("workflowName=%q", latest.Status.WorkflowName)
	}
}

func TestOperationReconcilerReusesExistingWorkflow(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixture()
	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	workflow.SetName(op.Name)
	workflow.SetNamespace(op.Namespace)
	workflow.SetLabels(map[string]string{
		"sap.io/project":   "bill",
		"sap.io/operation": op.Name,
		"sap.io/runtime":   "workflow",
	})
	workflow.Object["spec"] = map[string]interface{}{
		"workflowTemplateRef": map[string]interface{}{"name": sapv1alpha1.DefaultWorkflowTemplateRef},
	}
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.WorkflowName != op.Name || latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseSubmitted {
		t.Fatalf("status=%+v", latest.Status)
	}
	var existing unstructured.Unstructured
	existing.SetGroupVersionKind(workflowGVK)
	if err := cl.Get(context.Background(), client.ObjectKey{Name: op.Name, Namespace: op.Namespace}, &existing); err != nil {
		t.Fatalf("get existing workflow: %v", err)
	}
}

func TestOperationReconcilerRenderFailureMarksError(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixture()
	op.Spec.WorkflowTemplateRef = "custom-template"
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseError {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if !strings.Contains(latest.Status.Message, "unsupported workflowTemplateRef") {
		t.Fatalf("message=%q", latest.Status.Message)
	}
}

func TestOperationReconcilerRejectsWorkflowNameConflict(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixture()
	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	workflow.SetName(op.Name)
	workflow.SetNamespace(op.Namespace)
	workflow.SetLabels(map[string]string{
		"sap.io/project":   "other",
		"sap.io/operation": "other-operation",
		"sap.io/runtime":   "workflow",
	})
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseError {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if !strings.Contains(latest.Status.Message, "already exists") {
		t.Fatalf("message=%q", latest.Status.Message)
	}
}

func TestOperationReconcilerSyncsWorkflowRunningStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixtureWithStatus(sapv1alpha1.AsyncOperationPhaseSubmitted)
	workflow := workflowFixture(op, "Running", "workflow is running", "2026-05-26T14:00:00Z", "")
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseRunning {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if latest.Status.StartedAt == nil || latest.Status.StartedAt.UTC().Format(time.RFC3339) != "2026-05-26T14:00:00Z" {
		t.Fatalf("startedAt=%v", latest.Status.StartedAt)
	}
	if latest.Status.BusinessStatus != "business-processing" {
		t.Fatalf("businessStatus should be preserved, got %q", latest.Status.BusinessStatus)
	}
}

func TestOperationReconcilerSyncsWorkflowSucceededStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixtureWithStatus(sapv1alpha1.AsyncOperationPhaseRunning)
	workflow := workflowFixture(op, "Succeeded", "workflow completed", "2026-05-26T14:00:00Z", "2026-05-26T14:20:00Z")
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseSucceeded {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if latest.Status.FinishedAt == nil || latest.Status.FinishedAt.UTC().Format(time.RFC3339) != "2026-05-26T14:20:00Z" {
		t.Fatalf("finishedAt=%v", latest.Status.FinishedAt)
	}
	if !operationHasCondition(latest, "Ready", metav1.ConditionTrue, "WorkflowSucceeded") {
		t.Fatalf("conditions=%+v", latest.Status.Conditions)
	}
}

func TestOperationReconcilerSyncsWorkflowFailedStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixtureWithStatus(sapv1alpha1.AsyncOperationPhaseRunning)
	workflow := workflowFixture(op, "Failed", "container exited with code 1", "2026-05-26T14:00:00Z", "2026-05-26T14:05:00Z")
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseFailed {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if latest.Status.Message != "container exited with code 1" {
		t.Fatalf("message=%q", latest.Status.Message)
	}
}

func TestOperationReconcilerSyncsWorkflowErrorStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixtureWithStatus(sapv1alpha1.AsyncOperationPhaseRunning)
	workflow := workflowFixture(op, "Error", "pod was deleted", "2026-05-26T14:00:00Z", "2026-05-26T14:05:00Z")
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseError {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
}

func TestOperationReconcilerSyncsWorkflowTimeoutStatus(t *testing.T) {
	scheme := operationTestScheme(t)
	op := operationFixtureWithStatus(sapv1alpha1.AsyncOperationPhaseRunning)
	workflow := workflowFixture(op, "Failed", "workflow active deadline exceeded", "2026-05-26T14:00:00Z", "2026-05-26T16:00:00Z")
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(op, workflow).
		WithStatusSubresource(&sapv1alpha1.AsyncOperation{}).
		Build()
	r := &OperationReconciler{Client: cl, Scheme: scheme}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(op)}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var latest sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(op), &latest); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	if latest.Status.Phase != sapv1alpha1.AsyncOperationPhaseTimeout {
		t.Fatalf("phase=%q", latest.Status.Phase)
	}
	if !operationHasCondition(latest, "Ready", metav1.ConditionFalse, "WorkflowTimeout") {
		t.Fatalf("conditions=%+v", latest.Status.Conditions)
	}
}

func operationTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatalf("client-go scheme: %v", err)
	}
	if err := sapv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("sap scheme: %v", err)
	}
	return scheme
}

func operationFixture() *sapv1alpha1.AsyncOperation {
	return &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup-backup-abc",
			Namespace: "sap-bill",
			Labels: map[string]string{
				"sap.io/project":        "bill",
				"sap.io/application":    "ckbackup",
				"sap.io/operation":      "ckbackup-backup-abc",
				"sap.io/operation-type": "clickhouse-backup",
				"sap.io/runtime":        "async",
			},
		},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project:             "bill",
			Owner:               sapv1alpha1.AsyncOperationOwner{Kind: sapv1alpha1.KindApplication, Name: "ckbackup"},
			OperationType:       "clickhouse-backup",
			IdempotencyKey:      "request-001",
			WorkflowTemplateRef: sapv1alpha1.DefaultWorkflowTemplateRef,
			Image:               "registry.local/ckbackup:worker",
			Command:             []string{"/ckbackup"},
			Args:                []string{"backup", "--task-id", "42"},
			TimeoutSeconds:      1200,
			RetryLimit:          1,
		},
	}
}

func operationFixtureWithStatus(phase string) *sapv1alpha1.AsyncOperation {
	op := operationFixture()
	op.Status.Phase = phase
	op.Status.WorkflowName = op.Name
	op.Status.BusinessStatus = "business-processing"
	return op
}

func workflowFixture(op *sapv1alpha1.AsyncOperation, phase, message, startedAt, finishedAt string) *unstructured.Unstructured {
	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	workflow.SetName(op.Name)
	workflow.SetNamespace(op.Namespace)
	workflow.SetLabels(map[string]string{
		"sap.io/project":   op.Spec.Project,
		"sap.io/operation": op.Name,
		"sap.io/runtime":   "workflow",
	})
	status := map[string]interface{}{
		"phase":   phase,
		"message": message,
	}
	if startedAt != "" {
		status["startedAt"] = startedAt
	}
	if finishedAt != "" {
		status["finishedAt"] = finishedAt
	}
	workflow.Object["status"] = status
	return workflow
}

func operationHasCondition(op sapv1alpha1.AsyncOperation, condType string, status metav1.ConditionStatus, reason string) bool {
	for _, cond := range op.Status.Conditions {
		if cond.Type == condType && cond.Status == status && cond.Reason == reason {
			return true
		}
	}
	return false
}
