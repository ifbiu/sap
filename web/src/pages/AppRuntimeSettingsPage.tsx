import { FormEvent, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Application, ApplicationProbe } from "../api/types";

function numberValue(value?: number) {
  return value == null || value === 0 ? "" : String(value);
}

function parseOptionalInt(value: string): number | undefined {
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  const n = Number(trimmed);
  return Number.isFinite(n) ? n : undefined;
}

function probeDefaults(probe?: ApplicationProbe) {
  return {
    enabled: probe != null,
    type: probe?.type ?? "tcp",
    path: probe?.path ?? "",
    port: numberValue(probe?.port),
    initialDelaySeconds: numberValue(probe?.initialDelaySeconds),
    periodSeconds: numberValue(probe?.periodSeconds),
    timeoutSeconds: numberValue(probe?.timeoutSeconds),
    failureThreshold: numberValue(probe?.failureThreshold),
  };
}

type ProbeState = ReturnType<typeof probeDefaults>;

function probePayload(state: ProbeState): ApplicationProbe | undefined {
  if (!state.enabled) return undefined;
  return {
    type: state.type === "http" ? "http" : "tcp",
    path: state.type === "http" ? state.path.trim() || "/" : undefined,
    port: parseOptionalInt(state.port),
    initialDelaySeconds: parseOptionalInt(state.initialDelaySeconds),
    periodSeconds: parseOptionalInt(state.periodSeconds),
    timeoutSeconds: parseOptionalInt(state.timeoutSeconds),
    failureThreshold: parseOptionalInt(state.failureThreshold),
  };
}

export function AppRuntimeSettingsPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const [app, setApp] = useState<Application | null>(null);
  const [port, setPort] = useState("8080");
  const [cpu, setCPU] = useState("");
  const [memory, setMemory] = useState("");
  const [readiness, setReadiness] = useState<ProbeState>(probeDefaults());
  const [liveness, setLiveness] = useState<ProbeState>(probeDefaults());
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    if (!project || !name) return;
    setLoading(true);
    api
      .getApplication(project, name)
      .then((data) => {
        setApp(data);
        setPort(String(data.port || 8080));
        setCPU(data.resources?.cpu ?? "");
        setMemory(data.resources?.memory ?? "");
        setReadiness(probeDefaults(data.healthChecks?.readiness));
        setLiveness(probeDefaults(data.healthChecks?.liveness));
        setError(null);
      })
      .catch((err) =>
        setError(err instanceof ApiError ? err.message : "加载运行配置失败")
      )
      .finally(() => setLoading(false));
  }, [project, name]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const portNumber = Number(port);
    if (!Number.isInteger(portNumber) || portNumber <= 0 || portNumber > 65535) {
      setError("端口必须是 1-65535 之间的整数");
      return;
    }
    setSaving(true);
    setError(null);
    setMessage(null);
    try {
      const updated = await api.updateApplication(project, name, {
        port: portNumber,
        resources: { cpu: cpu.trim(), memory: memory.trim() },
        healthChecks: {
          readiness: probePayload(readiness),
          liveness: probePayload(liveness),
        },
      });
      setApp(updated);
      setMessage("运行配置已保存，应用会重新同步并生成新 Revision");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存运行配置失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div>
      <div className="page-header">
        <div>
          <h1>运行配置 · {name}</h1>
          <p className="muted breadcrumb">
            项目 <Link to={`/projects/${project}/apps`}>{project}</Link> / 应用{" "}
            <Link to={`/projects/${project}/apps/${name}`}>{name}</Link>
          </p>
        </div>
        <Link to={`/projects/${project}/apps/${name}`} className="btn-secondary">
          返回应用
        </Link>
      </div>

      {loading && <p className="muted">加载运行配置中…</p>}
      {app && (
        <form className="form-card form-card-wide runtime-settings-form" onSubmit={handleSubmit}>
          <fieldset className="form-fieldset">
            <legend>端口与资源规格</legend>
            <label>
              容器端口
              <input value={port} onChange={(e) => setPort(e.target.value)} />
              <span className="field-hint">需要和应用实际监听端口一致，例如 ckbackup 当前是 5555。</span>
            </label>
            <div className="form-row-inline">
              <label>
                CPU
                <input value={cpu} onChange={(e) => setCPU(e.target.value)} placeholder="500m" />
              </label>
              <label>
                内存
                <input value={memory} onChange={(e) => setMemory(e.target.value)} placeholder="512Mi" />
              </label>
            </div>
          </fieldset>

          <ProbeEditor title="就绪检查" state={readiness} setState={setReadiness} />
          <ProbeEditor title="存活检查" state={liveness} setState={setLiveness} />

          {error && <p className="form-error">{error}</p>}
          {message && <p className="form-success">{message}</p>}

          <div className="form-actions">
            <button type="submit" className="btn-primary" disabled={saving}>
              {saving ? "保存中…" : "保存运行配置"}
            </button>
            <Link to={`/projects/${project}/apps/${name}`} className="btn-secondary">
              取消
            </Link>
          </div>
        </form>
      )}
    </div>
  );
}

function ProbeEditor({
  title,
  state,
  setState,
}: {
  title: string;
  state: ProbeState;
  setState: (next: ProbeState) => void;
}) {
  const update = (patch: Partial<ProbeState>) => setState({ ...state, ...patch });
  return (
    <fieldset className="form-fieldset probe-settings">
      <legend>{title}</legend>
      <label className="checkbox-row">
        <input
          type="checkbox"
          checked={state.enabled}
          onChange={(e) => update({ enabled: e.target.checked })}
        />
        启用{title}
      </label>
      {state.enabled && (
        <>
          <div className="form-row-inline">
            <label>
              检查类型
              <select
                value={state.type}
                onChange={(e) => update({ type: e.target.value as ProbeState["type"] })}
              >
                <option value="tcp">TCP 端口</option>
                <option value="http">HTTP 路径</option>
              </select>
            </label>
            <label>
              检查端口
              <input
                value={state.port}
                onChange={(e) => update({ port: e.target.value })}
                placeholder="默认使用容器端口"
              />
            </label>
          </div>
          {state.type === "http" && (
            <label>
              HTTP 路径
              <input value={state.path} onChange={(e) => update({ path: e.target.value })} placeholder="/healthz" />
            </label>
          )}
          <div className="form-row-inline">
            <label>
              初始延迟秒数
              <input value={state.initialDelaySeconds} onChange={(e) => update({ initialDelaySeconds: e.target.value })} placeholder="0" />
            </label>
            <label>
              周期秒数
              <input value={state.periodSeconds} onChange={(e) => update({ periodSeconds: e.target.value })} placeholder="10" />
            </label>
          </div>
          <div className="form-row-inline">
            <label>
              超时秒数
              <input value={state.timeoutSeconds} onChange={(e) => update({ timeoutSeconds: e.target.value })} placeholder="1" />
            </label>
            <label>
              失败阈值
              <input value={state.failureThreshold} onChange={(e) => update({ failureThreshold: e.target.value })} placeholder="3" />
            </label>
          </div>
        </>
      )}
    </fieldset>
  );
}
