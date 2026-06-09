import { Link } from "react-router-dom";
import type { Application } from "../api/types";
import { buildLabel, phaseLabel } from "../utils/labels";

/** Shown when the application or latest build is in a failed state. */
export function DeployFailureAlert({
  app,
  project,
  appName,
}: {
  app: Application;
  project: string;
  appName: string;
}) {
  const failed =
    app.phase === "Failed" || app.build === "Failed";
  if (!failed) return null;

  return (
    <div className="alert alert--err" role="alert">
      <strong>部署未成功</strong>
      <p>
        运行阶段：{phaseLabel(app.phase)}
        {app.build ? ` · 构建：${buildLabel(app.build)}` : ""}
      </p>
      <p>
        <Link to={`/projects/${project}/apps/${appName}/builds`}>
          查看构建记录 →
        </Link>
      </p>
    </div>
  );
}
