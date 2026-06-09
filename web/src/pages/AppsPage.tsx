import { useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Application, DeleteApplicationCleanup } from "../api/types";
import { AppTable } from "../components/AppTable";
import { DeleteAppDialog } from "../components/DeleteAppDialog";
import { EmptyState } from "../components/EmptyState";

type AppsLocationState = { refresh?: number; created?: string };

export function AppsPage() {
  const { project = "" } = useParams<{ project: string }>();
  const location = useLocation();
  const state = (location.state ?? {}) as AppsLocationState;
  const refreshKey = state.refresh ?? 0;

  const [apps, setApps] = useState<Application[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Application | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const notice = state.created
    ? `应用「${state.created}」已创建`
    : null;
  const readyCount = apps.filter((app) => app.ready).length;
  const syncedCount = apps.filter((app) => app.synced).length;
  const failedCount = apps.filter((app) => (app.phase ?? "").toLowerCase().includes("fail")).length;
  const routedCount = apps.filter((app) => Boolean(app.url || app.route?.hosts?.length)).length;

  useEffect(() => {
    if (!project) return;
    setLoading(true);
    setError(null);
    api
      .listApplications(project)
      .then(setApps)
      .catch((e) =>
        setError(e instanceof ApiError ? e.message : "加载失败")
      )
      .finally(() => setLoading(false));
  }, [project, refreshKey]);

  const closeDelete = () => {
    if (deleteBusy) return;
    setDeleteTarget(null);
    setDeleteError(null);
  };

  const handleDeleteConfirm = async (cleanup: DeleteApplicationCleanup) => {
    if (!deleteTarget || !project) return;
    setDeleteBusy(true);
    setDeleteError(null);
    try {
      await api.deleteApplication(project, deleteTarget.name, { cleanup });
      setDeleteTarget(null);
      setApps((prev) => prev.filter((a) => a.name !== deleteTarget.name));
    } catch (e) {
      setDeleteError(e instanceof ApiError ? e.message : "删除失败");
    } finally {
      setDeleteBusy(false);
    }
  };

  return (
    <div className="apps-page">
      <div className="page-header">
        <div>
          <h1>应用 · {project}</h1>
          <p className="muted">管理 HTTP 应用、GitOps 同步、运行状态和访问地址。</p>
        </div>
        <div className="page-header-actions">
          <Link
            to={`/projects/${project}/apps/new`}
            className="btn-primary"
          >
            新建应用
          </Link>
          <Link to="/projects" className="btn-secondary">
            返回项目
          </Link>
        </div>
      </div>

      {notice && <p className="form-success">{notice}</p>}
      {loading && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && apps.length > 0 && (
        <div className="app-summary-grid" aria-label="应用概览">
          <div className="app-summary-card">
            <span className="app-summary-label">应用总数</span>
            <strong>{apps.length}</strong>
          </div>
          <div className="app-summary-card app-summary-card--ok">
            <span className="app-summary-label">就绪</span>
            <strong>{readyCount}</strong>
          </div>
          <div className="app-summary-card app-summary-card--neutral">
            <span className="app-summary-label">已同步</span>
            <strong>{syncedCount}</strong>
          </div>
          <div className="app-summary-card app-summary-card--warn">
            <span className="app-summary-label">有访问地址</span>
            <strong>{routedCount}</strong>
          </div>
          {failedCount > 0 && (
            <div className="app-summary-card app-summary-card--err">
              <span className="app-summary-label">异常</span>
              <strong>{failedCount}</strong>
            </div>
          )}
        </div>
      )}

      {!loading && !error && apps.length === 0 && (
        <EmptyState
          title="暂无应用"
          description="创建 HTTP 应用并配置 Git 源码与访问域名。"
          action={
            <Link
              to={`/projects/${project}/apps/new`}
              className="btn-primary"
            >
              新建应用
            </Link>
          }
        />
      )}

      {!loading && !error && apps.length > 0 && (
        <AppTable
          project={project}
          apps={apps}
          onDelete={(app) => {
            setDeleteError(null);
            setDeleteTarget(app);
          }}
        />
      )}

      <DeleteAppDialog
        key={deleteTarget?.name ?? "closed"}
        appName={deleteTarget?.name ?? ""}
        open={deleteTarget !== null}
        busy={deleteBusy}
        error={deleteError}
        onClose={closeDelete}
        onConfirm={handleDeleteConfirm}
      />
    </div>
  );
}
