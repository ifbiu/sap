import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Operation } from "../api/types";
import { OperationLogsPanel } from "../components/OperationLogsPanel";
import {
  OperationBusinessTag,
  OperationPhaseTag,
} from "../components/OperationStatusTags";
import {
  businessStatusLabel,
  operationPhaseLabel,
  operationTypeLabel,
} from "../utils/labels";
import {
  formatOperationTime,
  operationPhaseCategory,
  operationProgressLabel,
} from "../utils/operations";

const POLL_ACTIVE_MS = 5000;

type DetailTab = "overview" | "logs";

function workflowDisplayName(op: Operation): string {
  return op.workflowName?.trim() || op.name;
}

export function OperationDetailPage() {
  const { project = "", operation: operationName = "" } = useParams<{
    project: string;
    operation: string;
  }>();
  const [op, setOp] = useState<Operation | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<DetailTab>(() =>
    window.location.hash === "#logs" ? "logs" : "overview"
  );

  const load = useCallback(async () => {
    if (!project || !operationName) return;
    try {
      setOp(await api.getOperation(project, operationName));
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, [project, operationName]);

  useEffect(() => {
    setLoading(true);
    load();
  }, [load]);

  const active = useMemo(
    () => op != null && operationPhaseCategory(op.phase) === "running",
    [op]
  );

  useEffect(() => {
    if (!active) return;
    const id = window.setInterval(load, POLL_ACTIVE_MS);
    return () => window.clearInterval(id);
  }, [load, active]);

  const appName = op?.owner?.name;
  const progress = op ? operationProgressLabel(op) : null;
  const workflowName = op ? workflowDisplayName(op) : operationName;
  const isTerminal =
    op != null && operationPhaseCategory(op.phase) !== "running";

  function selectTab(next: DetailTab) {
    setTab(next);
    window.location.hash = next === "logs" ? "logs" : "";
  }

  useEffect(() => {
    const onHash = () => {
      setTab(window.location.hash === "#logs" ? "logs" : "overview");
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  let overviewContent: ReactNode = null;
  let logsContent: ReactNode = null;

  if (op) {
    overviewContent = (
      <>
        <div className="operation-detail-summary">
          <div className="operation-detail-summary-card">
            <span className="operation-detail-summary-label">平台 Workflow</span>
            <OperationPhaseTag phase={op.phase} />
            <p className="muted mono">{workflowName}</p>
            <p className="muted">
              {operationPhaseLabel(op.phase)}
              {isTerminal && op.finishedAt
                ? ` · 结束于 ${formatOperationTime(op.finishedAt)}`
                : op.startedAt
                  ? ` · 开始于 ${formatOperationTime(op.startedAt)}`
                  : ""}
            </p>
          </div>
          <div className="operation-detail-summary-card">
            <span className="operation-detail-summary-label">业务任务</span>
            <OperationBusinessTag status={op.businessStatus} />
            {progress && <p className="mono">{progress}</p>}
            <p className="muted">
              {businessStatusLabel(op.businessStatus)}
              {op.business?.taskId ? ` · task ${op.business.taskId}` : ""}
            </p>
          </div>
        </div>

        {op.business?.statusMismatch && (
          <p className="form-error operation-detail-alert">
            平台状态与业务状态不一致：{op.message || "请检查 Workflow 与业务库。"}
          </p>
        )}

        {op.business?.suspectedOrphan && (
          <p className="form-error operation-detail-alert">
            疑似孤儿任务：{op.business.orphanReason || "processing 长时间无进展"}
          </p>
        )}

        <h2 className="operation-detail-section-title">基本信息</h2>
        <dl className="detail-list">
          <dt>任务类型</dt>
          <dd>{operationTypeLabel(op.operationType)}</dd>
          <dt>归属</dt>
          <dd>
            {op.owner?.kind}/{op.owner?.name}
          </dd>
          <dt>幂等键</dt>
          <dd className="mono">{op.idempotencyKey ?? "—"}</dd>
          <dt>Workflow 名称</dt>
          <dd className="mono">{workflowName}</dd>
          <dt>镜像</dt>
          <dd className="mono">{op.image || "—"}</dd>
          {op.timeoutSeconds != null && op.timeoutSeconds > 0 && (
            <>
              <dt>超时</dt>
              <dd>{op.timeoutSeconds} 秒</dd>
            </>
          )}
          <dt>开始时间</dt>
          <dd>{formatOperationTime(op.startedAt)}</dd>
          <dt>结束时间</dt>
          <dd>{formatOperationTime(op.finishedAt)}</dd>
        </dl>

        {(op.business?.backupVersion ||
          op.business?.restoreVersion ||
          op.business?.errorMessage) && (
          <>
            <h2 className="operation-detail-section-title">业务详情</h2>
            <dl className="detail-list">
              {op.business?.backupVersion && (
                <>
                  <dt>backupVersion</dt>
                  <dd className="mono">{op.business.backupVersion}</dd>
                </>
              )}
              {op.business?.restoreVersion && (
                <>
                  <dt>restoreVersion</dt>
                  <dd className="mono">{op.business.restoreVersion}</dd>
                </>
              )}
              {progress && (
                <>
                  <dt>分片进度</dt>
                  <dd>{progress}</dd>
                </>
              )}
              {op.business?.errorMessage && (
                <>
                  <dt>业务错误</dt>
                  <dd className="form-error">{op.business.errorMessage}</dd>
                </>
              )}
              {op.business?.fetchError && (
                <>
                  <dt>状态拉取</dt>
                  <dd className="form-error">{op.business.fetchError}</dd>
                </>
              )}
              {op.business?.updatedAt && (
                <>
                  <dt>业务更新时间</dt>
                  <dd>{formatOperationTime(op.business.updatedAt)}</dd>
                </>
              )}
            </dl>
          </>
        )}

        {op.message && (
          <>
            <h2 className="operation-detail-section-title">平台说明</h2>
            <p>{op.message}</p>
          </>
        )}

        {op.args && op.args.length > 0 && (
          <>
            <h2 className="operation-detail-section-title">执行参数</h2>
            <pre className="mono operation-detail-args">{op.args.join(" ")}</pre>
          </>
        )}

        <p className="muted operation-detail-footnote">
          HTTP 应用（Knative）可能已 scale-to-zero；Workflow 日志在「日志」标签中查看。
        </p>
      </>
    );

    logsContent = (
      <OperationLogsPanel
        project={project}
        operationName={operationName}
        phase={op.phase}
      />
    );
  }

  return (
    <div className="operation-detail-page">
      <div className="page-header">
        <div>
          <h1>{operationName}</h1>
          <p className="muted">
            Operation 详情 · 项目 {project}
            {op?.operationType
              ? ` · ${operationTypeLabel(op.operationType)}`
              : ""}
          </p>
        </div>
        <div className="page-header-actions">
          <button
            type="button"
            className="btn-secondary"
            onClick={() => selectTab("logs")}
          >
            查看日志
          </button>
          {appName && (
            <Link
              to={`/projects/${project}/apps/${appName}`}
              className="btn-secondary"
            >
              应用 {appName}
            </Link>
          )}
          <Link
            to={`/projects/${project}/operations`}
            className="btn-secondary"
          >
            运行记录列表
          </Link>
        </div>
      </div>

      <p className="muted breadcrumb">
        项目 <Link to={`/projects/${project}/operations`}>{project}</Link>
        {" / "}
        运行记录
      </p>

      {loading && !op && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {active && (
        <p className="muted detail-hint">
          任务仍在运行，每 {POLL_ACTIVE_MS / 1000} 秒刷新状态…
        </p>
      )}

      {op && (
        <>
          <div className="operation-detail-tabs" role="tablist">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "overview"}
              className={tab === "overview" ? "operation-detail-tab is-active" : "operation-detail-tab"}
              onClick={() => selectTab("overview")}
            >
              概览
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "logs"}
              className={tab === "logs" ? "operation-detail-tab is-active" : "operation-detail-tab"}
              onClick={() => selectTab("logs")}
            >
              日志
              {active ? " · 运行中" : ""}
            </button>
          </div>

          {tab === "overview" ? overviewContent : logsContent}
        </>
      )}
    </div>
  );
}
