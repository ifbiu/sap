package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
)

func TestCreateApplicationEnsuresArgoApplication(t *testing.T) {
	scheme := k8s.Scheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/applications", api.CreateApplication)

	body := `{
		"name": "ckbackup",
		"source": {
			"gitUrl": "http://gitlab.candide.local/bill/ckbackup.git",
			"branch": "master"
		},
		"port": 8080
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/applications", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	argo := &unstructured.Unstructured{}
	argo.SetAPIVersion("argoproj.io/v1alpha1")
	argo.SetKind("Application")
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: k8s.ArgoCDNamespace, Name: "sap-bill-ckbackup"}, argo); err != nil {
		t.Fatalf("get argo application: %v", err)
	}
	if got := argo.GetLabels()["sap.io/project"]; got != "bill" {
		t.Fatalf("sap.io/project label=%q", got)
	}
	if _, ok := argo.GetLabels()["sap.io/function"]; ok {
		t.Fatalf("plain application should not get sap.io/function label")
	}
	if got, _, _ := unstructured.NestedString(argo.Object, "spec", "project"); got != "sap-bill" {
		t.Fatalf("spec.project=%q", got)
	}
	if got, _, _ := unstructured.NestedString(argo.Object, "spec", "source", "path"); got != "projects/bill/apps/ckbackup" {
		t.Fatalf("spec.source.path=%q", got)
	}
	if got, _, _ := unstructured.NestedString(argo.Object, "spec", "destination", "namespace"); got != "sap-bill" {
		t.Fatalf("spec.destination.namespace=%q", got)
	}
}

func TestCreateOperationCreatesAsyncOperation(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Labels: map[string]string{
				"sap.io/project":     "bill",
				"sap.io/application": "ckbackup",
			},
		},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "bill",
			Runtime: "http",
			Source:  sapv1alpha1.ApplicationSource{GitURL: "http://gitlab.candide.local/bill/ckbackup.git"},
			Port:    8080,
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)
	r.Get("/api/v1/projects/{project}/operations", api.ListOperations)
	r.Get("/api/v1/projects/{project}/operations/{operation}", api.GetOperation)

	body := `{
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"image": "registry.local/ckbackup:worker",
		"command": ["/ckbackup"],
		"args": ["backup", "--table", "events"],
		"timeoutSeconds": 1200
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	expectedName := operationResourceName("ckbackup", "clickhouse-backup", "request-001")
	var op sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: expectedName}, &op); err != nil {
		t.Fatalf("get asyncoperation: %v", err)
	}
	if got := op.Spec.WorkflowTemplateRef; got != sapv1alpha1.DefaultWorkflowTemplateRef {
		t.Fatalf("workflowTemplateRef=%q", got)
	}
	if got := op.Spec.TimeoutSeconds; got != int32(1200) {
		t.Fatalf("timeoutSeconds=%d", got)
	}
	if got := op.Spec.Owner.Kind; got != sapv1alpha1.KindApplication {
		t.Fatalf("owner.kind=%q", got)
	}
	if got := op.Labels["sap.io/runtime"]; got != "async" {
		t.Fatalf("runtime label=%q", got)
	}
	if got := op.Labels["sap.io/idempotency"]; got == "" {
		t.Fatal("expected idempotency label")
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects/bill/operations/"+expectedName, nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), `"phase":"Pending"`) {
		t.Fatalf("get body missing pending phase: %s", getRec.Body.String())
	}

	foreign := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "foreign-op",
			Namespace: "sap-bill",
			Labels:    map[string]string{"sap.io/project": "other"},
		},
		Spec: sapv1alpha1.AsyncOperationSpec{Project: "other"},
	}
	if err := cl.Create(context.Background(), foreign); err != nil {
		t.Fatalf("create foreign op: %v", err)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects/bill/operations", nil)
	listRec := httptest.NewRecorder()
	r.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var list []map[string]any
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0]["name"] != expectedName {
		t.Fatalf("list=%v", list)
	}
}

func TestCreateOperationInfersImageFromApplicationStatus(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Labels:    map[string]string{"sap.io/project": "bill"},
			Annotations: map[string]string{
				"sap.io/config-files": `[{"configMap":"sap-app-ckbackup-config","key":"conf.yaml","mountPath":"/app/conf.yaml"}]`,
			},
		},
		Spec: sapv1alpha1.ApplicationSpec{Project: "bill"},
		Status: sapv1alpha1.ApplicationStatus{
			Image: "harbor.candide.local/sap-bill/ckbackup@sha256:abc",
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	body := `{
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "infer-image-001",
		"command": ["./gops-ckbackup"],
		"args": ["backup", "--task-id", "2026-05-27_0001"]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	expectedName := operationResourceName("ckbackup", "clickhouse-backup", "infer-image-001")
	var op sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: expectedName}, &op); err != nil {
		t.Fatalf("get asyncoperation: %v", err)
	}
	if op.Spec.Image != "harbor.candide.local/sap-bill/ckbackup@sha256:abc" {
		t.Fatalf("image=%q", op.Spec.Image)
	}
	if len(op.Spec.ConfigFiles) != 1 || op.Spec.ConfigFiles[0].ConfigMap != "sap-app-ckbackup-config" {
		t.Fatalf("configFiles=%+v", op.Spec.ConfigFiles)
	}
}

func TestCreateOperationIdempotentHitReturnsExistingOperation(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Labels:    map[string]string{"sap.io/project": "bill"},
		},
		Spec: sapv1alpha1.ApplicationSpec{Project: "bill"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	bodyA := `{
		"name": "first-operation",
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"image": "registry.local/ckbackup:worker"
	}`
	firstReq := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(bodyA))
	firstRec := httptest.NewRecorder()
	r.ServeHTTP(firstRec, firstReq)
	if firstRec.Code != http.StatusCreated {
		t.Fatalf("first status=%d body=%s", firstRec.Code, firstRec.Body.String())
	}

	var created sapv1alpha1.AsyncOperation
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: "first-operation"}, &created); err != nil {
		t.Fatalf("get operation: %v", err)
	}
	created.Status.Phase = sapv1alpha1.AsyncOperationPhaseRunning
	if err := cl.Update(context.Background(), &created); err != nil {
		t.Fatalf("update operation phase: %v", err)
	}

	bodyB := `{
		"name": "second-operation",
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"image": "registry.local/ckbackup:new-worker"
	}`
	secondReq := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(bodyB))
	secondRec := httptest.NewRecorder()
	r.ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusOK {
		t.Fatalf("second status=%d body=%s", secondRec.Code, secondRec.Body.String())
	}
	if !strings.Contains(secondRec.Body.String(), `"name":"first-operation"`) {
		t.Fatalf("expected existing operation response, body=%s", secondRec.Body.String())
	}

	var list sapv1alpha1.AsyncOperationList
	if err := cl.List(context.Background(), &list, client.InNamespace("sap-bill")); err != nil {
		t.Fatalf("list operations: %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("expected one operation, got %d", len(list.Items))
	}
}

func TestCreateOperationIdempotentFailedOperationReturnsConflict(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Labels:    map[string]string{"sap.io/project": "bill"},
		},
		Spec: sapv1alpha1.ApplicationSpec{Project: "bill"},
	}
	failed := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "failed-operation",
			Namespace: "sap-bill",
		},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project:        "bill",
			Owner:          sapv1alpha1.AsyncOperationOwner{Kind: sapv1alpha1.KindApplication, Name: "ckbackup"},
			OperationType:  "clickhouse-backup",
			IdempotencyKey: "request-001",
			Image:          "registry.local/ckbackup:worker",
		},
		Status: sapv1alpha1.AsyncOperationStatus{Phase: sapv1alpha1.AsyncOperationPhaseFailed},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, failed).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	body := `{
		"name": "new-operation",
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"image": "registry.local/ckbackup:worker"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "OPERATION_ALREADY_FAILED") {
		t.Fatalf("expected failed operation conflict, body=%s", rec.Body.String())
	}

	var list sapv1alpha1.AsyncOperationList
	if err := cl.List(context.Background(), &list, client.InNamespace("sap-bill")); err != nil {
		t.Fatalf("list operations: %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("expected no new operation, got %d", len(list.Items))
	}
}

func TestCreateOperationRejectsUncontrolledWorkflowSpec(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "ckbackup", Namespace: "sap-bill"},
		Spec:       sapv1alpha1.ApplicationSpec{Project: "bill"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	body := `{
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"workflowTemplateRef": "custom-workflow",
		"workflow": {"entrypoint": "unsafe"},
		"image": "registry.local/ckbackup:worker"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "unknown field") {
		t.Fatalf("expected unknown field error, body=%s", rec.Body.String())
	}
}

func TestCreateOperationRejectsInvalidTemplateRef(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "ckbackup", Namespace: "sap-bill"},
		Spec:       sapv1alpha1.ApplicationSpec{Project: "bill"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	body := `{
		"owner": {"kind": "Application", "name": "ckbackup"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"workflowTemplateRef": "custom-workflow",
		"image": "registry.local/ckbackup:worker"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), sapv1alpha1.DefaultWorkflowTemplateRef) {
		t.Fatalf("expected default template error, body=%s", rec.Body.String())
	}
}

func TestCreateOperationRejectsInvalidProjectAndOwner(t *testing.T) {
	scheme := k8s.Scheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Post("/api/v1/projects/{project}/operations", api.CreateOperation)

	body := `{
		"owner": {"kind": "Application", "name": "missing"},
		"operationType": "clickhouse-backup",
		"idempotencyKey": "request-001",
		"image": "registry.local/ckbackup:worker"
	}`
	badProjectReq := httptest.NewRequest(http.MethodPost, "/api/v1/projects/Bill/operations", strings.NewReader(body))
	badProjectRec := httptest.NewRecorder()
	r.ServeHTTP(badProjectRec, badProjectReq)
	if badProjectRec.Code != http.StatusBadRequest {
		t.Fatalf("bad project status=%d body=%s", badProjectRec.Code, badProjectRec.Body.String())
	}
	if !strings.Contains(badProjectRec.Body.String(), "project must be a DNS label") {
		t.Fatalf("expected project validation error, body=%s", badProjectRec.Body.String())
	}

	missingOwnerReq := httptest.NewRequest(http.MethodPost, "/api/v1/projects/bill/operations", strings.NewReader(body))
	missingOwnerRec := httptest.NewRecorder()
	r.ServeHTTP(missingOwnerRec, missingOwnerReq)
	if missingOwnerRec.Code != http.StatusBadRequest {
		t.Fatalf("missing owner status=%d body=%s", missingOwnerRec.Code, missingOwnerRec.Body.String())
	}
	if !strings.Contains(missingOwnerRec.Body.String(), "owner application") {
		t.Fatalf("expected owner validation error, body=%s", missingOwnerRec.Body.String())
	}
}

func TestSaveApplicationConfigFileCreatesConfigMapAndMountRef(t *testing.T) {
	scheme := k8s.Scheme()
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Labels: map[string]string{
				"sap.io/project":     "bill",
				"sap.io/application": "ckbackup",
				"sap.io/runtime":     "http",
			},
		},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "bill",
			Runtime: "http",
			Source: sapv1alpha1.ApplicationSource{
				GitURL: "http://gitlab.candide.local/bill/ckbackup.git",
				Branch: "master",
			},
			Port: 8080,
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Put("/api/v1/projects/{project}/applications/{name}/configs/files", api.SaveApplicationConfigFile)
	r.Get("/api/v1/projects/{project}/applications/{name}/configs", api.ListApplicationConfigFiles)

	req := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/projects/bill/applications/ckbackup/configs/files",
		strings.NewReader(`{"mountPath":"/app/conf.yaml","content":"apollo:\n  enabled: false\n"}`),
	)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var cm corev1.ConfigMap
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: "sap-app-ckbackup-config"}, &cm); err != nil {
		t.Fatalf("get configmap: %v", err)
	}
	key := configKeyForMountPath("/app/conf.yaml")
	if got := cm.Data[key]; got != "apollo:\n  enabled: false\n" {
		t.Fatalf("config content=%q", got)
	}

	var latest sapv1alpha1.Application
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "sap-bill", Name: "ckbackup"}, &latest); err != nil {
		t.Fatalf("get app: %v", err)
	}
	refs := applicationConfigFileRefs(&latest)
	if len(refs) != 1 || refs[0].MountPath != "/app/conf.yaml" || refs[0].Key != key {
		t.Fatalf("refs=%+v", refs)
	}
	if latest.Annotations[applicationConfigRevisionAnnotation] == "" {
		t.Fatal("expected config revision annotation")
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects/bill/applications/ckbackup/configs", nil)
	listRec := httptest.NewRecorder()
	r.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "/app/conf.yaml") {
		t.Fatalf("list body missing config file: %s", listRec.Body.String())
	}
}
