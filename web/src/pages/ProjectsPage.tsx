import { FormEvent, useEffect, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { Project } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { buildArgCount, formatBuildArgs, parseBuildArgs } from "../utils/buildArgs";

type ProjectsLocationState = {
  refresh?: number;
  created?: string;
};

function totalProjectContent(project: Project) {
  const counts = project.counts;
  return counts.applications + counts.functions + counts.schedules + counts.builds;
}

function projectStatusClass(project: Project) {
  const phase = (project.phase ?? "").toLowerCase();
  if (phase.includes("active") || phase.includes("ready")) return "tag--ok";
  if (phase.includes("fail") || phase.includes("error")) return "tag--err";
  return "tag--neutral";
}

export function ProjectsPage() {
  const location = useLocation();
  const state = (location.state ?? {}) as ProjectsLocationState;
  const refreshKey = state.refresh ?? 0;

  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [deletingProject, setDeletingProject] = useState<string | null>(null);
  const [editingBuildArgs, setEditingBuildArgs] = useState<Project | null>(null);
  const [buildArgsText, setBuildArgsText] = useState("");
  const [buildArgsError, setBuildArgsError] = useState<string | null>(null);
  const [savingBuildArgs, setSavingBuildArgs] = useState(false);
  const notice = state.created
    ? `项目「${state.created}」已创建`
    : null;
  const totalApplications = projects.reduce((sum, project) => sum + project.counts.applications, 0);
  const totalFunctions = projects.reduce((sum, project) => sum + project.counts.functions, 0);
  const emptyProjects = projects.filter((project) => project.canDelete).length;

  useEffect(() => {
    setLoading(true);
    setError(null);
    api
      .listProjects()
      .then(setProjects)
      .catch((e) =>
        setError(e instanceof ApiError ? e.message : "加载失败")
      )
      .finally(() => setLoading(false));
  }, [refreshKey]);

  const deleteEmptyProject = async (project: Project) => {
    const label = project.displayName || project.name;
    if (!window.confirm(`确认删除空项目「${label}」？仅当项目下没有应用、函数、定时任务和构建记录时才会删除。`)) {
      return;
    }
    setDeletingProject(project.name);
    setError(null);
    try {
      await api.deleteProject(project.name);
      setProjects((prev) => prev.filter((item) => item.name !== project.name));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "删除项目失败");
    } finally {
      setDeletingProject(null);
    }
  };

  const openBuildArgsEditor = (project: Project) => {
    setEditingBuildArgs(project);
    setBuildArgsText(formatBuildArgs(project.build?.args));
    setBuildArgsError(null);
  };

  const closeBuildArgsEditor = () => {
    setEditingBuildArgs(null);
    setBuildArgsText("");
    setBuildArgsError(null);
  };

  const saveBuildArgs = async (e: FormEvent) => {
    e.preventDefault();
    if (!editingBuildArgs) return;
    let args: Record<string, string>;
    try {
      args = parseBuildArgs(buildArgsText);
    } catch (err) {
      setBuildArgsError(err instanceof Error ? err.message : "构建参数格式错误");
      return;
    }
    setSavingBuildArgs(true);
    setBuildArgsError(null);
    try {
      const updated = await api.updateProject(editingBuildArgs.name, {
        build: { args },
      });
      setProjects((prev) =>
        prev.map((project) =>
          project.name === updated.name ? updated : project
        )
      );
      closeBuildArgsEditor();
    } catch (e) {
      setBuildArgsError(e instanceof ApiError ? e.message : "保存构建参数失败");
    } finally {
      setSavingBuildArgs(false);
    }
  };

  return (
    <div className="projects-page">
      <div className="page-header">
        <div>
          <h1>项目</h1>
          <p className="muted">查看各项目的应用、函数计算资源和删除状态。</p>
        </div>
        <div className="page-header-actions">
          <Link to="/projects/new" className="btn-primary">
            新建项目
          </Link>
        </div>
      </div>

      {notice && <p className="form-success">{notice}</p>}
      {loading && <p className="muted">加载中…</p>}
      {error && <p className="form-error">{error}</p>}

      {!loading && !error && projects.length > 0 && (
        <div className="project-summary-grid" aria-label="项目概览">
          <div className="project-summary-card">
            <span className="project-summary-label">项目总数</span>
            <strong>{projects.length}</strong>
          </div>
          <div className="project-summary-card project-summary-card--ok">
            <span className="project-summary-label">应用</span>
            <strong>{totalApplications}</strong>
          </div>
          <div className="project-summary-card project-summary-card--neutral">
            <span className="project-summary-label">函数计算</span>
            <strong>{totalFunctions}</strong>
          </div>
          <div className="project-summary-card project-summary-card--warn">
            <span className="project-summary-label">空项目</span>
            <strong>{emptyProjects}</strong>
          </div>
        </div>
      )}

      {!loading && !error && projects.length === 0 && (
        <EmptyState
          title="暂无项目"
          description="创建第一个项目以划分租户边界与命名空间。"
          action={
            <Link to="/projects/new" className="btn-primary">
              新建项目
            </Link>
          }
        />
      )}

      {!loading && !error && projects.length > 0 && (
        <ul className="project-card-list">
          {projects.map((p) => {
            const contentTotal = totalProjectContent(p);
            return (
              <li key={p.name} className="project-card">
                <div className="project-card-main">
                  <div className="project-card-title-row">
                    <Link to={`/projects/${p.name}/apps`} className="project-card-title">
                      {p.displayName || p.name}
                    </Link>
                    <span className="muted">/{p.name}</span>
                    {p.phase && <span className={`tag ${projectStatusClass(p)}`}>{p.phase}</span>}
                  </div>
                  <div className="project-card-meta">
                    {p.domain && <span>{p.domain}</span>}
                    {p.namespace && <span>ns: {p.namespace}</span>}
                    <span>Build Args: {buildArgCount(p.build?.args)}</span>
                    {contentTotal === 0 && <span>可删除空项目</span>}
                  </div>
                </div>

                <div className="project-card-counts" aria-label={`${p.name} 资源数量`}>
                  <Link to={`/projects/${p.name}/apps`} className="project-count-tile">
                    <span>应用</span>
                    <strong>{p.counts.applications}</strong>
                  </Link>
                  <Link to={`/projects/${p.name}/functions`} className="project-count-tile">
                    <span>函数计算</span>
                    <strong>{p.counts.functions}</strong>
                  </Link>
                </div>

                <div className="project-card-actions">
                  <Link to={`/projects/${p.name}/apps`} className="btn-secondary">
                    查看应用
                  </Link>
                  <Link to={`/projects/${p.name}/functions`} className="btn-secondary">
                    函数计算
                  </Link>
                  <button
                    type="button"
                    className="btn-secondary"
                    onClick={() => openBuildArgsEditor(p)}
                  >
                    构建参数
                  </button>
                  {p.canDelete && (
                    <button
                      type="button"
                      className="link-btn link-btn-danger"
                      disabled={deletingProject === p.name}
                      onClick={() => void deleteEmptyProject(p)}
                    >
                      {deletingProject === p.name ? "删除中…" : "删除空项目"}
                    </button>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}

      {editingBuildArgs && (
        <div className="modal-overlay" role="dialog" aria-modal="true">
          <div className="modal-card project-build-args-modal">
            <h2>构建参数 · {editingBuildArgs.name}</h2>
            <p className="muted">
              配置后会作为 Docker build args 传入该项目后续 Kaniko 构建。
            </p>
            <form className="modal-form" onSubmit={saveBuildArgs}>
              <label>
                Docker Build Args
                <textarea
                  value={buildArgsText}
                  onChange={(e) => setBuildArgsText(e.target.value)}
                  placeholder={
                    "http_proxy=http://proxy.candide.local:7890\nhttps_proxy=http://proxy.candide.local:7890\nno_proxy=localhost,127.0.0.1,.candide.local"
                  }
                  rows={6}
                />
                <span className="field-hint">
                  每行一个 key=value；空行和 # 开头的注释会被忽略。
                </span>
              </label>
              {buildArgsError && <p className="form-error">{buildArgsError}</p>}
              <div className="form-actions">
                <button
                  type="submit"
                  className="btn-primary"
                  disabled={savingBuildArgs}
                >
                  {savingBuildArgs ? "保存中…" : "保存"}
                </button>
                <button
                  type="button"
                  className="btn-secondary"
                  disabled={savingBuildArgs}
                  onClick={closeBuildArgsEditor}
                >
                  取消
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
