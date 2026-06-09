import { FormEvent, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { CreateProjectRequest } from "../api/types";
import { parseBuildArgs } from "../utils/buildArgs";

const NAME_RE = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$/;

function defaultDomainForProject(name: string) {
  const trimmed = name.trim();
  return trimmed ? `${trimmed}.candide.local` : "";
}

function buildPayload(form: {
  name: string;
  displayName: string;
  domain: string;
  quotaCpu: string;
  quotaMemory: string;
  quotaMaxApps: string;
  buildArgs: string;
}): CreateProjectRequest {
  const name = form.name.trim();
  const body: CreateProjectRequest = { name };
  const displayName = form.displayName.trim();
  if (displayName) {
    body.displayName = displayName;
  }
  const domain = form.domain.trim();
  if (domain) {
    body.domain = domain;
  }
  const cpu = form.quotaCpu.trim();
  const memory = form.quotaMemory.trim();
  const maxRaw = form.quotaMaxApps.trim();
  if (cpu || memory || maxRaw) {
    body.quota = {};
    if (cpu) body.quota.cpu = cpu;
    if (memory) body.quota.memory = memory;
    if (maxRaw) {
      const n = Number(maxRaw);
      if (!Number.isInteger(n) || n < 1) {
        throw new Error("最大应用数须为正整数");
      }
      body.quota.maxApplications = n;
    }
  }
  const buildArgs = parseBuildArgs(form.buildArgs);
  if (Object.keys(buildArgs).length > 0) {
    body.build = { args: buildArgs };
  }
  return body;
}

export function NewProjectPage() {
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [domain, setDomain] = useState("");
  const [domainEdited, setDomainEdited] = useState(false);
  const [quotaCpu, setQuotaCpu] = useState("20");
  const [quotaMemory, setQuotaMemory] = useState("40Gi");
  const [quotaMaxApps, setQuotaMaxApps] = useState("50");
  const [buildArgs, setBuildArgs] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!domainEdited) {
      setDomain(defaultDomainForProject(name));
    }
  }, [domainEdited, name]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("请填写项目标识（name）");
      return;
    }
    if (!NAME_RE.test(trimmed)) {
      setError(
        "项目标识须为小写字母、数字与连字符，且以字母开头、以字母或数字结尾"
      );
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const body = buildPayload({
        name: trimmed,
        displayName,
        domain,
        quotaCpu,
        quotaMemory,
        quotaMaxApps,
        buildArgs,
      });
      const created = await api.createProject(body);
      navigate("/projects", {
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
        <h1>新建项目</h1>
        <Link to="/projects" className="btn-secondary">
          返回列表
        </Link>
      </div>

      <form className="form-card" onSubmit={handleSubmit}>
        <label>
          项目标识 <span className="required">*</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="myteam"
            autoComplete="off"
            pattern="[a-z][a-z0-9-]*"
          />
          <span className="field-hint">
            对应 Kubernetes 资源名，创建后不可修改；命名空间为 sap-{"{name}"}
          </span>
        </label>

        <label>
          显示名称
          <input
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            placeholder="My Team"
          />
        </label>

        <label>
          默认域名
          <input
            value={domain}
            onChange={(e) => {
              setDomainEdited(true);
              setDomain(e.target.value);
            }}
            placeholder="myteam.candide.local"
          />
          <span className="field-hint">应用默认路由可使用该域名后缀</span>
        </label>

        <fieldset className="form-fieldset">
          <legend>配额（项目总量，可编辑）</legend>
          <label>
            CPU 上限
            <input
              value={quotaCpu}
              onChange={(e) => setQuotaCpu(e.target.value)}
              placeholder="20"
            />
            <span className="field-hint">项目内应用、函数工作区和任务共享</span>
          </label>
          <label>
            内存上限
            <input
              value={quotaMemory}
              onChange={(e) => setQuotaMemory(e.target.value)}
              placeholder="40Gi"
            />
            <span className="field-hint">项目命名空间的总内存请求上限</span>
          </label>
          <label>
            最大应用数
            <input
              type="number"
              min={1}
              value={quotaMaxApps}
              onChange={(e) => setQuotaMaxApps(e.target.value)}
              placeholder="50"
            />
          </label>
        </fieldset>

        <fieldset className="form-fieldset">
          <legend>Docker Build Args（可选）</legend>
          <label>
            构建参数
            <textarea
              value={buildArgs}
              onChange={(e) => setBuildArgs(e.target.value)}
              placeholder={
                "http_proxy=http://proxy.candide.local:7890\nhttps_proxy=http://proxy.candide.local:7890\nno_proxy=localhost,127.0.0.1,.candide.local"
              }
            />
            <span className="field-hint">
              每行一个 key=value，会作为 Kaniko 的 --build-arg 传给该项目后续构建
            </span>
          </label>
        </fieldset>

        {error && <p className="form-error">{error}</p>}

        <div className="form-actions">
          <button type="submit" className="btn-primary" disabled={submitting}>
            {submitting ? "创建中…" : "创建项目"}
          </button>
          <Link to="/projects" className="btn-secondary">
            取消
          </Link>
        </div>
      </form>
    </div>
  );
}
