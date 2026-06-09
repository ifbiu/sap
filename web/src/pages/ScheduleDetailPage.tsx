import { FormEvent, useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { PatchScheduleRequest, Schedule } from "../api/types";
import { ScheduleStatusBadges } from "../components/StatusBadge";

const POLL_MS = 5000;

function splitLines(value: string): string[] | undefined {
  const out = value
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);
  return out.length > 0 ? out : undefined;
}

function schedulePlan(schedule: Schedule): string {
  if (schedule.triggerType === "Once") {
    return schedule.runAt ?? "一次性";
  }
  if (schedule.triggerType === "Times") {
    return (schedule.runTimes ?? []).join("\n");
  }
  return schedule.cron ?? "";
}

export function ScheduleDetailPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const navigate = useNavigate();
  const [schedule, setSchedule] = useState<Schedule | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [cron, setCron] = useState("");
  const [runAt, setRunAt] = useState("");
  const [runTimes, setRunTimes] = useState("");
  const [timezone, setTimezone] = useState("");
  const [image, setImage] = useState("");
  const [command, setCommand] = useState("");
  const [args, setArgs] = useState("");

  const load = useCallback(async () => {
    if (!project || !name) return;
    try {
      const data = await api.getSchedule(project, name);
      setSchedule(data);
      setCron(data.cron ?? "");
      setRunAt(data.runAt ?? "");
      setRunTimes((data.runTimes ?? []).join("\n"));
      setTimezone(data.timezone ?? "UTC");
      setImage(data.template?.image ?? "");
      setCommand((data.template?.command ?? []).join("\n"));
      setArgs((data.template?.args ?? []).join("\n"));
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
    const id = window.setInterval(load, POLL_MS);
    return () => window.clearInterval(id);
  }, [load]);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (!schedule) return;
    const body: PatchScheduleRequest = {
      triggerType: schedule.triggerType ?? "Cron",
      timezone: timezone.trim() || "UTC",
    };
    if ((schedule.triggerType ?? "Cron") === "Cron") {
      body.cron = cron.trim();
    } else if (schedule.triggerType === "Once") {
      body.runAt = runAt.trim();
    } else {
      body.runTimes = splitLines(runTimes);
    }
    if (schedule.template?.image) {
      body.template = {
        ...schedule.template,
        image: image.trim(),
        command: splitLines(command),
        args: splitLines(args),
      };
    }
    setSaving(true);
    setError(null);
    try {
      setSchedule(await api.patchSchedule(project, name, body));
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "保存失败");
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete() {
    if (!window.confirm(`确认删除定时任务「${name}」？`)) return;
    try {
      await api.deleteSchedule(project, name);
      navigate(`/projects/${project}/schedules`, { replace: true });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "删除失败");
    }
  }

  return (
    <div>
      <div className="page-header">
        <h1>定时任务 · {name}</h1>
        <div className="page-header-actions">
          <Link to={`/projects/${project}/schedules/${name}/logs`} className="btn-secondary">
            查看日志
          </Link>
          <button type="button" className="btn-danger" onClick={handleDelete}>
            删除
          </button>
          <Link to={`/projects/${project}/schedules`} className="btn-secondary">
            返回列表
          </Link>
        </div>
      </div>

      <p className="muted breadcrumb">
        项目 <Link to={`/projects/${project}/schedules`}>{project}</Link>
      </p>

      {loading && !schedule && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {schedule && (
        <>
          <ScheduleStatusBadges
            status={schedule.lastRunStatus}
            lastScheduleTime={schedule.lastScheduleTime}
          />

          {schedule.lastRunMessage && (
            <p className="muted detail-hint">{schedule.lastRunMessage}</p>
          )}

          <dl className="detail-list">
            <dt>计划</dt>
            <dd className="mono">{schedulePlan(schedule)}</dd>
            <dt>时区</dt>
            <dd>{schedule.timezone ?? "UTC"}</dd>
            <dt>镜像来源</dt>
            <dd>
              {schedule.template?.image ? (
                <span className="mono">{schedule.template.image}</span>
              ) : schedule.applicationRef ? (
                `继承应用 ${schedule.applicationRef}`
              ) : (
                "未配置"
              )}
            </dd>
          </dl>

          <form className="form-card form-card-wide" onSubmit={handleSave}>
            <fieldset className="form-fieldset">
              <legend>编辑计划</legend>
              <div className="form-row-inline">
                {(schedule.triggerType ?? "Cron") === "Cron" && (
                  <label>
                    cron 表达式
                    <input value={cron} onChange={(e) => setCron(e.target.value)} />
                  </label>
                )}
                {schedule.triggerType === "Once" && (
                  <label>
                    执行时间
                    <input value={runAt} onChange={(e) => setRunAt(e.target.value)} />
                  </label>
                )}
                <label>
                  时区
                  <input value={timezone} onChange={(e) => setTimezone(e.target.value)} />
                </label>
              </div>
              {schedule.triggerType === "Times" && (
                <label>
                  执行时间列表（每行一个）
                  <textarea value={runTimes} onChange={(e) => setRunTimes(e.target.value)} />
                </label>
              )}
              {schedule.template?.image && (
                <>
                  <label>
                    worker 镜像
                    <input value={image} onChange={(e) => setImage(e.target.value)} />
                  </label>
                  <label>
                    command（每行一个）
                    <textarea value={command} onChange={(e) => setCommand(e.target.value)} />
                  </label>
                  <label>
                    args（每行一个）
                    <textarea value={args} onChange={(e) => setArgs(e.target.value)} />
                  </label>
                </>
              )}
            </fieldset>
            <div className="form-actions">
              <button className="btn-primary" type="submit" disabled={saving}>
                {saving ? "保存中…" : "保存"}
              </button>
            </div>
          </form>
        </>
      )}
    </div>
  );
}
