package business

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/dto"
)

type stubFetcher struct {
	status *ckbackupTaskStatus
	err    error
}

func (s *stubFetcher) FetchTaskStatus(context.Context, string, string, string) (*ckbackupTaskStatus, error) {
	return s.status, s.err
}

func TestCkbackupTaskRef(t *testing.T) {
	op := &sapv1alpha1.AsyncOperation{
		Spec: sapv1alpha1.AsyncOperationSpec{
			Owner:         sapv1alpha1.AsyncOperationOwner{Kind: "Application", Name: "ckbackup"},
			OperationType: operationTypeClickhouseBackup,
			Args:          []string{"backup", "--task-id", "bv-001"},
		},
	}
	taskID, opType, ok := ckbackupTaskRef(op)
	if !ok || taskID != "bv-001" || opType != operationTypeClickhouseBackup {
		t.Fatalf("taskID=%q opType=%q ok=%v", taskID, opType, ok)
	}
}

func TestDetectStatusMismatchWorkflowSucceededBusinessProcessing(t *testing.T) {
	mismatch, msg := detectStatusMismatch(sapv1alpha1.AsyncOperationPhaseSucceeded, "processing")
	if !mismatch || msg == "" {
		t.Fatalf("mismatch=%v msg=%q", mismatch, msg)
	}
}

func TestEnrichOperationAggregatesCkbackupStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/backup/bv-001/status" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(ckbackupTaskStatus{
			TaskType:           "backup",
			TaskID:             "bv-001",
			BackupVersion:      strPtr("bv-001"),
			Status:             "processing",
			ProcessedShards:    3,
			TotalShards:        10,
			ProgressPercentage: 30,
			UpdatedAt:          "2026-05-27T10:00:00Z",
		})
	}))
	defer srv.Close()
	t.Setenv("SAP_CKBACKUP_BASE_URL", srv.URL)

	scheme := k8s.Scheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	op := &sapv1alpha1.AsyncOperation{
		ObjectMeta: metav1.ObjectMeta{Name: "op-1", Namespace: "sap-bill"},
		Spec: sapv1alpha1.AsyncOperationSpec{
			Project:       "bill",
			Owner:         sapv1alpha1.AsyncOperationOwner{Kind: "Application", Name: "ckbackup"},
			OperationType: operationTypeClickhouseBackup,
			Args:          []string{"backup", "--task-id", "bv-001"},
		},
		Status: sapv1alpha1.AsyncOperationStatus{
			Phase: sapv1alpha1.AsyncOperationPhaseSucceeded,
		},
	}
	base := dto.OperationResponse{
		Name:  "op-1",
		Phase: sapv1alpha1.AsyncOperationPhaseSucceeded,
	}

	orig := defaultHTTPClient
	defaultHTTPClient = srv.Client()
	t.Cleanup(func() { defaultHTTPClient = orig })

	out := EnrichOperation(context.Background(), cl, "bill", op, base)
	if out.Business == nil {
		t.Fatal("expected business payload")
	}
	if out.BusinessStatus != "processing" {
		t.Fatalf("businessStatus=%q", out.BusinessStatus)
	}
	if out.Business.ProcessedShards != 3 || out.Business.TotalShards != 10 {
		t.Fatalf("shards=%d/%d", out.Business.ProcessedShards, out.Business.TotalShards)
	}
	if !out.Business.StatusMismatch {
		t.Fatal("expected status mismatch")
	}
	if out.Message == "" {
		t.Fatal("expected mismatch message")
	}
}

func TestEnrichOperationFetchError(t *testing.T) {
	t.Setenv("SAP_CKBACKUP_BASE_URL", "http://127.0.0.1:1")

	scheme := k8s.Scheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	op := &sapv1alpha1.AsyncOperation{
		Spec: sapv1alpha1.AsyncOperationSpec{
			Owner:         sapv1alpha1.AsyncOperationOwner{Kind: "Application", Name: "ckbackup"},
			OperationType: operationTypeClickhouseRestore,
			Args:          []string{"restore", "--task-id", "rv-9"},
		},
	}
	out := EnrichOperation(context.Background(), cl, "bill", op, dto.OperationResponse{})
	if out.Business == nil || out.Business.FetchError == "" {
		t.Fatalf("expected fetch error, business=%+v", out.Business)
	}
}

func strPtr(v string) *string {
	return &v
}
