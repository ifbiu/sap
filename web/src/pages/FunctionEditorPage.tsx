import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type {
  Build,
  DeleteFunctionCleanup,
  FunctionResource,
  LogsLink,
  PublishFunctionResponse,
  Schedule,
  SaveFunctionWorkspaceResponse,
  StartFunctionWorkspaceResponse,
  SyncFunctionWorkspaceResponse,
} from "../api/types";
import { DeleteFunctionDialog } from "../components/DeleteFunctionDialog";

function formatClock(date: Date) {
  return date.toLocaleTimeString("zh-CN", { hour12: false });
}

function buildPhaseTagClass(phase?: string) {
  const value = (phase ?? "").toLowerCase();
  if (value.includes("succeed") || value.includes("complete") || value.includes("ready")) {
    return "tag--ok";
  }
  if (value.includes("fail") || value.includes("error")) {
    return "tag--err";
  }
  if (value.includes("run") || value.includes("build") || value.includes("pending")) {
    return "tag--warn";
  }
  return "";
}

function argoApplicationUrl(project: string, name: string) {
  const appName = `sap-${project}-${name}`;
  return `http://argo.candide.local/applications/argocd/${encodeURIComponent(appName)}`;
}

export function FunctionEditorPage() {
  const { project = "", name = "" } = useParams<{ project: string; name: string }>();
  const navigate = useNavigate();
  const [fn, setFn] = useState<FunctionResource | null>(null);
  const [workspace, setWorkspace] = useState<StartFunctionWorkspaceResponse | null>(null);
  const [saved, setSaved] = useState<SaveFunctionWorkspaceResponse | null>(null);
  const [synced, setSynced] = useState<SyncFunctionWorkspaceResponse | null>(null);
  const [published, setPublished] = useState<PublishFunctionResponse | null>(null);
  const [schedule, setSchedule] = useState<Schedule | null>(null);
  const [builds, setBuilds] = useState<Build[]>([]);
  const [logsLink, setLogsLink] = useState<LogsLink | null>(null);
  const [scheduleName, setScheduleName] = useState("");
  const [scheduleCron, setScheduleCron] = useState("*/5 * * * *");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [buildingMain, setBuildingMain] = useState(false);
  const [refreshingBuilds, setRefreshingBuilds] = useState(false);
  const [lastBuildRefresh, setLastBuildRefresh] = useState<Date | null>(null);
  const [creatingSchedule, setCreatingSchedule] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const sourceBranch = fn?.source.branch?.trim();
  const branchLabel = sourceBranch || "默认分支";

  const start = useCallback(async () => {
    if (!project || !name) return;
    setLoading(true);
    setError(null);
    try {
      const [fnData, ws, buildData, linkData] = await Promise.all([
        api.getFunction(project, name),
        api.startFunctionWorkspace(project, name),
        api.listFunctionBuilds(project, name),
        api.getFunctionLogsLink(project, name),
      ]);
      setFn(fnData);
      setWorkspace(ws);
      setBuilds(buildData);
      setLogsLink(linkData);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "启动工作区失败");
    } finally {
      setLoading(false);
    }
  }, [project, name]);

  const refreshBuildStatus = useCallback(
    async (manual = false) => {
      if (!project || !name) return;
      if (manual) {
        setRefreshingBuilds(true);
        setError(null);
      }
      try {
        const [fnData, buildData, linkData] = await Promise.all([
          api.getFunction(project, name),
          api.listFunctionBuilds(project, name),
          api.getFunctionLogsLink(project, name),
        ]);
        setFn(fnData);
        setBuilds(buildData);
        setLogsLink(linkData);
        setLastBuildRefresh(new Date());
      } catch (e) {
        if (manual) {
          setError(e instanceof ApiError ? e.message : "刷新构建状态失败");
        }
      } finally {
        if (manual) {
          setRefreshingBuilds(false);
        }
      }
    },
    [project, name]
  );

  useEffect(() => {
    start();
  }, [start]);

  useEffect(() => {
    if (!workspace || workspace.status === "Ready" || loading) return;
    const timer = window.setTimeout(() => {
      void start();
    }, 3000);
    return () => window.clearTimeout(timer);
  }, [loading, start, workspace]);

  useEffect(() => {
    if (!project || !name) return;
    const timer = window.setInterval(() => {
      void refreshBuildStatus(false);
    }, 5000);
    return () => window.clearInterval(timer);
  }, [project, name, refreshBuildStatus]);

  const save = async () => {
    if (!project || !name) return;
    setSaving(true);
    setError(null);
    try {
      const result = await api.saveFunctionWorkspace(project, name, {
        message: `sap: save function ${name}`,
      });
      setSaved(result);
      setSynced(null);
      const [fnData, buildData, linkData] = await Promise.all([
        api.getFunction(project, name),
        api.listFunctionBuilds(project, name),
        api.getFunctionLogsLink(project, name),
      ]);
      setFn(fnData);
      setBuilds(buildData);
      setLogsLink(linkData);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "保存工作区失败");
    } finally {
      setSaving(false);
    }
  };

  const publish = async () => {
    if (!project || !name) return;
    setPublishing(true);
    setError(null);
    try {
      const result = await api.publishFunction(project, name, {
        message: `sap: publish function ${name}`,
        runtime: fn?.runtime ?? "http",
      });
      setPublished(result);
      const [fnData, buildData, linkData] = await Promise.all([
        api.getFunction(project, name),
        api.listFunctionBuilds(project, name),
        api.getFunctionLogsLink(project, name),
      ]);
      setFn(fnData);
      setBuilds(buildData);
      setLogsLink(linkData);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "发布函数失败");
    } finally {
      setPublishing(false);
    }
  };

  const syncFromGitBranch = async () => {
    if (!project || !name) return;
    if (!window.confirm(`确认用 Git ${branchLabel} 覆盖当前 OpenVSCode 工作区？未保存到 Git 的编辑内容会丢失。`)) {
      return;
    }
    setSyncing(true);
    setError(null);
    setSaved(null);
    setSynced(null);
    try {
      const synced = await api.syncFunctionWorkspace(project, name, sourceBranch);
      const [fnData, buildData, linkData] = await Promise.all([
        api.getFunction(project, name),
        api.listFunctionBuilds(project, name),
        api.getFunctionLogsLink(project, name),
      ]);
      setFn(fnData);
      setBuilds(buildData);
      setLogsLink(linkData);
      setWorkspace((prev) => (prev ? { ...prev, status: synced.restarted ? "Starting" : prev.status } : prev));
      setSynced(synced);
      void start();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "从 Git 同步工作区失败");
    } finally {
      setSyncing(false);
    }
  };

  const buildFromGitBranch = async () => {
    if (!project || !name) return;
    setBuildingMain(true);
    setError(null);
    try {
      const build = await api.triggerFunctionBuild(project, name, sourceBranch);
      setBuilds((prev) => [build, ...prev.filter((item) => item.name !== build.name)]);
      setFn(await api.getFunction(project, name));
      setLastBuildRefresh(new Date());
      setPublished(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "从 Git 分支触发构建失败");
    } finally {
      setBuildingMain(false);
    }
  };

  const createSchedule = async () => {
    if (!project || !name) return;
    setCreatingSchedule(true);
    setError(null);
    try {
      const result = await api.createFunctionSchedule(project, name, {
        name: scheduleName || `${name}-cron`,
        triggerType: "Cron",
        cron: scheduleCron,
        timezone: "Asia/Shanghai",
      });
      setSchedule(result);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "创建定时触发失败");
    } finally {
      setCreatingSchedule(false);
    }
  };

  const deleteFunction = async (cleanup: DeleteFunctionCleanup) => {
    if (!project || !name) return;
    setDeleteBusy(true);
    setDeleteError(null);
    try {
      await api.deleteFunction(project, name, { cleanup });
      navigate(`/projects/${project}/functions`, {
        state: { refresh: Date.now() },
        replace: true,
      });
    } catch (e) {
      setDeleteError(e instanceof ApiError ? e.message : "删除函数失败");
    } finally {
      setDeleteBusy(false);
    }
  };

  return (
    <div className="function-editor-page">
      <div className="page-header">
        <div>
          <h1>函数编辑器 · {name}</h1>
          <p className="muted">
            {fn ? `${fn.language} / ${fn.runtime} / ${fn.entrypoint ?? "未设置入口"}` : "Web VSCode 工作区"}
          </p>
        </div>
        <div className="page-header-actions">
          <button type="button" className="btn-secondary" onClick={syncFromGitBranch} disabled={syncing || loading}>
            {syncing ? "同步中…" : `从 Git ${branchLabel} 同步`}
          </button>
          <button type="button" className="btn-secondary" onClick={buildFromGitBranch} disabled={buildingMain || publishing}>
            {buildingMain ? "构建已提交…" : `从 ${branchLabel} 构建`}
          </button>
          <button type="button" className="btn-secondary" onClick={start} disabled={loading}>
            {loading ? "启动中…" : "重启/刷新工作区"}
          </button>
          <button
            type="button"
            className="btn-danger"
            onClick={() => {
              setDeleteError(null);
              setDeleteOpen(true);
            }}
            disabled={deleteBusy}
          >
            删除函数
          </button>
          <Link to={`/projects/${project}`} className="btn-secondary">
            返回项目
          </Link>
        </div>
      </div>

      {error && <p className="form-error">{error}</p>}
      <div className="function-editor-summary-grid">
        <section className="function-panel">
          <div className="function-section-header">
            <h2>工作区</h2>
          </div>
          {workspace ? (
            <dl className="compact-detail-list">
              <dt>状态</dt>
              <dd>{workspace.status}</dd>
              <dt>Deployment</dt>
              <dd className="mono">{workspace.deployment}</dd>
              <dt>Snapshot</dt>
              <dd className="mono">{workspace.configMap}</dd>
            </dl>
          ) : (
            <p className="muted">工作区尚未启动。</p>
          )}
        </section>

        <section className="function-panel">
          <div className="function-section-header">
            <h2>函数状态</h2>
          </div>
          {fn ? (
            <dl className="compact-detail-list">
              <dt>阶段</dt>
              <dd>{fn.phase ?? "Draft"}</dd>
              <dt>最新 Build</dt>
              <dd className="mono">{fn.latestBuild || "暂无"}</dd>
              <dt>镜像</dt>
              <dd className="mono">{fn.image || "暂无"}</dd>
              <dt>URL</dt>
              <dd>{fn.url ? <a href={fn.url} target="_blank" rel="noreferrer">{fn.url}</a> : "暂无"}</dd>
            </dl>
          ) : (
            <p className="muted">正在加载函数状态。</p>
          )}
        </section>
      </div>

      <section className="function-panel function-build-panel">
        <div className="function-section-header">
          <div>
            <h2>构建状态</h2>
            <p className="muted">
              每 5 秒自动刷新
              {lastBuildRefresh ? ` · 上次刷新 ${formatClock(lastBuildRefresh)}` : ""}
            </p>
          </div>
          <button
            type="button"
            className="btn-secondary"
            onClick={() => void refreshBuildStatus(true)}
            disabled={refreshingBuilds}
          >
            {refreshingBuilds ? "刷新中…" : "立即刷新"}
          </button>
        </div>
        {builds.length > 0 ? (
          <ul className="build-status-list">
            {builds.slice(0, 6).map((build) => (
              <li key={build.name} className="build-status-item">
                <div>
                  <strong className="mono">{build.name}</strong>
                  {build.message ? <p className="muted">{build.message}</p> : null}
                </div>
                <span className={`tag ${buildPhaseTagClass(build.phase)}`}>{build.phase ?? "Unknown"}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">暂无构建记录。</p>
        )}
      </section>

      {logsLink && (
        <section className="function-panel">
          <div className="function-section-header">
            <h2>日志入口</h2>
          </div>
          <div className="function-action-row">
            <a href={logsLink.grafanaUrl} target="_blank" rel="noreferrer" className="btn-secondary">
              查看运行日志
            </a>
            {logsLink.tektonUrl && (
              <a href={logsLink.tektonUrl} target="_blank" rel="noreferrer" className="btn-secondary">
                查看构建日志
              </a>
            )}
            <a href={argoApplicationUrl(project, name)} target="_blank" rel="noreferrer" className="btn-secondary">
              查看 Argo CD
            </a>
          </div>
        </section>
      )}

      {(saved || synced || published || schedule) && (
        <section className="function-panel function-result-panel">
          <div className="function-section-header">
            <h2>操作结果</h2>
          </div>
          {saved && (
            <p className="muted">
              已保存 {saved.files.length} 个文件 · Snapshot {saved.snapshotSHA}
              {saved.gitSaved && saved.commitSHA ? ` · Git commit ${saved.commitSHA.slice(0, 12)}` : ""}
              {saved.warning ? ` · ${saved.warning}` : ""}
            </p>
          )}
          {synced && (
            <p className="muted">
              已从 Git {synced.branch} 同步 {synced.files} 个文件 · Snapshot {synced.snapshotSHA}
              {synced.commitSHA ? ` · Commit ${synced.commitSHA.slice(0, 12)}` : ""}
              {synced.restarted ? " · 工作区正在重启" : ""}
            </p>
          )}
          {published && (
            <p className="muted">
              已提交发布 · {published.application ? `Application ${published.application.name} · ` : ""}Build {published.build.name} · Commit{" "}
              {published.commitSHA.slice(0, 12)}
              {published.url ? ` · URL ${published.url}` : ""}
              {published.warning ? ` · ${published.warning}` : ""}
            </p>
          )}
          {schedule && (
            <p className="muted">
              已创建定时触发 · Schedule {schedule.name} · {schedule.triggerType} {schedule.cron ?? ""}
            </p>
          )}
        </section>
      )}
      {fn?.runtime === "worker" && (
        <div className="form-card function-panel">
          <div className="function-section-header">
            <h2>定时触发</h2>
          </div>
          <p className="muted">Worker 函数发布成功后，可绑定 Cron、一次性或有限多次触发；当前编辑器先提供 Cron 快捷入口。</p>
          <label>
            Schedule 名称
            <input value={scheduleName} onChange={(e) => setScheduleName(e.target.value)} placeholder={`${name}-cron`} />
          </label>
          <label>
            Cron 表达式
            <input value={scheduleCron} onChange={(e) => setScheduleCron(e.target.value)} placeholder="*/5 * * * *" />
          </label>
          <button type="button" className="btn-primary" onClick={createSchedule} disabled={creatingSchedule || !fn.image}>
            {creatingSchedule ? "创建中…" : "添加定时触发"}
          </button>
          {!fn.image && <p className="muted">请先发布 Worker 函数，等待构建完成后再添加定时触发。</p>}
        </div>
      )}
      <section className="function-editor-workspace-panel">
        <div className="function-section-header">
          <div>
            <h2>OpenVSCode</h2>
            <p className="muted">在这里编辑源码，完成后保存或发布函数。</p>
          </div>
          <div className="function-action-row">
            <button
              type="button"
              className="btn-primary"
              onClick={publish}
              disabled={publishing || !workspace || syncing || buildingMain}
            >
              {publishing ? "发布中…" : fn?.runtime === "worker" ? "发布 Worker 函数" : "发布 HTTP 函数"}
            </button>
            <button type="button" className="btn-primary" onClick={save} disabled={saving || !workspace || syncing}>
              {saving ? "保存中…" : "保存源码"}
            </button>
          </div>
        </div>
        {loading && !workspace && <p className="muted">正在启动 Web VSCode 工作区…</p>}
        {workspace && workspace.status !== "Ready" && (
          <p className="muted">Web VSCode 正在启动，稍后会自动打开…</p>
        )}
        {workspace?.editorUrl && workspace.status === "Ready" && (
          <iframe
            title={`Function editor ${name}`}
            src={workspace.editorUrl}
            className="function-editor-iframe"
          />
        )}
      </section>
      <DeleteFunctionDialog
        key={deleteOpen ? name : "closed"}
        functionName={name}
        open={deleteOpen}
        busy={deleteBusy}
        error={deleteError}
        onClose={() => {
          if (deleteBusy) return;
          setDeleteOpen(false);
          setDeleteError(null);
        }}
        onConfirm={deleteFunction}
      />
    </div>
  );
}
