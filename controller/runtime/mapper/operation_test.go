package mapper

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime"
)

func TestApplicationWorkerImagePrefersStatus(t *testing.T) {
	app := &sapv1alpha1.Application{
		Spec:   sapv1alpha1.ApplicationSpec{Image: "spec-image"},
		Status: sapv1alpha1.ApplicationStatus{Image: "status-image"},
	}
	if got := ApplicationWorkerImage(app); got != "status-image" {
		t.Fatalf("image=%q", got)
	}
}

func TestApplicationOperationConfigFilesFromAnnotation(t *testing.T) {
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{
				applicationConfigFilesAnnotation: `[{"configMap":"sap-app-ckbackup-config","key":"conf.yaml","mountPath":"/app/conf.yaml"}]`,
			},
		},
	}
	files := ApplicationOperationConfigFiles(app)
	if len(files) != 1 || files[0].ConfigMap != "sap-app-ckbackup-config" {
		t.Fatalf("files=%+v", files)
	}
}

func TestOperationToRuntimeSpecMapsAsyncOperation(t *testing.T) {
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup-backup-abc",
			Namespace: "sap-bill",
			Labels: map[string]string{
				"sap.io/project":     "bill",
				"sap.io/idempotency": "hash-001",
				"sap.io/runtime":     "async",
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
			ConfigFiles: []sapv1alpha1.AsyncOperationConfigFile{{
				ConfigMap: "sap-app-ckbackup-config",
				Key:       "conf.yaml",
				MountPath: "/app/conf.yaml",
			}},
			TimeoutSeconds: 1200,
			RetryLimit:     1,
		},
	}

	spec, err := OperationToRuntimeSpec(op)
	if err != nil {
		t.Fatalf("map operation: %v", err)
	}
	if spec.Runtime != runtime.RuntimeAsync {
		t.Fatalf("runtime=%q", spec.Runtime)
	}
	if spec.Image != "registry.local/ckbackup:worker" {
		t.Fatalf("image=%q", spec.Image)
	}
	if spec.Workflow.TemplateRef != sapv1alpha1.DefaultWorkflowTemplateRef {
		t.Fatalf("templateRef=%q", spec.Workflow.TemplateRef)
	}
	if spec.Workflow.ServiceAccountName != runtime.DefaultWorkflowServiceAccountName {
		t.Fatalf("serviceAccount=%q", spec.Workflow.ServiceAccountName)
	}
	if spec.Job.TimeoutSeconds != 1200 || spec.Workflow.RetryLimit != 1 {
		t.Fatalf("timeout=%d retry=%d", spec.Job.TimeoutSeconds, spec.Workflow.RetryLimit)
	}
	if spec.Labels["sap.io/runtime"] != "workflow" {
		t.Fatalf("runtime label=%q", spec.Labels["sap.io/runtime"])
	}
	if spec.Labels["sap.io/application"] != "ckbackup" {
		t.Fatalf("application label=%q", spec.Labels["sap.io/application"])
	}
	if spec.Labels["sap.io/idempotency"] != "hash-001" {
		t.Fatalf("idempotency label=%q", spec.Labels["sap.io/idempotency"])
	}
	if len(spec.Configs) != 1 || spec.Configs[0].MountPath != "/app/conf.yaml" {
		t.Fatalf("configs=%+v", spec.Configs)
	}
}

func TestOperationToRuntimeSpecRequiresImage(t *testing.T) {
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{Name: "op-1", Namespace: "sap-bill"},
		Spec:       sapv1alpha1.AsyncOperationSpec{Project: "bill"},
	}
	if _, err := OperationToRuntimeSpec(op); err == nil {
		t.Fatal("expected error for missing image")
	}
}

func TestOperationToRuntimeSpecFunctionOwner(t *testing.T) {
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{Name: "fn-op", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project: "myteam",
			Owner:   sapv1alpha1.AsyncOperationOwner{Kind: sapv1alpha1.KindFunction, Name: "worker"},
			Image:   "registry.local/fn:1",
		},
	}
	spec, err := OperationToRuntimeSpec(op)
	if err != nil {
		t.Fatalf("map operation: %v", err)
	}
	if spec.Labels["sap.io/function"] != "worker" {
		t.Fatalf("function label=%q", spec.Labels["sap.io/function"])
	}
	if spec.Labels["sap.io/application"] != "" {
		t.Fatalf("unexpected application label=%q", spec.Labels["sap.io/application"])
	}
}
