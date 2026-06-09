import { useCallback, useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Build } from "../api/types";
import { BuildTable } from "../components/BuildTable";
import { FailedBuildsAlert } from "../components/FailedBuildsAlert";

const POLL_MS = 5000;

export function AppBuildsPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const location = useLocation();
  const created = (location.state as { created?: string } | null)?.created;
  const [builds, setBuilds] = useState<Build[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!project || !name) return;
    try {
      const data = await api.listBuilds(project, name);
      setBuilds(data);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, [project, name]);

  useEffect(() => {
    setLoading(true);
    load();
    const id = window.setInterval(load, POLL_MS);
    return () => window.clearInterval(id);
  }, [load]);

  return (
    <div>
      <div className="page-header">
        <h1>构建记录 · {name}</h1>
        <div className="page-header-actions">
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
        <Link to={`/projects/${project}/apps`}>{project}</Link> / {name}
      </p>

      {created && (
        <p className="form-success">已触发构建「{created}」</p>
      )}

      <FailedBuildsAlert builds={builds} project={project} />

      {loading && builds.length === 0 && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}
      {!error && <BuildTable builds={builds} project={project} />}
      <p className="muted detail-hint">每 {POLL_MS / 1000} 秒自动刷新</p>
    </div>
  );
}
