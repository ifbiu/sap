import { useCallback, useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Schedule } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { scheduleStatusLabel } from "../utils/labels";

type SchedulesLocationState = { refresh?: number; created?: string };

function schedulePlan(s: Schedule): string {
  if (s.triggerType === "Once") {
    return s.runAt ? `一次性：${s.runAt}` : "一次性";
  }
  if (s.triggerType === "Times") {
    return `有限时间：${s.runTimes?.length ?? 0} 次`;
  }
  return s.cron ?? "";
}

function scheduleStatusTagClass(status?: string) {
  const value = (status ?? "").toLowerCase();
  if (value.includes("succeed") || value.includes("success")) return "tag--ok";
  if (value.includes("fail") || value.includes("error")) return "tag--err";
  if (value.includes("run") || value.includes("pending")) return "tag--warn";
  return "tag--neutral";
}

function scheduleTargetLabel(s: Schedule) {
  if (s.functionRef) return `函数 ${s.functionRef}`;
  if (s.applicationRef) return `应用 ${s.applicationRef}`;
  if (s.template?.image) return "独立镜像";
  return "未配置目标";
}

function scheduleImageLabel(s: Schedule) {
  if (s.template?.image) return s.template.image;
  if (s.applicationRef) return `继承应用 ${s.applicationRef}`;
  if (s.functionRef) return `继承函数 ${s.functionRef}`;
  return "未配置镜像";
}

export function SchedulesPage() {
  const { project = "" } = useParams<{ project: string }>();
  const location = useLocation();
  const state = (location.state ?? {}) as SchedulesLocationState;
  const [items, setItems] = useState<Schedule[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [deletingSchedule, setDeletingSchedule] = useState<string | null>(null);
  const [triggeringSchedule, setTriggeringSchedule] = useState<string | null>(null);
  const notice = state.created ? `定时任务「${state.created}」已创建` : null;
  const cronCount = items.filter((item) => (item.triggerType ?? "Cron") === "Cron").length;
  const onceCount = items.filter((item) => item.triggerType === "Once").length;
  const timesCount = items.filter((item) => item.triggerType === "Times").length;
  const failedCount = items.filter((item) => (item.lastRunStatus ?? "").toLowerCase().includes("fail")).length;

  const load = useCallback(async () => {
    if (!project) return;
    setLoading(true);
    setError(null);
    try {
      setItems(await api.listSchedules(project));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "加载失败");
    } finally {
      setLoading(false);
    }
  }, [project]);

  useEffect(() => {
    load();
  }, [load, state.refresh]);

  async function handleDelete(name: string) {
    if (!window.confirm(`确认删除定时任务「${name}」？`)) return;
    setDeletingSchedule(name);
    setError(null);
    setActionMsg(null);
    try {
      await api.deleteSchedule(project, name);
      setItems((prev) => prev.filter((s) => s.name !== name));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "删除失败");
    } finally {
      setDeletingSchedule(null);
    }
  }

  async function handleTrigger(name: string) {
    if (!window.confirm(`立即执行一次定时任务「${name}」？这会创建一个用于调试的一次性 Job。`)) return;
    setTriggeringSchedule(name);
    setError(null);
    setActionMsg(null);
    try {
      const run = await api.triggerSchedule(project, name);
      setActionMsg(`已触发一次性调试运行「${run.job}」`);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "触发执行失败");
    } finally {
      setTriggeringSchedule(null);
    }
  }

  return (
    <div className="schedules-page">
      <div className="page-header">
        <div>
          <h1>定时任务 · {project}</h1>
          <p className="muted">管理 Cron、一次性和有限时间触发的后台任务。</p>
        </div>
        <div className="page-header-actions">
          <Link to={`/projects/${project}/schedules/new`} className="btn-primary">
            新建定时任务
          </Link>
          <Link to="/projects" className="btn-secondary">
            返回项目
          </Link>
        </div>
      </div>

      {notice && <p className="form-success">{notice}</p>}
      {actionMsg && <p className="form-success">{actionMsg}</p>}
      {loading && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && items.length > 0 && (
        <div className="schedule-summary-grid" aria-label="定时任务概览">
          <div className="schedule-summary-card">
            <span className="schedule-summary-label">任务总数</span>
            <strong>{items.length}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--ok">
            <span className="schedule-summary-label">Cron</span>
            <strong>{cronCount}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--neutral">
            <span className="schedule-summary-label">一次性</span>
            <strong>{onceCount}</strong>
          </div>
          <div className="schedule-summary-card schedule-summary-card--warn">
            <span className="schedule-summary-label">有限时间</span>
            <strong>{timesCount}</strong>
          </div>
          {failedCount > 0 && (
            <div className="schedule-summary-card schedule-summary-card--err">
              <span className="schedule-summary-label">失败</span>
              <strong>{failedCount}</strong>
            </div>
          )}
        </div>
      )}

      {!loading && !error && items.length === 0 && (
        <EmptyState
          title="暂无定时任务"
          description="创建 worker 类型的定时任务，支持 Cron、一次性和有限时间触发。"
          action={
            <Link to={`/projects/${project}/schedules/new`} className="btn-primary">
              新建定时任务
            </Link>
          }
        />
      )}

      {!loading && !error && items.length > 0 && (
        <ul className="schedule-card-list">
          {items.map((s) => (
            <li key={s.name} className="schedule-card">
              <div className="schedule-card-main">
                <div className="schedule-card-title-row">
                  <Link to={`/projects/${project}/schedules/${s.name}`} className="schedule-card-title">
                    {s.name}
                  </Link>
                  <span className="tag tag--neutral">{s.triggerType || "Cron"}</span>
                  <span className={`tag ${scheduleStatusTagClass(s.lastRunStatus)}`}>
                    {scheduleStatusLabel(s.lastRunStatus)}
                  </span>
                </div>
                <div className="schedule-card-meta">
                  <span>{scheduleTargetLabel(s)}</span>
                  {s.timezone && <span>{s.timezone}</span>}
                  {s.lastScheduleTime && <span>上次调度 {s.lastScheduleTime}</span>}
                </div>
                <div className="schedule-card-plan">
                  <span className="schedule-card-plan-label">计划</span>
                  <span className="mono">{schedulePlan(s) || "未配置计划"}</span>
                </div>
                <div className="schedule-card-plan">
                  <span className="schedule-card-plan-label">镜像来源</span>
                  <span className="mono">{scheduleImageLabel(s)}</span>
                </div>
              </div>
              <div className="schedule-card-actions">
                <Link to={`/projects/${project}/schedules/${s.name}`} className="btn-secondary">
                  查看详情
                </Link>
                <button
                  type="button"
                  className="btn-secondary"
                  disabled={triggeringSchedule === s.name || deletingSchedule === s.name}
                  onClick={() => handleTrigger(s.name)}
                >
                  {triggeringSchedule === s.name ? "触发中…" : "立即执行"}
                </button>
                <button
                  type="button"
                  className="link-btn link-btn-danger"
                  disabled={deletingSchedule === s.name || triggeringSchedule === s.name}
                  onClick={() => handleDelete(s.name)}
                >
                  {deletingSchedule === s.name ? "删除中…" : "删除"}
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
