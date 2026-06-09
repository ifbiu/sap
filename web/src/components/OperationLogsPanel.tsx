import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "../api/client";
import type { LogLine, LogsLink } from "../api/types";
import { operationPhaseCategory } from "../utils/operations";

const LOG_TAIL = 150;
const POLL_MS = 5000;

function isErrorLikeLine(line: string): boolean {
  const lower = line.toLowerCase();
  return (
    lower.includes("error") ||
    lower.includes("failed") ||
    lower.includes("panic") ||
    lower.includes("fatal")
  );
}

export function OperationLogsPanel({
  project,
  operationName,
  phase,
}: {
  project: string;
  operationName: string;
  phase?: string;
}) {
  const inFlightRef = useRef(false);
  const [link, setLink] = useState<LogsLink | null>(null);
  const [lines, setLines] = useState<LogLine[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [lastUpdated, setLastUpdated] = useState<string | null>(null);
  const [logsErr, setLogsErr] = useState<string | null>(null);

  const active = operationPhaseCategory(phase) === "running";
  const failed = operationPhaseCategory(phase) === "failed";

  const load = useCallback(
    async (silent = false) => {
      if (!project || !operationName) return;
      if (inFlightRef.current) return;
      inFlightRef.current = true;
      if (silent) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setLogsErr(null);
      try {
        const l = await api.getOperationLogsLink(project, operationName);
        setLink(l);
        try {
          const logs = await api.getOperationLogs(
            project,
            operationName,
            LOG_TAIL,
            { prioritizeErrors: failed }
          );
          setLines(logs.lines ?? []);
        } catch (e) {
          setLines([]);
          setLogsErr(
            e instanceof ApiError
              ? `Workflow 日志暂不可用：${e.message}（仍可在 Grafana 或 Argo 中查看）`
              : "Workflow 日志暂不可用"
          );
        }
      } catch (e) {
        setLink(null);
        setLogsErr(e instanceof ApiError ? e.message : "加载日志失败");
      } finally {
        setLoading(false);
        setRefreshing(false);
        setLastUpdated(new Date().toLocaleTimeString());
        inFlightRef.current = false;
      }
    },
    [failed, operationName, project]
  );

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!autoRefresh || !active) return;
    const id = window.setInterval(() => {
      void load(true);
    }, POLL_MS);
    return () => window.clearInterval(id);
  }, [active, autoRefresh, load]);

  return (
    <section
      id="operation-logs"
      className="operation-logs-panel"
      aria-labelledby="operation-logs-heading"
    >
      <div className="operation-logs-panel-header">
        <div>
          <h2 id="operation-logs-heading">Workflow 日志</h2>
          <p className="muted">
            按 sap.io/operation、sap.io/project、sap.io/application 查询 Workflow
            Pod 日志（Loki + Pod 回退），非 Knative HTTP Pod。
          </p>
        </div>
        <div className="page-header-actions">
          <button
            type="button"
            className="btn-secondary"
            disabled={loading || refreshing}
            onClick={() => void load(false)}
          >
            {loading || refreshing ? "刷新中…" : "刷新"}
          </button>
          <button
            type="button"
            className="btn-secondary"
            onClick={() => setAutoRefresh((value) => !value)}
          >
            自动刷新：{autoRefresh && active ? "开" : "关"}
          </button>
        </div>
      </div>

      {loading && <p className="muted">加载日志…</p>}
      {logsErr && !loading && <p className="form-error">{logsErr}</p>}
      <p className="muted log-refresh-status">
        {active && autoRefresh
          ? `运行中，每 ${POLL_MS / 1000} 秒自动刷新`
          : "自动刷新已关闭或任务已结束"}
        {refreshing ? "，正在刷新…" : ""}
        {lastUpdated ? `，上次刷新 ${lastUpdated}` : ""}
      </p>

      {failed && lines.length > 0 && (
        <p className="form-error operation-detail-alert">
          任务已失败，下列日志优先展示含 error/failed 的行；完整上下文请查看末尾或使用
          Grafana。
        </p>
      )}

      {link && (
        <div className="obs-links">
          {link.argoWorkflowUrl && (
            <a
              href={link.argoWorkflowUrl}
              target="_blank"
              rel="noreferrer"
              className="btn-primary"
            >
              Argo Workflows
              {link.workflowName ? ` (${link.workflowName})` : ""}
            </a>
          )}
          <a
            href={link.grafanaUrl}
            target="_blank"
            rel="noreferrer"
            className="btn-secondary"
          >
            Grafana 日志
          </a>
        </div>
      )}

      {link && (
        <dl className="detail-list">
          <dt>Workflow</dt>
          <dd className="mono">{link.workflowName ?? operationName}</dd>
          <dt>LogQL</dt>
          <dd className="mono">{link.logql}</dd>
          <dt>命名空间</dt>
          <dd>{link.namespace}</dd>
        </dl>
      )}

      {lines.length > 0 && (
        <pre className="log-viewer">
          {lines.map((l, i) => (
            <div
              key={`${l.timestamp}-${i}`}
              className={
                failed && isErrorLikeLine(l.line) ? "log-line log-line--err" : "log-line"
              }
            >
              <span className="log-ts">{l.timestamp}</span> {l.line}
            </div>
          ))}
        </pre>
      )}

      {!loading && lines.length === 0 && link && !logsErr && (
        <p className="muted">
          暂无最近 Workflow 日志。任务刚提交时 Pod 可能尚未创建，请稍后刷新或使用 Argo
          Workflows UI。
        </p>
      )}
    </section>
  );
}
