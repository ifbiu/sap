import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Operation } from "../api/types";
import {
  OperationBusinessTag,
  OperationPhaseTag,
} from "./OperationStatusTags";
import { operationTypeLabel } from "../utils/labels";
import {
  formatOperationTime,
  hasActiveOperations,
  operationProgressLabel,
  operationsForApplication,
  sortOperationsNewestFirst,
} from "../utils/operations";

const RECENT_LIMIT = 8;
const POLL_ACTIVE_MS = 5000;
const POLL_IDLE_MS = 15000;

function isCkbackupApp(appName: string): boolean {
  return appName.trim().toLowerCase() === "ckbackup";
}

export function AppRecentOperations({
  project,
  appName,
}: {
  project: string;
  appName: string;
}) {
  const [items, setItems] = useState<Operation[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!project || !appName) return;
    try {
      const all = await api.listOperations(project);
      const scoped = sortOperationsNewestFirst(
        operationsForApplication(all, appName)
      ).slice(0, RECENT_LIMIT);
      setItems(scoped);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "加载运行记录失败");
    } finally {
      setLoading(false);
    }
  }, [project, appName]);

  useEffect(() => {
    setLoading(true);
    load();
  }, [load]);

  const active = useMemo(() => hasActiveOperations(items), [items]);

  useEffect(() => {
    const ms = active ? POLL_ACTIVE_MS : POLL_IDLE_MS;
    const id = window.setInterval(load, ms);
    return () => window.clearInterval(id);
  }, [load, active]);

  const showCkbackupHint = isCkbackupApp(appName);

  return (
    <section className="app-recent-operations" aria-labelledby="app-ops-heading">
      <div className="app-recent-operations-header">
        <div>
          <h2 id="app-ops-heading">最近异步任务</h2>
          <p className="muted app-recent-operations-hint">
            由 Argo Workflow 执行的 Operation，与上方 Knative HTTP
            运行阶段（scale-to-zero）相互独立。
            {showCkbackupHint &&
              " ckbackup 备份/恢复进度见「业务状态」与「分片进度」列。"}
          </p>
        </div>
        <Link
          to={`/projects/${project}/operations`}
          className="btn-secondary"
        >
          全部运行记录
        </Link>
      </div>

      {loading && items.length === 0 && (
        <p className="muted">加载运行记录…</p>
      )}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && items.length === 0 && (
        <p className="muted">暂无与本应用关联的 Operation 记录。</p>
      )}

      {active && items.length > 0 && (
        <p className="muted detail-hint">
          有任务仍在运行，每 {POLL_ACTIVE_MS / 1000} 秒刷新…
        </p>
      )}

      {items.length > 0 && (
        <div className="table-wrap">
          <table className="data-table app-recent-operations-table">
            <thead>
              <tr>
                <th>任务</th>
                <th>类型</th>
                <th>平台</th>
                <th>业务</th>
                {showCkbackupHint && <th>分片进度</th>}
                <th>开始</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {items.map((op) => {
                const progress = operationProgressLabel(op);
                const detailUrl = `/projects/${project}/operations/${encodeURIComponent(op.name)}`;
                const rowClass = op.business?.statusMismatch
                  ? "row--warn"
                  : op.business?.suspectedOrphan
                    ? "row--warn"
                    : undefined;
                return (
                  <tr key={op.name} className={rowClass}>
                    <td className="mono" title={op.name}>
                      {op.name.length > 28
                        ? `${op.name.slice(0, 28)}…`
                        : op.name}
                    </td>
                    <td>{operationTypeLabel(op.operationType)}</td>
                    <td>
                      <OperationPhaseTag phase={op.phase} />
                    </td>
                    <td>
                      <OperationBusinessTag status={op.businessStatus} />
                      {op.business?.suspectedOrphan && (
                        <span
                          className="tag tag--err"
                          title={op.business.orphanReason}
                        >
                          疑似孤儿
                        </span>
                      )}
                    </td>
                    {showCkbackupHint && (
                      <td>{progress ?? "—"}</td>
                    )}
                    <td>{formatOperationTime(op.startedAt)}</td>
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

      {!showCkbackupHint && items.some((op) => operationProgressLabel(op)) && (
        <p className="muted app-recent-operations-footnote">
          分片进度：{" "}
          {items
            .map((op) => {
              const p = operationProgressLabel(op);
              return p ? `${operationTypeLabel(op.operationType)} ${p}` : null;
            })
            .filter(Boolean)
            .join("；") || "—"}
        </p>
      )}
    </section>
  );
}
