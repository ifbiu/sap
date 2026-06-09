import { FormEvent, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Application, CreateScheduleRequest } from "../api/types";

const NAME_RE = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$/;
type TriggerType = "Cron" | "Once" | "Times";

function splitLines(value: string): string[] | undefined {
  const out = value
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);
  return out.length > 0 ? out : undefined;
}

function envLines(value: string) {
  return value
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const idx = line.indexOf("=");
      if (idx < 0) return { name: line };
      return { name: line.slice(0, idx).trim(), value: line.slice(idx + 1) };
    });
}

export function NewSchedulePage() {
  const { project = "" } = useParams<{ project: string }>();
  const navigate = useNavigate();
  const [apps, setApps] = useState<Application[]>([]);
  const [name, setName] = useState("");
  const [triggerType, setTriggerType] = useState<TriggerType>("Cron");
  const [cron, setCron] = useState("0 2 * * *");
  const [runAt, setRunAt] = useState("");
  const [runTimes, setRunTimes] = useState("");
  const [timezone, setTimezone] = useState("Asia/Shanghai");
  const [mode, setMode] = useState<"image" | "application">("image");
  const [applicationRef, setApplicationRef] = useState("");
  const [image, setImage] = useState("");
  const [command, setCommand] = useState("");
  const [args, setArgs] = useState("");
  const [env, setEnv] = useState("");
  const [timeoutSeconds, setTimeoutSeconds] = useState("3600");
  const [parallelism, setParallelism] = useState("1");
  const [backoffLimit, setBackoffLimit] = useState("2");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!project) return;
    api.listApplications(project).then(setApps).catch(() => setApps([]));
  }, [project]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("请填写任务名称");
      return;
    }
    if (!NAME_RE.test(trimmed)) {
      setError("任务名称须为小写字母、数字与连字符");
      return;
    }
    if (triggerType === "Cron" && !cron.trim()) {
      setError("请填写 cron 表达式");
      return;
    }
    if (triggerType === "Once" && !runAt.trim()) {
      setError("请选择一次性执行时间");
      return;
    }
    if (triggerType === "Times" && (splitLines(runTimes)?.length ?? 0) === 0) {
      setError("请填写至少一个执行时间");
      return;
    }
    if (mode === "image" && !image.trim()) {
      setError("请填写 worker 镜像");
      return;
    }
    if (mode === "application" && !applicationRef) {
      setError("请选择要继承镜像的应用");
      return;
    }

    const body: CreateScheduleRequest = {
      name: trimmed,
      triggerType,
      timezone: timezone.trim() || "UTC",
      jobTemplate: {
        timeoutSeconds: Number(timeoutSeconds) || undefined,
        parallelism: Number(parallelism) || undefined,
        backoffLimit: Number(backoffLimit),
      },
    };
    if (triggerType === "Cron") {
      body.cron = cron.trim();
    } else if (triggerType === "Once") {
      body.runAt = runAt.trim();
    } else {
      body.runTimes = splitLines(runTimes);
    }
    if (mode === "application") {
      body.applicationRef = applicationRef;
    } else {
      body.template = {
        image: image.trim(),
        command: splitLines(command),
        args: splitLines(args),
        env: envLines(env),
      };
    }

    setSubmitting(true);
    setError(null);
    try {
      const created = await api.createSchedule(project, body);
      navigate(`/projects/${project}/schedules`, {
        replace: true,
        state: { refresh: Date.now(), created: created.name },
      });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "创建失败");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div>
      <div className="page-header">
        <h1>新建定时任务 · {project}</h1>
        <Link to={`/projects/${project}/schedules`} className="btn-secondary">
          返回列表
        </Link>
      </div>

      <form className="form-card form-card-wide" onSubmit={handleSubmit}>
        <label>
          任务名称 <span className="required">*</span>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="nightly-report" />
        </label>

        <fieldset className="form-fieldset">
          <legend>触发方式</legend>
          <label className="radio-line">
            <input
              type="radio"
              checked={triggerType === "Cron"}
              onChange={() => setTriggerType("Cron")}
            />
            Cron 周期执行
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={triggerType === "Once"}
              onChange={() => setTriggerType("Once")}
            />
            未来某个时间只执行一次
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={triggerType === "Times"}
              onChange={() => setTriggerType("Times")}
            />
            指定有限几个时间执行
          </label>

          <label>
            时区
            <input value={timezone} onChange={(e) => setTimezone(e.target.value)} placeholder="Asia/Shanghai" />
          </label>

          {triggerType === "Cron" && (
            <label>
              cron 表达式 <span className="required">*</span>
              <input value={cron} onChange={(e) => setCron(e.target.value)} />
            </label>
          )}
          {triggerType === "Once" && (
            <label>
              执行时间 <span className="required">*</span>
              <input type="datetime-local" value={runAt} onChange={(e) => setRunAt(e.target.value)} />
            </label>
          )}
          {triggerType === "Times" && (
            <label>
              执行时间列表 <span className="required">*</span>
              <textarea
                value={runTimes}
                onChange={(e) => setRunTimes(e.target.value)}
                placeholder={"2026-05-25T15:00\n2026-05-26T09:30"}
              />
            </label>
          )}
          <p className="muted">
            一次性和有限时间会按所选时区解释本地时间，到点后创建一次性 Kubernetes Job，不会周期重复。
          </p>
        </fieldset>

        <fieldset className="form-fieldset">
          <legend>镜像来源</legend>
          <label className="radio-line">
            <input
              type="radio"
              checked={mode === "image"}
              onChange={() => setMode("image")}
            />
            独立 worker 镜像
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={mode === "application"}
              onChange={() => setMode("application")}
            />
            继承已有应用镜像
          </label>

          {mode === "image" ? (
            <label>
              worker 镜像 <span className="required">*</span>
              <input
                value={image}
                onChange={(e) => setImage(e.target.value)}
                placeholder="harbor.candide.local/sap-myteam/worker@sha256:..."
              />
            </label>
          ) : (
            <label>
              应用
              <select value={applicationRef} onChange={(e) => setApplicationRef(e.target.value)}>
                <option value="">请选择应用</option>
                {apps.map((app) => (
                  <option key={app.name} value={app.name}>
                    {app.name}
                  </option>
                ))}
              </select>
            </label>
          )}
        </fieldset>

        {mode === "image" && (
          <fieldset className="form-fieldset">
            <legend>执行入口</legend>
            <label>
              command（每行一个）
              <textarea value={command} onChange={(e) => setCommand(e.target.value)} placeholder="./worker" />
            </label>
            <label>
              args（每行一个）
              <textarea value={args} onChange={(e) => setArgs(e.target.value)} placeholder="--report" />
            </label>
            <label>
              环境变量（KEY=VALUE，每行一个）
              <textarea value={env} onChange={(e) => setEnv(e.target.value)} placeholder="REPORT_MODE=daily" />
            </label>
          </fieldset>
        )}

        <fieldset className="form-fieldset">
          <legend>执行策略</legend>
          <div className="form-row-inline">
            <label>
              超时秒数
              <input type="number" min={1} value={timeoutSeconds} onChange={(e) => setTimeoutSeconds(e.target.value)} />
            </label>
            <label>
              并行度
              <input type="number" min={1} value={parallelism} onChange={(e) => setParallelism(e.target.value)} />
            </label>
          </div>
          <label>
            重试次数
            <input type="number" min={0} value={backoffLimit} onChange={(e) => setBackoffLimit(e.target.value)} />
          </label>
        </fieldset>

        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button className="btn-primary" type="submit" disabled={submitting}>
            {submitting ? "创建中…" : "创建定时任务"}
          </button>
          <Link to={`/projects/${project}/schedules`} className="btn-secondary">
            取消
          </Link>
        </div>
      </form>
    </div>
  );
}
