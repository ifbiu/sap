import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Application, SourceStatus } from "../api/types";
import { AppRecentOperations } from "../components/AppRecentOperations";
import { ApplicationStatusBadges } from "../components/StatusBadge";
import { DeployFailureAlert } from "../components/DeployFailureAlert";
import { SourceStatusBanner } from "../components/SourceStatusBanner";
import { applicationPhaseLabel } from "../utils/labels";

const POLL_IDLE_MS = 5000;
const POLL_ACTIVE_MS = 3000;

function isActivePhase(phase?: string) {
  return (
    phase === "Building" ||
    phase === "Deploying" ||
    phase === "Pending"
  );
}

export function AppDetailPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const navigate = useNavigate();
  const [app, setApp] = useState<Application | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [deploying, setDeploying] = useState(false);
  const [deployMsg, setDeployMsg] = useState<string | null>(null);
  const [deployErr, setDeployErr] = useState<string | null>(null);
  const [sourceStatus, setSourceStatus] = useState<SourceStatus | null>(null);

  const load = useCallback(async () => {
    if (!project || !name) return;
    try {
      const data = await api.getApplication(project, name);
      setApp(data);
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
  }, [load]);

  useEffect(() => {
    const ms =
      deploying || isActivePhase(app?.phase) ? POLL_ACTIVE_MS : POLL_IDLE_MS;
    const id = window.setInterval(load, ms);
    return () => window.clearInterval(id);
  }, [load, deploying, app?.phase]);

  const loadSourceStatus = useCallback(async () => {
    if (!project || !name) return;
    try {
      setSourceStatus(await api.getSourceStatus(project, name));
    } catch {
      setSourceStatus(null);
    }
  }, [project, name]);

  useEffect(() => {
    loadSourceStatus();
    const id = window.setInterval(loadSourceStatus, POLL_IDLE_MS);
    return () => window.clearInterval(id);
  }, [loadSourceStatus]);

  const canDeploy = sourceStatus == null || sourceStatus.ready;

  async function handleDeploy() {
    if (!project || !name || !app) return;
    if (sourceStatus && !sourceStatus.ready) {
      setDeployErr(
        [sourceStatus.message, sourceStatus.hint].filter(Boolean).join(" ")
      );
      return;
    }
    setDeploying(true);
    setDeployErr(null);
    setDeployMsg(null);
    try {
      const revision = app.source?.branch?.trim() || undefined;
      const build = await api.createBuild(project, name, {
        gitRevision: revision,
      });
      setDeployMsg(`已触发构建「${build.name}」`);
      await load();
      navigate(`/projects/${project}/apps/${name}/builds`, {
        state: { created: build.name },
      });
    } catch (e) {
      setDeployErr(e instanceof ApiError ? e.message : "触发部署失败");
    } finally {
      setDeploying(false);
    }
  }

  return (
    <div>
      <div className="page-header">
        <h1>{name}</h1>
        <div className="page-header-actions">
          <button
            type="button"
            className="btn-primary"
            disabled={deploying || loading || !canDeploy}
            title={
              !canDeploy && sourceStatus
                ? sourceStatus.message
                : undefined
            }
            onClick={handleDeploy}
          >
            {deploying ? "部署中…" : "部署"}
          </button>
          <Link
            to={`/projects/${project}/apps/${name}/logs`}
            className="btn-secondary"
          >
            查看日志
          </Link>
          <Link
            to={`/projects/${project}/apps/${name}/builds`}
            className="btn-secondary"
          >
            构建记录
          </Link>
          <Link
            to={`/projects/${project}/apps/${name}/configs`}
            className="btn-secondary"
          >
            配置文件
          </Link>
          <Link
            to={`/projects/${project}/apps/${name}/settings`}
            className="btn-secondary"
          >
            运行配置
          </Link>
          <Link
            to={`/projects/${project}/operations`}
            className="btn-secondary"
          >
            运行记录
          </Link>
          <Link
            to={`/projects/${project}/apps`}
            className="btn-secondary"
          >
            返回列表
          </Link>
        </div>
      </div>

      <p className="muted breadcrumb">
        项目 <Link to={`/projects/${project}/apps`}>{project}</Link>
      </p>

      {deployMsg && <p className="form-success">{deployMsg}</p>}
      {deployErr && <p className="form-error">{deployErr}</p>}

      {loading && !app && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {sourceStatus && <SourceStatusBanner status={sourceStatus} />}

      {app && (
        <>
          <DeployFailureAlert app={app} project={project} appName={name} />

          <ApplicationStatusBadges
            phase={app.phase}
            build={app.build}
            ready={app.ready}
            synced={app.synced}
          />

          {(isActivePhase(app.phase) || deploying) && (
            <p className="muted detail-hint">
              部署进行中，每 {POLL_ACTIVE_MS / 1000} 秒刷新状态…
            </p>
          )}

          <dl className="detail-list">
            <dt>运行阶段</dt>
            <dd>{applicationPhaseLabel(app.phase, app.ready, app.synced)}</dd>
            <dt>访问地址</dt>
            <dd>
              {app.url ? (
                <a href={app.url} target="_blank" rel="noreferrer">
                  {app.url}
                </a>
              ) : (
                <span className="muted">尚未就绪</span>
              )}
            </dd>
            {app.image && (
              <>
                <dt>镜像</dt>
                <dd className="mono">{app.image}</dd>
              </>
            )}
            {app.source?.gitUrl && (
              <>
                <dt>源码仓库</dt>
                <dd className="mono">{app.source.gitUrl}</dd>
                <dt>分支</dt>
                <dd>{app.source.branch ?? "main"}</dd>
              </>
            )}
            <dt>容器端口</dt>
            <dd>{app.port ?? 8080}</dd>
            {app.resources && (app.resources.cpu || app.resources.memory) && (
              <>
                <dt>资源规格</dt>
                <dd>
                  CPU {app.resources.cpu || "默认"} / 内存{" "}
                  {app.resources.memory || "默认"}
                </dd>
              </>
            )}
            {app.route?.hosts && app.route.hosts.length > 0 && (
              <>
                <dt>自定义域名</dt>
                <dd>{app.route.hosts.join(", ")}</dd>
              </>
            )}
            {app.scaling && (
              <>
                <dt>扩缩容</dt>
                <dd>
                  最小 {app.scaling.minScale ?? 0} / 最大{" "}
                  {app.scaling.maxScale ?? "—"}
                </dd>
              </>
            )}
          </dl>

          <AppRecentOperations project={project} appName={name} />
        </>
      )}
    </div>
  );
}
