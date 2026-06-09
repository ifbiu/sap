import type { SourceStatus } from "../api/types";

export function SourceStatusBanner({ status }: { status: SourceStatus }) {
  if (status.ready && status.phase === "ready") {
    return (
      <div className="alert alert--ok" role="status">
        <strong>{status.message}</strong>
        {status.hint && <p>{status.hint}</p>}
      </div>
    );
  }

  const klass =
    status.phase === "unconfigured" || status.phase === "branch_warn"
      ? "alert--warn"
      : "alert--err";

  return (
    <div className={`alert ${klass}`} role="alert">
      <strong>{status.message}</strong>
      {status.hint && <p>{status.hint}</p>}
      {status.gitlabWebUrl && status.phase === "not_found" && (
        <p>
          <a href={status.gitlabWebUrl} target="_blank" rel="noreferrer">
            在 GitLab 创建项目 →
          </a>
        </p>
      )}
      {status.gitUrl && (
        <p className="mono muted">
          {status.gitUrl}
          {status.branch ? ` @ ${status.branch}` : ""}
        </p>
      )}
    </div>
  );
}
