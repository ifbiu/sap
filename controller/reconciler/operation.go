package reconciler

import (
	"context"
	"fmt"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime/mapper"
	"github.com/candide/sap/controller/runtime/renderer"
)

const operationRequeueInterval = 15 * time.Second

var workflowGVK = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Workflow"}

// OperationReconciler watches AsyncOperation CRs and submits Argo Workflows.
type OperationReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// Reconcile implements AsyncOperation -> Workflow submission.
func (r *OperationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("kind", "AsyncOperation", "namespacedName", req.NamespacedName)

	var op sapv1alpha1.AsyncOperation
	if err := r.Get(ctx, req.NamespacedName, &op); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	if !op.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	phase := operationStatusPhase(&op)
	if operationPhaseTerminal(phase) {
		return ctrl.Result{}, nil
	}
	if phase != sapv1alpha1.AsyncOperationPhasePending {
		return r.syncWorkflowStatus(ctx, &op)
	}

	spec, err := mapper.OperationToRuntimeSpec(&op)
	if err != nil {
		logger.Error(err, "map operation")
		_ = r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseError, "", err.Error(), operationCondition("Submitted", metav1.ConditionFalse, "RenderFailed", err.Error()))
		return ctrl.Result{}, nil
	}
	objects, err := (&renderer.WorkflowRenderer{}).Render(spec)
	if err != nil {
		logger.Error(err, "render workflow")
		_ = r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseError, "", err.Error(), operationCondition("Submitted", metav1.ConditionFalse, "RenderFailed", err.Error()))
		return ctrl.Result{}, nil
	}
	if len(objects) == 0 {
		msg := "workflow renderer returned no objects"
		_ = r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseError, "", msg, operationCondition("Submitted", metav1.ConditionFalse, "RenderFailed", msg))
		return ctrl.Result{}, nil
	}

	workflow := &objects[0]
	workflow.SetGroupVersionKind(workflowGVK)
	if r.Scheme != nil {
		if err := controllerutil.SetControllerReference(&op, workflow, r.Scheme); err != nil {
			return ctrl.Result{}, err
		}
	}

	var existing unstructured.Unstructured
	existing.SetGroupVersionKind(workflowGVK)
	err = r.Get(ctx, client.ObjectKey{Name: workflow.GetName(), Namespace: workflow.GetNamespace()}, &existing)
	switch {
	case apierrors.IsNotFound(err):
		if err := r.Create(ctx, workflow); err != nil {
			if !apierrors.IsAlreadyExists(err) {
				_ = r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseError, "", err.Error(), operationCondition("Submitted", metav1.ConditionFalse, "CreateFailed", err.Error()))
				return ctrl.Result{}, err
			}
		}
	case err != nil:
		return ctrl.Result{}, err
	default:
		if !workflowBelongsToOperation(&existing, &op) {
			msg := fmt.Sprintf("Workflow %s already exists but is not owned by operation %s", existing.GetName(), op.Name)
			_ = r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseError, "", msg, operationCondition("Submitted", metav1.ConditionFalse, "WorkflowNameConflict", msg))
			return ctrl.Result{}, nil
		}
		workflow = &existing
	}

	msg := fmt.Sprintf("Workflow %s submitted", workflow.GetName())
	if err := r.patchOperationStatus(ctx, &op, sapv1alpha1.AsyncOperationPhaseSubmitted, workflow.GetName(), msg, operationCondition("Submitted", metav1.ConditionTrue, "WorkflowSubmitted", msg)); err != nil {
		return ctrl.Result{}, err
	}
	logger.Info("workflow submitted", "workflow", workflow.GetName(), "namespace", workflow.GetNamespace())
	return ctrl.Result{RequeueAfter: operationRequeueInterval}, nil
}

func (r *OperationReconciler) syncWorkflowStatus(ctx context.Context, op *sapv1alpha1.AsyncOperation) (ctrl.Result, error) {
	workflowName := op.Status.WorkflowName
	if workflowName == "" {
		workflowName = op.Name
	}
	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	err := r.Get(ctx, client.ObjectKey{Name: workflowName, Namespace: op.Namespace}, workflow)
	if apierrors.IsNotFound(err) {
		msg := fmt.Sprintf("Workflow %s not found", workflowName)
		_ = r.patchOperationWorkflowStatus(ctx, op, workflowStatusUpdate{
			Phase:       sapv1alpha1.AsyncOperationPhaseError,
			Workflow:    workflowName,
			Message:     msg,
			Condition:   operationCondition("Ready", metav1.ConditionFalse, "WorkflowNotFound", msg),
			SubmittedOK: false,
		})
		return ctrl.Result{}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if !workflowBelongsToOperation(workflow, op) {
		msg := fmt.Sprintf("Workflow %s exists but is not owned by operation %s", workflowName, op.Name)
		_ = r.patchOperationWorkflowStatus(ctx, op, workflowStatusUpdate{
			Phase:       sapv1alpha1.AsyncOperationPhaseError,
			Workflow:    workflowName,
			Message:     msg,
			Condition:   operationCondition("Ready", metav1.ConditionFalse, "WorkflowNameConflict", msg),
			SubmittedOK: false,
		})
		return ctrl.Result{}, nil
	}

	state := workflowState(workflow)
	update := workflowStatusToOperationUpdate(workflowName, state)
	if err := r.patchOperationWorkflowStatus(ctx, op, update); err != nil {
		return ctrl.Result{}, err
	}
	if operationPhaseTerminal(update.Phase) {
		return ctrl.Result{}, nil
	}
	return ctrl.Result{RequeueAfter: operationRequeueInterval}, nil
}

func operationStatusPhase(op *sapv1alpha1.AsyncOperation) string {
	if op == nil || op.Status.Phase == "" {
		return sapv1alpha1.AsyncOperationPhasePending
	}
	return op.Status.Phase
}

func operationPhaseTerminal(phase string) bool {
	switch phase {
	case sapv1alpha1.AsyncOperationPhaseSucceeded,
		sapv1alpha1.AsyncOperationPhaseFailed,
		sapv1alpha1.AsyncOperationPhaseError,
		sapv1alpha1.AsyncOperationPhaseTimeout,
		sapv1alpha1.AsyncOperationPhaseCanceled:
		return true
	default:
		return false
	}
}

func workflowBelongsToOperation(workflow *unstructured.Unstructured, op *sapv1alpha1.AsyncOperation) bool {
	if workflow == nil || op == nil {
		return false
	}
	labels := workflow.GetLabels()
	return labels["sap.io/project"] == op.Spec.Project &&
		labels["sap.io/operation"] == op.Name &&
		labels["sap.io/runtime"] == "workflow"
}

func (r *OperationReconciler) patchOperationStatus(ctx context.Context, op *sapv1alpha1.AsyncOperation, phase, workflowName, message string, cond metav1.Condition) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.AsyncOperation{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(op), latest); err != nil {
			return err
		}
		if phase != "" {
			latest.Status.Phase = phase
		}
		if workflowName != "" {
			latest.Status.WorkflowName = workflowName
		}
		latest.Status.Message = message
		setOperationCondition(latest, cond)
		return r.Status().Update(ctx, latest)
	})
}

type workflowStatusUpdate struct {
	Phase       string
	Workflow    string
	Message     string
	StartedAt   *metav1.Time
	FinishedAt  *metav1.Time
	Condition   metav1.Condition
	SubmittedOK bool
}

func (r *OperationReconciler) patchOperationWorkflowStatus(ctx context.Context, op *sapv1alpha1.AsyncOperation, update workflowStatusUpdate) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		latest := &sapv1alpha1.AsyncOperation{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(op), latest); err != nil {
			return err
		}
		if update.Phase != "" {
			latest.Status.Phase = update.Phase
		}
		if update.Workflow != "" {
			latest.Status.WorkflowName = update.Workflow
		}
		latest.Status.Message = update.Message
		if update.StartedAt != nil {
			latest.Status.StartedAt = update.StartedAt
		}
		if update.FinishedAt != nil {
			latest.Status.FinishedAt = update.FinishedAt
		}
		if update.SubmittedOK {
			setOperationCondition(latest, operationCondition("Submitted", metav1.ConditionTrue, "WorkflowSubmitted", fmt.Sprintf("Workflow %s submitted", update.Workflow)))
		}
		setOperationCondition(latest, update.Condition)
		return r.Status().Update(ctx, latest)
	})
}

type workflowStatusState struct {
	Phase      string
	Message    string
	StartedAt  *metav1.Time
	FinishedAt *metav1.Time
}

func workflowState(workflow *unstructured.Unstructured) workflowStatusState {
	phase, _, _ := unstructured.NestedString(workflow.Object, "status", "phase")
	message, _, _ := unstructured.NestedString(workflow.Object, "status", "message")
	if strings.TrimSpace(message) == "" {
		message = workflowConditionMessage(workflow)
	}
	startedAt := workflowTime(workflow, "startedAt")
	finishedAt := workflowTime(workflow, "finishedAt")
	return workflowStatusState{
		Phase:      strings.TrimSpace(phase),
		Message:    strings.TrimSpace(message),
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
	}
}

func workflowConditionMessage(workflow *unstructured.Unstructured) string {
	conditions, ok, _ := unstructured.NestedSlice(workflow.Object, "status", "conditions")
	if !ok {
		return ""
	}
	for i := len(conditions) - 1; i >= 0; i-- {
		condition, ok := conditions[i].(map[string]interface{})
		if !ok {
			continue
		}
		if msg, ok := condition["message"].(string); ok && strings.TrimSpace(msg) != "" {
			return msg
		}
	}
	return ""
}

func workflowTime(workflow *unstructured.Unstructured, field string) *metav1.Time {
	value, ok, _ := unstructured.NestedString(workflow.Object, "status", field)
	if !ok || strings.TrimSpace(value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return &metav1.Time{Time: parsed}
}

func workflowStatusToOperationUpdate(workflowName string, state workflowStatusState) workflowStatusUpdate {
	phase, conditionStatus, reason := mapWorkflowPhase(state.Phase, state.Message)
	message := state.Message
	if message == "" {
		message = fmt.Sprintf("Workflow %s is %s", workflowName, state.Phase)
	}
	return workflowStatusUpdate{
		Phase:       phase,
		Workflow:    workflowName,
		Message:     message,
		StartedAt:   state.StartedAt,
		FinishedAt:  state.FinishedAt,
		Condition:   operationCondition("Ready", conditionStatus, reason, message),
		SubmittedOK: true,
	}
}

func mapWorkflowPhase(phase, message string) (string, metav1.ConditionStatus, string) {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "running":
		return sapv1alpha1.AsyncOperationPhaseRunning, metav1.ConditionFalse, "WorkflowRunning"
	case "succeeded":
		return sapv1alpha1.AsyncOperationPhaseSucceeded, metav1.ConditionTrue, "WorkflowSucceeded"
	case "failed":
		if workflowMessageLooksTimeout(message) {
			return sapv1alpha1.AsyncOperationPhaseTimeout, metav1.ConditionFalse, "WorkflowTimeout"
		}
		return sapv1alpha1.AsyncOperationPhaseFailed, metav1.ConditionFalse, "WorkflowFailed"
	case "error":
		if workflowMessageLooksTimeout(message) {
			return sapv1alpha1.AsyncOperationPhaseTimeout, metav1.ConditionFalse, "WorkflowTimeout"
		}
		return sapv1alpha1.AsyncOperationPhaseError, metav1.ConditionFalse, "WorkflowError"
	default:
		return sapv1alpha1.AsyncOperationPhaseSubmitted, metav1.ConditionFalse, "WorkflowSubmitted"
	}
}

func workflowMessageLooksTimeout(message string) bool {
	msg := strings.ToLower(message)
	return strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "timed out") ||
		strings.Contains(msg, "deadline") ||
		strings.Contains(msg, "active deadline")
}

func operationCondition(condType string, status metav1.ConditionStatus, reason, message string) metav1.Condition {
	return metav1.Condition{
		Type:               condType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.Now(),
	}
}

func setOperationCondition(op *sapv1alpha1.AsyncOperation, cond metav1.Condition) {
	cond.ObservedGeneration = op.Generation
	for i, c := range op.Status.Conditions {
		if c.Type == cond.Type {
			if c.Status == cond.Status && c.Reason == cond.Reason && c.Message == cond.Message {
				return
			}
			op.Status.Conditions[i] = cond
			return
		}
	}
	op.Status.Conditions = append(op.Status.Conditions, cond)
}

// SetupOperationReconciler registers the AsyncOperation reconciler.
func SetupOperationReconciler(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&sapv1alpha1.AsyncOperation{}).
		Complete(&OperationReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()})
}
