import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Operation } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import {
  OperationBusinessTag,
  OperationPhaseTag,
} from "../components/OperationStatusTags";
import { operationTypeLabel } from "../utils/labels";
import {
  filterOperations,
  formatOperationTime,
  operationPhaseCategory,
  operationProgressLabel,
  uniqueOperationApplications,
  uniqueOperationTypes,
  type OperationPhaseFilter,
} from "../utils/operations";

function ownerLabel(op: Operation): string {
  const kind = op.owner?.kind?.trim();
  const name = op.owner?.name?.trim();
  if (kind && name) return `${kind}/${name}`;
  return name ?? "—";
}

export function OperationsPage() {
  const { project = "" } = useParams<{ project: string }>();
  const [items, setItems] = useState<Operation[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [applicationFilter, setApplicationFilter] = useState("all");
  const [phaseFilter, setPhaseFilter] = useState<OperationPhaseFilter>("all");
  const [typeFilter, setTypeFilter] = useState("all");

  const load = useCallback(async () => {
    if (!project) return;
    setLoading(true);
    setError(null);
    try {
      setItems(await api.listOperations(project));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, [project]);

  useEffect(() => {
    load();
  }, [load]);

  const applications = useMemo(() => uniqueOperationApplications(items), [items]);
  const operationTypes = useMemo(() => uniqueOperationTypes(items), [items]);

  const filtered = useMemo(
    () =>
      filterOperations(items, {
        application: applicationFilter,
        phase: phaseFilter,
        operationType: typeFilter,
      }),
    [items, applicationFilter, phaseFilter, typeFilter]
  );

  const runningCount = items.filter(
    (op) => operationPhaseCategory(op.phase) === "running"
  ).length;
  const succeededCount = items.filter(
    (op) => operationPhaseCategory(op.phase) === "succeeded"
  ).length;
  const failedCount = items.filter(
    (op) => operationPhaseCategory(op.phase) === "failed"
  ).length;
  const mismatchCount = items.filter(
    (op) => op.business?.statusMismatch
  ).length;

  return (
    <div className="operations-page">
      <div className="page-header">
        <div>
          <h1>运行记录 · {project}</h1>
          <p className="muted">
            查看项目下异步 Operation 的平台状态与业务任务进度（Workflow + ckbackup）。
          </p>
        </div>
        <div className="page-header-actions">
          <button type="button" className="btn-secondary" onClick={() => load()}>
            刷新
          </button>
          <Link to="/projects" className="btn-secondary">
            返回项目
          </Link>
        </div>
      </div>

      {loading && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && items.length > 0 && (
        <div className="schedule-summary-grid" aria-label="运行记录概览">
          <div className="schedule-summary-card">
            <span className="schedule-summary-label">记录总数</span>
            <strong>{items.length}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--warn">
            <span className="schedule-summary-label">运行中</span>
            <strong>{runningCount}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--ok">
            <span className="schedule-summary-label">成功</span>
            <strong>{succeededCount}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--err">
            <span className="schedule-summary-label">失败/超时</span>
            <strong>{failedCount}</strong>
          </div>
          {mismatchCount > 0 && (
            <div className="schedule-summary-card schedule-summary-card--err">
              <span className="schedule-summary-label">状态不一致</span>
              <strong>{mismatchCount}</strong>
            </div>
          )}
        </div>
      )}

      {!loading && !error && items.length > 0 && (
        <div className="operations-filters form-card">
          <div className="form-row-inline">
            <label>
              应用
              <select
                value={applicationFilter}
                onChange={(e) => setApplicationFilter(e.target.value)}
              >
                <option value="all">全部</option>
                {applications.map((name) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              平台状态
              <select
                value={phaseFilter}
                onChange={(e) =>
                  setPhaseFilter(e.target.value as OperationPhaseFilter)
                }
              >
                <option value="all">全部</option>
                <option value="running">运行中</option>
                <option value="succeeded">成功</option>
                <option value="failed">失败/超时/取消</option>
              </select>
            </label>
            <label>
              任务类型
              <select
                value={typeFilter}
                onChange={(e) => setTypeFilter(e.target.value)}
              >
                <option value="all">全部</option>
                {operationTypes.map((value) => (
                  <option key={value} value={value}>
                    {operationTypeLabel(value)}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <p className="muted operations-filter-hint">
            显示 {filtered.length} / {items.length} 条记录
          </p>
        </div>
      )}

      {!loading && !error && items.length === 0 && (
        <EmptyState
          title="暂无运行记录"
          description="当应用通过 SAP Operation 提交异步任务（如 ckbackup 备份/恢复）后，记录会出现在此处。"
        />
      )}

      {!loading && !error && items.length > 0 && filtered.length === 0 && (
        <EmptyState
          title="无匹配记录"
          description="调整筛选条件或点击刷新以重新加载列表。"
          action={
            <button
              type="button"
              className="btn-secondary"
              onClick={() => {
                setApplicationFilter("all");
                setPhaseFilter("all");
                setTypeFilter("all");
              }}
            >
              清除筛选
            </button>
          }
        />
      )}

      {!loading && !error && filtered.length > 0 && (
        <div className="table-wrap">
          <table className="data-table operations-table">
            <thead>
              <tr>
                <th>名称</th>
                <th>类型</th>
                <th>归属</th>
                <th>平台状态</th>
                <th>业务状态</th>
                <th>进度</th>
                <th>开始</th>
                <th>结束</th>
                <th>备注</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((op) => {
                const progress = operationProgressLabel(op);
                const mismatch = op.business?.statusMismatch;
                const orphan = op.business?.suspectedOrphan;
                const note =
                  op.message ||
                  op.business?.errorMessage ||
                  op.business?.orphanReason ||
                  op.business?.fetchError ||
                  "";
                const rowClass =
                  operationPhaseCategory(op.phase) === "failed"
                    ? "row--failed"
                    : mismatch || orphan
                      ? "row--warn"
                      : undefined;
                const detailUrl = `/projects/${project}/operations/${encodeURIComponent(op.name)}`;
                return (
                  <tr key={op.name} className={rowClass}>
                    <td className="mono" title={op.name}>
                      <Link to={detailUrl}>
                        {op.name.length > 36
                          ? `${op.name.slice(0, 36)}…`
                          : op.name}
                      </Link>
                    </td>
                    <td>{operationTypeLabel(op.operationType)}</td>
                    <td>{ownerLabel(op)}</td>
                    <td>
                      <OperationPhaseTag phase={op.phase} />
                    </td>
                    <td>
                      <OperationBusinessTag status={op.businessStatus} />
                      {orphan && (
                        <span className="tag tag--err" title={op.business?.orphanReason}>
                          疑似孤儿
                        </span>
                      )}
                    </td>
                    <td>{progress ?? "—"}</td>
                    <td>{formatOperationTime(op.startedAt)}</td>
                    <td>{formatOperationTime(op.finishedAt)}</td>
                    <td className="operations-note" title={note}>
                      {mismatch && (
                        <span className="tag tag--warn">不一致</span>
                      )}
                      {note ? (
                        <span className="operations-note-text">
                          {note.length > 48 ? `${note.slice(0, 48)}…` : note}
                        </span>
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td className="table-actions">
                      <Link to={detailUrl}>详情</Link>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
