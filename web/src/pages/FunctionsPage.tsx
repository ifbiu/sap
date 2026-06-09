import { useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { DeleteFunctionCleanup, FunctionResource } from "../api/types";
import { DeleteFunctionDialog } from "../components/DeleteFunctionDialog";
import { EmptyState } from "../components/EmptyState";
import { phaseLabel } from "../utils/labels";

type FunctionsLocationState = { refresh?: number; created?: string };

function functionPhaseText(phase?: string) {
  return phase ? phaseLabel(phase) : "草稿";
}

function functionPhaseTagClass(phase?: string) {
  const value = (phase ?? "").toLowerCase();
  if (value.includes("active") || value.includes("ready") || value.includes("succeed")) {
    return "tag--ok";
  }
  if (value.includes("fail") || value.includes("error")) {
    return "tag--err";
  }
  if (value.includes("build") || value.includes("deploy") || value.includes("pending")) {
    return "tag--warn";
  }
  return "tag--neutral";
}

function languageLabel(language: string) {
  switch (language) {
    case "golang":
      return "Golang";
    case "python":
      return "Python";
    case "rust":
      return "Rust";
    default:
      return language || "未知语言";
  }
}

function runtimeLabel(runtime: string) {
  switch (runtime) {
    case "http":
      return "HTTP";
    case "worker":
      return "Worker";
    default:
      return runtime || "未知运行时";
  }
}

function sourceLabel(fn: FunctionResource) {
  if (fn.source?.mode === "git") return "Git 源";
  return "工作区源";
}

function functionAccessLabel(fn: FunctionResource) {
  if (fn.url) return fn.url;
  const host = fn.route?.hosts?.[0];
  if (host) return host;
  return "未发布访问地址";
}

export function FunctionsPage() {
  const { project = "" } = useParams<{ project: string }>();
  const location = useLocation();
  const state = (location.state ?? {}) as FunctionsLocationState;
  const refreshKey = state.refresh ?? 0;

  const [functions, setFunctions] = useState<FunctionResource[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<FunctionResource | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const notice = state.created ? `函数「${state.created}」已创建` : null;
  const activeCount = functions.filter((fn) => functionPhaseTagClass(fn.phase) === "tag--ok").length;
  const failedCount = functions.filter((fn) => functionPhaseTagClass(fn.phase) === "tag--err").length;
  const workerCount = functions.filter((fn) => fn.runtime === "worker").length;
  const gitSourceCount = functions.filter((fn) => fn.source?.mode === "git").length;

  useEffect(() => {
    if (!project) return;
    setLoading(true);
    setError(null);
    api
      .listFunctions(project)
      .then(setFunctions)
      .catch((e) => setError(e instanceof ApiError ? e.message : "加载失败"))
      .finally(() => setLoading(false));
  }, [project, refreshKey]);

  const closeDelete = () => {
    if (deleteBusy) return;
    setDeleteTarget(null);
    setDeleteError(null);
  };

  const handleDeleteConfirm = async (cleanup: DeleteFunctionCleanup) => {
    if (!deleteTarget || !project) return;
    setDeleteBusy(true);
    setDeleteError(null);
    try {
      await api.deleteFunction(project, deleteTarget.name, { cleanup });
      setDeleteTarget(null);
      setFunctions((prev) => prev.filter((fn) => fn.name !== deleteTarget.name));
    } catch (e) {
      setDeleteError(e instanceof ApiError ? e.message : "删除失败");
    } finally {
      setDeleteBusy(false);
    }
  };

  return (
    <div className="functions-page">
      <div className="page-header">
        <div>
          <h1>函数计算 · {project}</h1>
          <p className="muted">管理函数草稿、源码工作区、构建发布和访问入口。</p>
        </div>
        <div className="page-header-actions">
          <Link to={`/projects/${project}/functions/new`} className="btn-primary">
            新建函数
          </Link>
          <Link to="/projects" className="btn-secondary">
            返回项目
          </Link>
        </div>
      </div>

      {notice && <p className="form-success">{notice}</p>}
      {loading && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && functions.length > 0 && (
        <div className="function-summary-grid" aria-label="函数概览">
          <div className="function-summary-card">
            <span className="function-summary-label">函数总数</span>
            <strong>{functions.length}</strong>
          </div>
          <div className="function-summary-card function-summary-card--ok">
            <span className="function-summary-label">运行中</span>
            <strong>{activeCount}</strong>
          </div>
          <div className="function-summary-card function-summary-card--warn">
            <span className="function-summary-label">Worker</span>
            <strong>{workerCount}</strong>
          </div>
          <div className="function-summary-card function-summary-card--neutral">
            <span className="function-summary-label">Git 源</span>
            <strong>{gitSourceCount}</strong>
          </div>
          {failedCount > 0 && (
            <div className="function-summary-card function-summary-card--err">
              <span className="function-summary-label">异常</span>
              <strong>{failedCount}</strong>
            </div>
          )}
        </div>
      )}

      {!loading && !error && functions.length === 0 && (
        <EmptyState
          title="暂无函数"
          description="创建 Python、Golang 或 Rust 函数后，可直接进入 Web VSCode 编辑源码并一键发布。"
          action={
            <Link to={`/projects/${project}/functions/new`} className="btn-primary">
              新建函数
            </Link>
          }
        />
      )}

      {!loading && !error && functions.length > 0 && (
        <ul className="function-card-list">
          {functions.map((fn) => {
            const accessLabel = functionAccessLabel(fn);
            const hasUrl = Boolean(fn.url);
            return (
              <li key={fn.name} className="function-card">
                <div className="function-card-main">
                  <div className="function-card-title-row">
                    <Link to={`/projects/${project}/functions/${fn.name}/editor`} className="function-card-title">
                      {fn.name}
                    </Link>
                    <span className={`tag ${functionPhaseTagClass(fn.phase)}`}>{functionPhaseText(fn.phase)}</span>
                  </div>
                  <div className="function-card-meta">
                    <span>{languageLabel(fn.language)}</span>
                    <span>{runtimeLabel(fn.runtime)}</span>
                    <span>{sourceLabel(fn)}</span>
                    {fn.entrypoint && <span>入口 {fn.entrypoint}</span>}
                    {fn.latestBuild && <span>Build {fn.latestBuild}</span>}
                  </div>
                  <div className="function-card-access">
                    <span className="function-card-access-label">访问地址</span>
                    {hasUrl ? (
                      <a href={fn.url} target="_blank" rel="noreferrer">
                        {accessLabel}
                      </a>
                    ) : (
                      <span className="muted">{accessLabel}</span>
                    )}
                  </div>
                </div>
                <div className="function-card-actions">
                  <Link to={`/projects/${project}/functions/${fn.name}/editor`} className="btn-secondary">
                    打开编辑器
                  </Link>
                  <button
                    type="button"
                    className="link-btn link-btn-danger"
                    onClick={() => {
                      setDeleteError(null);
                      setDeleteTarget(fn);
                    }}
                  >
                    删除
                  </button>
                </div>
              </li>
            );
          })}
        </ul>
      )}

      <DeleteFunctionDialog
        key={deleteTarget?.name ?? "closed"}
        functionName={deleteTarget?.name ?? ""}
        open={deleteTarget !== null}
        busy={deleteBusy}
        error={deleteError}
        onClose={closeDelete}
        onConfirm={handleDeleteConfirm}
      />
    </div>
  );
}
