/** User-facing labels — avoid raw Knative/Kubernetes terminology in the UI. */

const PHASE_LABELS: Record<string, string> = {
  Active: "运行中",
  Building: "构建中",
  Deploying: "部署中",
  Failed: "失败",
  Pending: "等待中",
};

const BUILD_LABELS: Record<string, string> = {
  Pending: "等待构建",
  Running: "构建进行中",
  Succeeded: "构建成功",
  Failed: "构建失败",
};

export function phaseLabel(phase?: string): string {
  if (!phase) return "未知";
  return PHASE_LABELS[phase] ?? phase;
}

export function applicationPhaseLabel(
  phase?: string,
  ready?: boolean,
  synced?: boolean
): string {
  if (phase === "Building") return PHASE_LABELS.Building;
  if (phase === "Failed") return PHASE_LABELS.Failed;
  if (phase === "Active" || (ready && synced)) return PHASE_LABELS.Active;
  if (phase === "Deploying") {
    if (synced === false) return "配置同步中";
    if (synced && ready === false) return "服务启动中";
  }
  return phaseLabel(phase);
}

export function buildLabel(build?: string): string {
  if (!build) return "无";
  return BUILD_LABELS[build] ?? build;
}

export function readyLabel(ready: boolean): string {
  return ready ? "就绪" : "未就绪";
}

export function syncedLabel(synced: boolean): string {
  return synced ? "已同步" : "待同步";
}

const SCHEDULE_STATUS_LABELS: Record<string, string> = {
  Running: "执行中",
  Succeeded: "成功",
  Failed: "失败",
  Unknown: "等待执行",
};

export function scheduleStatusLabel(status?: string): string {
  if (!status) return "等待执行";
  return SCHEDULE_STATUS_LABELS[status] ?? status;
}

const OPERATION_PHASE_LABELS: Record<string, string> = {
  Pending: "等待中",
  Submitted: "已提交",
  Running: "运行中",
  Succeeded: "成功",
  Failed: "失败",
  Error: "异常",
  Timeout: "超时",
  Canceled: "已取消",
};

export function operationPhaseLabel(phase?: string): string {
  if (!phase) return "等待中";
  return OPERATION_PHASE_LABELS[phase] ?? phase;
}

const OPERATION_TYPE_LABELS: Record<string, string> = {
  "clickhouse-backup": "ClickHouse 备份",
  "clickhouse-restore": "ClickHouse 恢复",
};

export function operationTypeLabel(operationType?: string): string {
  if (!operationType) return "未知";
  return OPERATION_TYPE_LABELS[operationType] ?? operationType;
}

const BUSINESS_STATUS_LABELS: Record<string, string> = {
  pending: "待执行",
  processing: "执行中",
  completed: "已完成",
  failed: "失败",
  timeout: "超时",
  canceled: "已取消",
};

export function businessStatusLabel(status?: string): string {
  if (!status) return "—";
  const key = status.toLowerCase();
  return BUSINESS_STATUS_LABELS[key] ?? status;
}
