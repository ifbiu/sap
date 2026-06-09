import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { LogLine, LogsLink } from "../api/types";

const LOG_TAIL = 100;
const POLL_MS = 5000;

export function AppLogsPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const [searchParams] = useSearchParams();
  const buildName = searchParams.get("build")?.trim() || undefined;
  const inFlightRef = useRef(false);
  const [link, setLink] = useState<LogsLink | null>(null);
  const [lines, setLines] = useState<LogLine[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [lastUpdated, setLastUpdated] = useState<string | null>(null);
  const [logsErr, setLogsErr] = useState<string | null>(null);

  const load = useCallback(async (silent = false) => {
    if (!project || !name) return;
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    if (silent) {
      setRefreshing(true);
    } else {
      setLoading(true);
    }
    setLogsErr(null);
    try {
      const l = await api.getLogsLink(project, name, buildName);
      setLink(l);
      try {
        const logs = await api.getLogs(project, name, LOG_TAIL, buildName);
        setLines(logs.lines ?? []);
      } catch (e) {
        setLines([]);
        setLogsErr(
          e instanceof ApiError
            ? `构建日志暂不可用：${e.message}（仍可在 Tekton 或 Grafana 中查看）`
            : "构建日志暂不可用"
        );
      }
    } catch (e) {
      setLink(null);
      setLogsErr(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
      setRefreshing(false);
      setLastUpdated(new Date().toLocaleTimeString());
      inFlightRef.current = false;
    }
  }, [buildName, project, name]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!autoRefresh || !project || !name) return;
    const id = window.setInterval(() => {
      void load(true);
    }, POLL_MS);
    return () => window.clearInterval(id);
  }, [autoRefresh, load, name, project]);

  return (
    <div>
      <div className="page-header">
        <h1>构建日志 · {name}</h1>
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
            自动刷新：{autoRefresh ? "开" : "关"}
          </button>
          <Link
            to={`/projects/${project}/apps/${name}`}
            className="btn-secondary"
          >
            应用详情
          </Link>
        </div>
      </div>

      <p className="muted breadcrumb">
        项目{" "}
        <Link to={`/projects/${project}/apps`}>{project}</Link> / {name} /{" "}
        <Link to={`/projects/${project}/apps/${name}/builds`}>构建记录</Link>
      </p>

      {loading && <p className="muted">加载中…</p>}
      {logsErr && !loading && <p className="form-error">{logsErr}</p>}
      <p className="muted log-refresh-status">
        {autoRefresh
          ? `每 ${POLL_MS / 1000} 秒自动刷新`
          : "自动刷新已关闭"}
        {refreshing ? "，正在刷新…" : ""}
        {lastUpdated ? `，上次刷新 ${lastUpdated}` : ""}
      </p>

      {link && (
        <div className="obs-links">
          <a
            href={link.grafanaUrl}
            target="_blank"
            rel="noreferrer"
            className="btn-primary"
          >
            在 Grafana 中打开
          </a>
          {link.tektonUrl && (
            <a
              href={link.tektonUrl}
              target="_blank"
              rel="noreferrer"
              className="btn-secondary"
            >
              Tekton 构建详情
              {link.pipelineRun ? ` (${link.pipelineRun})` : ""}
            </a>
          )}
        </div>
      )}

      {link && (
        <dl className="detail-list">
          <dt>构建</dt>
          <dd className="mono">{link.build ?? "最新构建"}</dd>
          {link.pipelineRun && (
            <>
              <dt>PipelineRun</dt>
              <dd className="mono">{link.pipelineRun}</dd>
            </>
          )}
          <dt>LogQL</dt>
          <dd className="mono">{link.logql}</dd>
          <dt>命名空间</dt>
          <dd>{link.namespace}</dd>
        </dl>
      )}

      {lines.length > 0 && (
        <pre className="log-viewer">
          {lines.map((l, i) => (
            <div key={`${l.timestamp}-${i}`} className="log-line">
              <span className="log-ts">{l.timestamp}</span> {l.line}
            </div>
          ))}
        </pre>
      )}

      {!loading && lines.length === 0 && link && !logsErr && (
        <p className="muted">
          暂无最近构建日志。构建刚启动时可能需要等待几秒，或使用 Tekton 查询。
        </p>
      )}
    </div>
  );
}
