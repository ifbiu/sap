import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { LogLine, LogsLink } from "../api/types";

export function ScheduleLogsPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const [link, setLink] = useState<LogsLink | null>(null);
  const [lines, setLines] = useState<LogLine[]>([]);
  const [loading, setLoading] = useState(true);
  const [logsErr, setLogsErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!project || !name) return;
    setLoading(true);
    setLogsErr(null);
    try {
      const l = await api.getScheduleLogsLink(project, name);
      setLink(l);
      try {
        const logs = await api.getScheduleLogs(project, name, 100);
        setLines(logs.lines ?? []);
      } catch (e) {
        setLines([]);
        setLogsErr(
          e instanceof ApiError
            ? `Loki 暂不可用：${e.message}（仍可在 Grafana 中查看）`
            : "Loki 暂不可用"
        );
      }
    } catch (e) {
      setLink(null);
      setLogsErr(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, [project, name]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <div>
      <div className="page-header">
        <h1>定时任务日志 · {name}</h1>
        <div className="page-header-actions">
          <Link to={`/projects/${project}/schedules/${name}`} className="btn-secondary">
            任务详情
          </Link>
        </div>
      </div>

      <p className="muted breadcrumb">
        项目 <Link to={`/projects/${project}/schedules`}>{project}</Link> / {name}
      </p>

      {loading && <p className="muted">加载中…</p>}
      {logsErr && !loading && <p className="form-error">{logsErr}</p>}

      {link && (
        <div className="obs-links">
          <a href={link.grafanaUrl} target="_blank" rel="noreferrer" className="btn-primary">
            在 Grafana 中打开
          </a>
        </div>
      )}

      {link && (
        <dl className="detail-list">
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
        <p className="muted">暂无最近日志。请使用 Grafana 查询更长时间范围。</p>
      )}
    </div>
  );
}
