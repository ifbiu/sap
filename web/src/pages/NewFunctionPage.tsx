import { FormEvent, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, ApiError } from "../api/client";
import type { FunctionLanguage } from "../api/types";

const NAME_RE = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$/;

type FunctionRuntime = "http" | "worker";

export function NewFunctionPage() {
  const { project = "" } = useParams<{ project: string }>();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [language, setLanguage] = useState<FunctionLanguage>("python");
  const [runtime, setRuntime] = useState<FunctionRuntime>("http");
  const [description, setDescription] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("请填写函数名称");
      return;
    }
    if (!NAME_RE.test(trimmed)) {
      setError("函数名称须为小写字母、数字与连字符");
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const created = await api.createFunctionDraft(project, {
        name: trimmed,
        language,
        runtime,
        description: description.trim() || undefined,
      });
      await api.generateFunction(project, created.name, {
        language,
        runtime,
        description: description.trim() || undefined,
        overwrite: true,
      });
      navigate(`/projects/${project}/functions/${created.name}/editor`, {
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
        <h1>新建函数 · {project}</h1>
        <Link to={`/projects/${project}/functions`} className="btn-secondary">
          返回列表
        </Link>
      </div>

      <form className="form-card form-card-wide" onSubmit={handleSubmit}>
        <label>
          函数名称 <span className="required">*</span>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="hello-function" />
        </label>

        <fieldset className="form-fieldset">
          <legend>语言</legend>
          <label className="radio-line">
            <input
              type="radio"
              checked={language === "python"}
              onChange={() => setLanguage("python")}
            />
            Python
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={language === "golang"}
              onChange={() => setLanguage("golang")}
            />
            Golang
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={language === "rust"}
              onChange={() => setLanguage("rust")}
            />
            Rust
          </label>
        </fieldset>

        <fieldset className="form-fieldset">
          <legend>运行时</legend>
          <label className="radio-line">
            <input
              type="radio"
              checked={runtime === "http"}
              onChange={() => setRuntime("http")}
            />
            HTTP 函数
          </label>
          <label className="radio-line">
            <input
              type="radio"
              checked={runtime === "worker"}
              onChange={() => setRuntime("worker")}
            />
            Worker 函数
          </label>
        </fieldset>

        <label>
          需求描述
          <textarea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="例如：提供一个返回 JSON 的健康检查接口"
          />
        </label>

        {error && <p className="form-error">{error}</p>}
        <button type="submit" className="btn-primary" disabled={submitting}>
          {submitting ? "创建中…" : "生成模板并打开 Web VSCode"}
        </button>
      </form>
    </div>
  );
}
