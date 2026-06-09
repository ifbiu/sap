import { FormEvent, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { CreateApplicationRequest, GitProject } from "../api/types";

const NAME_RE = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$/;

function defaultHost(name: string, project: string) {
  const n = name.trim();
  if (!n) return "";
  return `${n}.${project}.candide.local`;
}

function defaultGitUrl(group: string, repo: string) {
  return `http://gitlab.candide.local/${group}/${repo}.git`;
}

export function NewAppPage() {
  const { project = "" } = useParams<{ project: string }>();
  const navigate = useNavigate();

  const [name, setName] = useState("");
  const [gitGroup, setGitGroup] = useState(project);
  const [gitRepo, setGitRepo] = useState("");
  const [gitUrlManual, setGitUrlManual] = useState(false);
  const [gitUrl, setGitUrl] = useState("");
  const [branch, setBranch] = useState("main");
  const [gitlabProjects, setGitlabProjects] = useState<GitProject[]>([]);
  const [gitlabEnabled, setGitlabEnabled] = useState(false);
  const [host, setHost] = useState("");
  const [hostTouched, setHostTouched] = useState(false);
  const [minScale, setMinScale] = useState("0");
  const [maxScale, setMaxScale] = useState("10");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!hostTouched && name) {
      setHost(defaultHost(name, project));
    }
  }, [name, project, hostTouched]);

  useEffect(() => {
    api
      .listGitGroups()
      .then((groups) => {
        setGitlabEnabled(groups.length > 0);
        if (!gitGroup && project) {
          setGitGroup(project);
        }
      })
      .catch(() => setGitlabEnabled(false));
  }, [project, gitGroup]);

  useEffect(() => {
    if (!gitlabEnabled || !gitGroup) return;
    api
      .listGitProjects(gitGroup)
      .then(setGitlabProjects)
      .catch(() => setGitlabProjects([]));
  }, [gitGroup, gitlabEnabled]);

  useEffect(() => {
    if (gitUrlManual) return;
    const repo = gitRepo.trim() || name.trim();
    if (repo && gitGroup) {
      setGitUrl(defaultGitUrl(gitGroup, repo));
    }
  }, [name, gitGroup, gitRepo, gitUrlManual]);

  useEffect(() => {
    if (!gitUrlManual && name && !gitRepo) {
      setGitRepo(name);
    }
  }, [name, gitRepo, gitUrlManual]);

  const selectedProject = gitlabProjects.find(
    (p) => p.path === (gitRepo || name)
  );

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("请填写应用名称");
      return;
    }
    if (!NAME_RE.test(trimmed)) {
      setError("应用名称须为小写字母、数字与连字符");
      return;
    }
    const url = gitUrl.trim();
    if (!url) {
      setError("请填写或选择 Git 仓库");
      return;
    }
    if (selectedProject?.emptyRepo) {
      setError(
        "所选 GitLab 仓库为空，请先 push 代码（含 Dockerfile）后再创建应用。"
      );
      return;
    }
    const hostVal = (hostTouched ? host : defaultHost(trimmed, project)).trim();
    const min = Number(minScale);
    const max = Number(maxScale);
    if (!Number.isFinite(min) || min < 0) {
      setError("最小实例数须 ≥ 0");
      return;
    }
    if (!Number.isFinite(max) || max < 1) {
      setError("最大实例数须 ≥ 1");
      return;
    }

    const body: CreateApplicationRequest = {
      name: trimmed,
      source: { gitUrl: url, branch: branch.trim() || "main" },
      scaling: { minScale: min, maxScale: max },
    };
    if (hostVal) {
      body.route = { hosts: [hostVal], paths: ["/"] };
    }

    setError(null);
    setSubmitting(true);
    try {
      const created = await api.createApplication(project, body);
      navigate(`/projects/${project}/apps`, {
        replace: true,
        state: { refresh: Date.now(), created: created.name },
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建失败");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div>
      <div className="page-header">
        <h1>新建应用 · {project}</h1>
        <Link
          to={`/projects/${project}/apps`}
          className="btn-secondary"
        >
          返回列表
        </Link>
      </div>

      <form className="form-card form-card-wide" onSubmit={handleSubmit}>
        <label>
          应用名称 <span className="required">*</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="hello-http"
            autoComplete="off"
          />
          <span className="field-hint">同时作为默认 Git 仓库名</span>
        </label>

        <fieldset className="form-fieldset">
          <legend>Git 仓库</legend>

          <label>
            GitLab 组 / 命名空间
            <input
              value={gitGroup}
              onChange={(e) => setGitGroup(e.target.value)}
              placeholder={project}
              list="git-groups"
            />
            <datalist id="git-groups">
              <option value={project} />
            </datalist>
          </label>

          {gitlabEnabled ? (
            <label>
              仓库 / 项目
              <select
                value={gitRepo}
                onChange={(e) => {
                  setGitRepo(e.target.value);
                  setGitUrlManual(false);
                }}
              >
                <option value="">— 使用应用名新建 —</option>
                {gitlabProjects.map((p) => (
                  <option key={p.path} value={p.path}>
                    {p.path}
                    {p.emptyRepo ? "（空仓库）" : ""}
                  </option>
                ))}
              </select>
              <span className="field-hint">
                空仓库需先在 GitLab push 代码后再部署；可用 make seed-hello-http
              </span>
            </label>
          ) : (
            <p className="muted">
              未配置 GitLab Token，请手填仓库地址；部署前请确认仓库已有代码。
            </p>
          )}

          <label>
            仓库 URL <span className="required">*</span>
            <input
              value={gitUrl}
              onChange={(e) => {
                setGitUrlManual(true);
                setGitUrl(e.target.value);
              }}
            />
          </label>

          {selectedProject?.emptyRepo && (
            <div className="alert alert--warn" role="alert">
              <strong>该仓库尚无提交</strong>
              <p>
                请先在本地 push 含 Dockerfile 的代码到 {branch} 分支，再创建应用或部署。
              </p>
            </div>
          )}
        </fieldset>

        <label>
          分支
          <input
            value={branch}
            onChange={(e) => setBranch(e.target.value)}
            placeholder="main"
          />
        </label>

        <label>
          访问域名
          <input
            value={host}
            onChange={(e) => {
              setHostTouched(true);
              setHost(e.target.value);
            }}
            placeholder={defaultHost("myapp", project)}
          />
        </label>

        <div className="form-row-inline">
          <label>
            最小实例
            <input
              type="number"
              min={0}
              value={minScale}
              onChange={(e) => setMinScale(e.target.value)}
            />
          </label>
          <label>
            最大实例
            <input
              type="number"
              min={1}
              value={maxScale}
              onChange={(e) => setMaxScale(e.target.value)}
            />
          </label>
        </div>

        {error && <p className="form-error">{error}</p>}

        <div className="form-actions">
          <button type="submit" className="btn-primary" disabled={submitting}>
            {submitting ? "创建中…" : "创建应用"}
          </button>
          <Link
            to={`/projects/${project}/apps`}
            className="btn-secondary"
          >
            取消
          </Link>
        </div>
      </form>
    </div>
  );
}
