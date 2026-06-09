import { Link } from "react-router-dom";
import type { Build } from "../api/types";
import { buildLabel } from "../utils/labels";
import { sortBuildsNewestFirst, tektonPipelineRunUrl } from "../utils/builds";

function phaseVariant(phase?: string): string {
  switch (phase) {
    case "Succeeded":
      return "tag--ok";
    case "Failed":
      return "tag--err";
    case "Running":
    case "Pending":
      return "tag--warn";
    default:
      return "";
  }
}

export function BuildTable({
  builds,
  project = "",
}: {
  builds: Build[];
  project?: string;
}) {
  if (builds.length === 0) {
    return <p className="muted">暂无构建记录</p>;
  }

  const sorted = sortBuildsNewestFirst(builds);

  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            <th>构建</th>
            <th>状态</th>
            <th>Git 修订</th>
            <th>镜像</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((b) => (
            <tr
              key={b.name}
              className={b.phase === "Failed" ? "row--failed" : undefined}
            >
              <td className="mono">{b.name}</td>
              <td>
                <span className={`tag ${phaseVariant(b.phase)}`}>
                  {buildLabel(b.phase)}
                </span>
              </td>
              <td>{b.gitRevision ?? "—"}</td>
              <td className="mono">
                {b.image ? (
                  <span title={b.image}>
                    {b.image.length > 48
                      ? `${b.image.slice(0, 48)}…`
                      : b.image}
                  </span>
                ) : (
                  <span className="muted">—</span>
                )}
              </td>
              <td className="table-actions">
                {project ? (
                  <Link
                    to={`/projects/${project}/apps/${b.application}/logs?build=${encodeURIComponent(b.name)}`}
                  >
                    日志
                  </Link>
                ) : null}
                {project && tektonPipelineRunUrl(project, b.pipelineRun) ? (
                  <a
                    href={tektonPipelineRunUrl(project, b.pipelineRun)!}
                    target="_blank"
                    rel="noreferrer"
                  >
                    Tekton
                  </a>
                ) : (
                  <span className="muted">—</span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
