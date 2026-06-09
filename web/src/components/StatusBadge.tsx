import {
  applicationPhaseLabel,
  buildLabel,
  readyLabel,
  scheduleStatusLabel,
  syncedLabel,
} from "../utils/labels";

type Variant = "ok" | "warn" | "err" | "neutral";

function variantForBool(value: boolean): Variant {
  return value ? "ok" : "warn";
}

function variantForApplicationPhase(
  phase: string | undefined,
  ready: boolean,
  synced: boolean
): Variant {
  if (phase === "Failed") return "err";
  if (phase === "Building" || phase === "Pending") return "warn";
  if (phase === "Active" || (ready && synced)) return "ok";
  if (phase === "Deploying") return "warn";
  return "neutral";
}

function variantForBuild(build?: string): Variant {
  switch (build) {
    case "Succeeded":
      return "ok";
    case "Failed":
      return "err";
    case "Running":
    case "Pending":
      return "warn";
    default:
      return "neutral";
  }
}

function variantForScheduleStatus(status?: string): Variant {
  switch (status) {
    case "Succeeded":
      return "ok";
    case "Failed":
      return "err";
    case "Running":
      return "warn";
    default:
      return "neutral";
  }
}

export function StatusBadge({
  title,
  value,
  variant = "neutral",
}: {
  title: string;
  value: string;
  variant?: Variant;
}) {
  return (
    <div className={`status-badge status-badge--${variant}`}>
      <span className="status-badge-title">{title}</span>
      <span className="status-badge-value">{value}</span>
    </div>
  );
}

export function ScheduleStatusBadges({
  status,
  lastScheduleTime,
}: {
  status?: string;
  lastScheduleTime?: string;
}) {
  return (
    <div className="status-badge-row">
      <StatusBadge
        title="上次执行"
        value={scheduleStatusLabel(status)}
        variant={variantForScheduleStatus(status)}
      />
      <StatusBadge
        title="执行时间"
        value={lastScheduleTime ? new Date(lastScheduleTime).toLocaleString() : "暂无"}
      />
    </div>
  );
}

export function ApplicationStatusBadges({
  phase,
  build,
  ready,
  synced,
}: {
  phase?: string;
  build?: string;
  ready: boolean;
  synced: boolean;
}) {
  return (
    <div className="status-badge-row">
      <StatusBadge
        title="运行阶段"
        value={applicationPhaseLabel(phase, ready, synced)}
        variant={variantForApplicationPhase(phase, ready, synced)}
      />
      <StatusBadge
        title="构建"
        value={buildLabel(build)}
        variant={variantForBuild(build)}
      />
      <StatusBadge
        title="就绪"
        value={readyLabel(ready)}
        variant={variantForBool(ready)}
      />
      <StatusBadge
        title="配置同步"
        value={syncedLabel(synced)}
        variant={variantForBool(synced)}
      />
    </div>
  );
}
