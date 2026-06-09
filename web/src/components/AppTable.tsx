import { Link } from "react-router-dom";
import type { Application } from "../api/types";
import { applicationPhaseLabel } from "../utils/labels";

function appPhaseTagClass(app: Application) {
  if (app.phase === "Failed") {
    return "tag--err";
  }
  if (app.phase === "Active" || (app.ready && app.synced)) {
    return "tag--ok";
  }
  if (app.phase === "Building" || app.phase === "Deploying" || app.phase === "Pending") {
    return "tag--warn";
  }
  return "tag--neutral";
}

function appAccessLabel(app: Application) {
  if (app.url) return app.url;
  const host = app.route?.hosts?.[0];
  if (host) return host;
  return "未发布访问地址";
}

function appSourceLabel(app: Application) {
  if (!app.source?.gitUrl) return "未配置 Git 源";
  const branch = app.source.branch || "默认分支";
  return `Git ${branch}`;
}

export function AppTable({
  project,
  apps,
  onDelete,
}: {
  project: string;
  apps: Application[];
  onDelete?: (app: Application) => void;
}) {
  return (
    <ul className="app-card-list">
      {apps.map((app) => {
        const accessLabel = appAccessLabel(app);
        const hasUrl = Boolean(app.url);
        return (
          <li key={app.name} className="app-card">
            <div className="app-card-main">
              <div className="app-card-title-row">
                <Link to={`/projects/${project}/apps/${app.name}`} className="app-card-title">
                  {app.name}
                </Link>
                <span className={`tag ${appPhaseTagClass(app)}`}>
                  {applicationPhaseLabel(app.phase, app.ready, app.synced)}
                </span>
                <span className={`tag ${app.ready ? "tag--ok" : "tag--warn"}`}>{app.ready ? "就绪" : "未就绪"}</span>
              </div>
              <div className="app-card-meta">
                <span>{app.runtime || "HTTP"}</span>
                <span>{appSourceLabel(app)}</span>
                <span>{app.synced ? "GitOps 已同步" : "GitOps 待同步"}</span>
                {app.build && <span>Build {app.build}</span>}
              </div>
              <div className="app-card-access">
                <span className="app-card-access-label">访问地址</span>
                {hasUrl ? (
                  <a href={app.url} target="_blank" rel="noreferrer">
                    {accessLabel}
                  </a>
                ) : (
                  <span className="muted">{accessLabel}</span>
                )}
              </div>
            </div>
            <div className="app-card-actions">
              <Link to={`/projects/${project}/apps/${app.name}`} className="btn-secondary">
                查看详情
              </Link>
              {onDelete && (
                <button
                  type="button"
                  className="link-btn link-btn-danger"
                  onClick={() => onDelete(app)}
                >
                  删除
                </button>
              )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
