package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
)

func TestGetApplicationLogsLink(t *testing.T) {
	scheme := k8s.Scheme()
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "demo-1",
			Namespace: "sap-myteam",
		},
		Spec: sapv1alpha1.BuildSpec{Application: "demo"},
		Status: sapv1alpha1.BuildStatus{
			Phase:       "Failed",
			PipelineRun: "demo-pipeline-run-abc",
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(b).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Get("/api/v1/projects/{project}/applications/{name}/logs/link", api.GetApplicationLogsLink)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/myteam/applications/demo/logs/link", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"grafanaUrl", "logql", "tektonUrl", "demo-pipeline-run-abc", "tekton_dev_pipelineRun"} {
		if !contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestGetFunctionLogsLinkForWorker(t *testing.T) {
	scheme := k8s.Scheme()
	fn := &sapv1alpha1.Function{
		ObjectMeta: metav1.ObjectMeta{Name: "worker-fn", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.FunctionSpec{
			Project:  "myteam",
			Language: sapv1alpha1.FunctionLanguagePython,
			Runtime:  sapv1alpha1.FunctionRuntimeWorker,
		},
	}
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "worker-fn-1",
			Namespace: "sap-myteam",
			Labels:    map[string]string{"sap.io/function": "worker-fn"},
		},
		Spec: sapv1alpha1.BuildSpec{Application: "worker-fn"},
		Status: sapv1alpha1.BuildStatus{
			Phase:       "Succeeded",
			PipelineRun: "worker-fn-pipeline-run",
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(fn, b).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Get("/api/v1/projects/{project}/functions/{function}/logs/link", api.GetFunctionLogsLink)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/myteam/functions/worker-fn/logs/link", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"grafanaUrl", "logql", "tektonUrl", "worker-fn-pipeline-run", "sap_io_function"} {
		if !contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestGetOperationLogsLink(t *testing.T) {
	scheme := k8s.Scheme()
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup-backup-abc",
			Namespace: "sap-bill",
			Labels: map[string]string{
				"sap.io/project":     "bill",
				"sap.io/operation":   "ckbackup-backup-abc",
				"sap.io/application": "ckbackup",
			},
		},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project: "bill",
			Owner:   sapv1alpha1.AsyncOperationOwner{Kind: sapv1alpha1.KindApplication, Name: "ckbackup"},
		},
		Status: sapv1alpha1.AsyncOperationStatus{
			Phase:        sapv1alpha1.AsyncOperationPhaseRunning,
			WorkflowName: "ckbackup-backup-abc",
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(op).Build()
	api := NewAPI(cl)

	r := chi.NewRouter()
	r.Get("/api/v1/projects/{project}/operations/{operation}/logs/link", api.GetOperationLogsLink)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/bill/operations/ckbackup-backup-abc/logs/link", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"grafanaUrl",
		"logql",
		"argoWorkflowUrl",
		"workflows/sap-bill",
		"ckbackup-backup-abc",
		"sap_io_operation",
		"sap_io_project",
		"sap_io_application",
	} {
		if !contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
