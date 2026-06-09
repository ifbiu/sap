package business

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/dto"
)

const (
	operationTypeClickhouseBackup  = "clickhouse-backup"
	operationTypeClickhouseRestore = "clickhouse-restore"
)

var defaultHTTPClient = &http.Client{Timeout: 5 * time.Second}

// ckbackupTaskStatus mirrors ckbackup TaskStatusResponse JSON (snake_case).
type ckbackupTaskStatus struct {
	TaskType           string   `json:"task_type"`
	TaskID             string   `json:"task_id"`
	BackupVersion      *string  `json:"backup_version"`
	RestoreVersion     *string  `json:"restore_version"`
	TableName          string   `json:"table_name"`
	Status             string   `json:"status"`
	ProcessedShards    int32    `json:"processed_shards"`
	TotalShards        int32    `json:"total_shards"`
	ProgressPercentage float64  `json:"progress_percentage"`
	UpdatedAt          string   `json:"updated_at"`
	ErrorMessage       *string  `json:"error_message"`
	SuspectedOrphan    bool     `json:"suspected_orphan"`
	OrphanReason       *string  `json:"orphan_reason"`
}

type ckbackupFetcher interface {
	FetchTaskStatus(ctx context.Context, baseURL, operationType, taskID string) (*ckbackupTaskStatus, error)
}

type httpCkbackupFetcher struct {
	client *http.Client
}

func (f *httpCkbackupFetcher) FetchTaskStatus(ctx context.Context, baseURL, operationType, taskID string) (*ckbackupTaskStatus, error) {
	path := ""
	switch strings.TrimSpace(operationType) {
	case operationTypeClickhouseBackup:
		path = fmt.Sprintf("/api/backup/%s/status", taskID)
	case operationTypeClickhouseRestore:
		path = fmt.Sprintf("/api/restore/%s/status", taskID)
	default:
		return nil, fmt.Errorf("unsupported operation type %q", operationType)
	}
	url := strings.TrimRight(baseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("task %q not found", taskID)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ckbackup status %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var out ckbackupTaskStatus
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EnrichOperation aggregates ckbackup task status into the Operation API response.
func EnrichOperation(ctx context.Context, cl client.Client, project string, op *sapv1alpha1.AsyncOperation, base dto.OperationResponse) dto.OperationResponse {
	if op == nil {
		return base
	}
	taskID, operationType, ok := ckbackupTaskRef(op)
	if !ok {
		return base
	}
	baseURL := resolveCkbackupBaseURL(ctx, cl, project, op.Spec.Owner.Name)
	if baseURL == "" {
		return base
	}

	fetcher := &httpCkbackupFetcher{client: defaultHTTPClient}
	status, err := fetcher.FetchTaskStatus(ctx, baseURL, operationType, taskID)
	if err != nil {
		base.Business = &dto.OperationBusinessDTO{
			TaskID:     taskID,
			FetchError: err.Error(),
		}
		return base
	}

	biz := taskStatusToBusinessDTO(status)
	base.Business = biz
	if strings.TrimSpace(biz.Status) != "" {
		base.BusinessStatus = biz.Status
	}
	if biz.SuspectedOrphan && strings.TrimSpace(biz.OrphanReason) != "" {
		base.Message = mergeMessage(base.Message, biz.OrphanReason)
	}
	if mismatch, msg := detectStatusMismatch(base.Phase, biz.Status); mismatch {
		biz.StatusMismatch = true
		base.Message = mergeMessage(base.Message, msg)
	}
	return base
}

func ckbackupTaskRef(op *sapv1alpha1.AsyncOperation) (taskID, operationType string, ok bool) {
	if op == nil {
		return "", "", false
	}
	operationType = strings.TrimSpace(op.Spec.OperationType)
	if operationType != operationTypeClickhouseBackup && operationType != operationTypeClickhouseRestore {
		return "", "", false
	}
	ownerKind := strings.TrimSpace(op.Spec.Owner.Kind)
	if ownerKind != "" && !strings.EqualFold(ownerKind, "Application") {
		return "", "", false
	}
	taskID = taskIDFromArgs(op.Spec.Args)
	if taskID == "" {
		return "", "", false
	}
	return taskID, operationType, true
}

func taskIDFromArgs(args []string) string {
	for i := 0; i < len(args)-1; i++ {
		if strings.TrimSpace(args[i]) == "--task-id" {
			return strings.TrimSpace(args[i+1])
		}
	}
	return ""
}

func resolveCkbackupBaseURL(ctx context.Context, cl client.Client, project, ownerName string) string {
	if v := strings.TrimSpace(os.Getenv("SAP_CKBACKUP_BASE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	ownerName = strings.TrimSpace(ownerName)
	if ownerName == "" {
		ownerName = "ckbackup"
	}
	ns := k8s.ProjectNamespace(project)
	if cl != nil && strings.TrimSpace(project) != "" {
		var app sapv1alpha1.Application
		if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: ownerName}, &app); err == nil {
			port := app.Spec.Port
			if port > 0 {
				return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", ownerName, ns, port)
			}
		}
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local", ownerName, ns)
}

func taskStatusToBusinessDTO(status *ckbackupTaskStatus) *dto.OperationBusinessDTO {
	if status == nil {
		return nil
	}
	out := &dto.OperationBusinessDTO{
		TaskType:           strings.TrimSpace(status.TaskType),
		TaskID:             strings.TrimSpace(status.TaskID),
		Status:             strings.TrimSpace(status.Status),
		ProcessedShards:    status.ProcessedShards,
		TotalShards:        status.TotalShards,
		ProgressPercentage: status.ProgressPercentage,
		UpdatedAt:          strings.TrimSpace(status.UpdatedAt),
		SuspectedOrphan:    status.SuspectedOrphan,
	}
	if status.BackupVersion != nil {
		out.BackupVersion = strings.TrimSpace(*status.BackupVersion)
	}
	if status.RestoreVersion != nil {
		out.RestoreVersion = strings.TrimSpace(*status.RestoreVersion)
	}
	if status.ErrorMessage != nil {
		out.ErrorMessage = strings.TrimSpace(*status.ErrorMessage)
	}
	if status.OrphanReason != nil {
		out.OrphanReason = strings.TrimSpace(*status.OrphanReason)
	}
	return out
}

func detectStatusMismatch(workflowPhase, businessStatus string) (bool, string) {
	wf := strings.TrimSpace(workflowPhase)
	biz := strings.ToLower(strings.TrimSpace(businessStatus))
	if biz == "" || wf == "" {
		return false, ""
	}

	wfSucceeded := wf == sapv1alpha1.AsyncOperationPhaseSucceeded
	wfFailed := wf == sapv1alpha1.AsyncOperationPhaseFailed ||
		wf == sapv1alpha1.AsyncOperationPhaseError ||
		wf == sapv1alpha1.AsyncOperationPhaseTimeout ||
		wf == sapv1alpha1.AsyncOperationPhaseCanceled
	wfActive := wf == sapv1alpha1.AsyncOperationPhasePending ||
		wf == sapv1alpha1.AsyncOperationPhaseSubmitted ||
		wf == sapv1alpha1.AsyncOperationPhaseRunning

	bizCompleted := biz == "completed"
	bizFailed := biz == "failed" || biz == "timeout" || biz == "canceled"
	bizActive := biz == "pending" || biz == "processing"

	switch {
	case wfSucceeded && !bizCompleted:
		if bizFailed {
			return true, "Workflow 已成功，但业务任务失败，请人工检查数据与任务表状态。"
		}
		if bizActive {
			return true, "Workflow 已成功，但业务任务尚未完成，请检查 ckbackup worker 与数据库状态。"
		}
	case wfFailed && bizCompleted:
		return true, "Workflow 已失败，但业务任务显示已完成，请人工核对备份/恢复产物。"
	case wfFailed && bizActive:
		return true, "Workflow 已结束失败，但业务任务仍在 processing/pending，可能是孤儿任务，请人工检查。"
	case wfActive && bizCompleted:
		return true, "Workflow 仍在运行，但业务任务已显示 completed，请核对 Operation 与 Workflow 状态。"
	case wfActive && bizFailed:
		return true, "Workflow 仍在运行，但业务任务已失败，请查看 Workflow 日志与业务 errorMessage。"
	}
	return false, ""
}

func mergeMessage(existing, extra string) string {
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return existing
	}
	existing = strings.TrimSpace(existing)
	if existing == "" {
		return extra
	}
	if strings.Contains(existing, extra) {
		return existing
	}
	return existing + "; " + extra
}
