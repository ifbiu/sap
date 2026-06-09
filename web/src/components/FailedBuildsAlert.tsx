import { useMemo } from "react";
import type { Build } from "../api/types";
import { buildLabel } from "../utils/labels";
import { sortBuildsNewestFirst, tektonPipelineRunUrl } from "../utils/builds";

function BuildFailureLine({
  build,
  project,
}: {
  build: Build;
  project: string;
}) {
  const tekton = tektonPipelineRunUrl(project, build.pipelineRun);
  return (
    <div className="failed-build-line">
      <span className="mono">{build.name}</span>
      <span className="failed-build-line__sep">—</span>
      <span>{buildLabel(build.phase)}</span>
      {tekton && (
        <a
          className="failed-build-line__link"
          href={tekton}
          target="_blank"
          rel="noreferrer"
        >
          Tekton 详情
        </a>
      )}
    </div>
  );
}

/** 仅突出最近一次失败；其余折叠，点击展开。 */
export function FailedBuildsAlert({
  builds,
  project,
}: {
  builds: Build[];
  project: string;
}) {
  const failed = useMemo(
    () => sortBuildsNewestFirst(builds.filter((b) => b.phase === "Failed")),
    [builds]
  );

  if (failed.length === 0) return null;

  const [latest, ...older] = failed;

  return (
    <div className="alert alert--err failed-builds-alert" role="alert">
      <strong>
        {failed.length === 1 ? "构建失败" : "最近一次构建失败"}
      </strong>
      <BuildFailureLine build={latest} project={project} />

      {older.length > 0 && (
        <details className="failed-builds-alert__history">
          <summary>
            另有 {older.length} 条历史失败构建（点击展开）
          </summary>
          <ul className="alert-list failed-builds-alert__list">
            {older.map((b) => (
              <li key={b.name}>
                <BuildFailureLine build={b} project={project} />
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
