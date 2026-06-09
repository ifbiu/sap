import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import CodeMirror from "@uiw/react-codemirror";
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { StreamLanguage } from "@codemirror/language";
import { yaml } from "@codemirror/lang-yaml";
import { json } from "@codemirror/lang-json";
import { javascript } from "@codemirror/lang-javascript";
import { python } from "@codemirror/lang-python";
import { rust } from "@codemirror/lang-rust";
import { go } from "@codemirror/lang-go";
import { markdown } from "@codemirror/lang-markdown";
import { toml } from "@codemirror/legacy-modes/mode/toml";
import { shell } from "@codemirror/legacy-modes/mode/shell";
import { properties } from "@codemirror/legacy-modes/mode/properties";
import { api, ApiError } from "../api/client";
import type {
  ApplicationConfigFile,
  ApplicationConfigFilesResponse,
} from "../api/types";

type DiffRow =
  | { kind: "same"; oldLine: string; newLine: string }
  | { kind: "remove"; oldLine: string; newLine?: undefined }
  | { kind: "add"; oldLine?: undefined; newLine: string };

function splitLines(value: string) {
  return value.length === 0 ? [] : value.split("\n");
}

function fileName(path: string) {
  const trimmed = path.trim().toLowerCase();
  const parts = trimmed.split("/");
  return parts[parts.length - 1] || trimmed;
}

function languageInfo(path: string): { label: string; extensions: Extension[] } {
  const name = fileName(path);
  const ext = name.includes(".") ? name.split(".").pop() ?? "" : "";
  if (["yaml", "yml"].includes(ext)) {
    return { label: "YAML", extensions: [yaml()] };
  }
  if (ext === "json") {
    return { label: "JSON", extensions: [json()] };
  }
  if (ext === "toml") {
    return { label: "TOML", extensions: [StreamLanguage.define(toml)] };
  }
  if (["sh", "bash", "zsh", "env"].includes(ext) || name === "profile") {
    return { label: "Shell", extensions: [StreamLanguage.define(shell)] };
  }
  if (["properties", "conf", "ini"].includes(ext)) {
    return { label: "Properties", extensions: [StreamLanguage.define(properties)] };
  }
  if (["js", "jsx", "mjs", "cjs"].includes(ext)) {
    return { label: "JavaScript", extensions: [javascript()] };
  }
  if (["ts", "tsx"].includes(ext)) {
    return { label: "TypeScript", extensions: [javascript({ typescript: true })] };
  }
  if (ext === "py") {
    return { label: "Python", extensions: [python()] };
  }
  if (ext === "rs") {
    return { label: "Rust", extensions: [rust()] };
  }
  if (ext === "go") {
    return { label: "Go", extensions: [go()] };
  }
  if (["md", "markdown"].includes(ext)) {
    return { label: "Markdown", extensions: [markdown()] };
  }
  if (name === "dockerfile") {
    return { label: "Dockerfile", extensions: [StreamLanguage.define(shell)] };
  }
  return { label: "Plain text", extensions: [] };
}

function buildLineDiff(before: string, after: string): DiffRow[] {
  const a = splitLines(before);
  const b = splitLines(after);
  const dp = Array.from({ length: a.length + 1 }, () =>
    Array<number>(b.length + 1).fill(0)
  );
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      dp[i][j] =
        a[i] === b[j]
          ? dp[i + 1][j + 1] + 1
          : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }

  const rows: DiffRow[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      rows.push({ kind: "same", oldLine: a[i], newLine: b[j] });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      rows.push({ kind: "remove", oldLine: a[i] });
      i++;
    } else {
      rows.push({ kind: "add", newLine: b[j] });
      j++;
    }
  }
  while (i < a.length) {
    rows.push({ kind: "remove", oldLine: a[i] });
    i++;
  }
  while (j < b.length) {
    rows.push({ kind: "add", newLine: b[j] });
    j++;
  }
  return rows;
}

export function AppConfigFilesPage() {
  const { project = "", name = "" } = useParams<{
    project: string;
    name: string;
  }>();
  const [configs, setConfigs] = useState<ApplicationConfigFilesResponse | null>(
    null
  );
  const [selectedPath, setSelectedPath] = useState<string | null>(null);
  const [mountPath, setMountPath] = useState("");
  const [content, setContent] = useState("");
  const [originalContent, setOriginalContent] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const files = configs?.files ?? [];
  const selectedFile = files.find((file) => file.mountPath === selectedPath);
  const isExisting = selectedFile != null && mountPath === selectedFile.mountPath;
  const isDirty = content !== originalContent || mountPath !== (selectedPath ?? "");

  const diffRows = useMemo(
    () => buildLineDiff(originalContent, content),
    [originalContent, content]
  );
  const editorLanguage = useMemo(() => languageInfo(mountPath), [mountPath]);
  const editorExtensions = useMemo(
    () => [EditorView.lineWrapping, ...editorLanguage.extensions],
    [editorLanguage]
  );

  const load = useCallback(async () => {
    if (!project || !name) return;
    setLoading(true);
    try {
      const data = await api.listApplicationConfigFiles(project, name);
      setConfigs(data);
      setError(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "加载配置文件失败");
    } finally {
      setLoading(false);
    }
  }, [project, name]);

  useEffect(() => {
    load();
  }, [load]);

  function startNewFile() {
    setSelectedPath(null);
    setMountPath("");
    setContent("");
    setOriginalContent("");
    setMessage(null);
    setError(null);
  }

  function selectFile(file: ApplicationConfigFile) {
    const current = file.content ?? "";
    setSelectedPath(file.mountPath);
    setMountPath(file.mountPath);
    setContent(current);
    setOriginalContent(current);
    setMessage(null);
    setError(null);
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const path = mountPath.trim();
    if (!path) {
      setError("请填写容器内文件路径");
      return;
    }
    if (!path.startsWith("/")) {
      setError("文件路径必须是容器内绝对路径，例如 /app/conf.yaml");
      return;
    }

    setSaving(true);
    setError(null);
    setMessage(null);
    try {
      const saved = await api.saveApplicationConfigFile(project, name, {
        mountPath: path,
        content,
      });
      await load();
      setSelectedPath(saved.mountPath);
      setMountPath(saved.mountPath);
      setOriginalContent(saved.content ?? content);
      setContent(saved.content ?? content);
      setMessage(
        `已发布 ${saved.mountPath}，配置会随应用重新同步`
      );
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发布配置失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="app-config-page">
      <div className="page-header">
        <div>
          <h1>配置文件 · {name}</h1>
          <p className="muted breadcrumb">
            项目 <Link to={`/projects/${project}/apps`}>{project}</Link> / 应用{" "}
            <Link to={`/projects/${project}/apps/${name}`}>{name}</Link>
          </p>
        </div>
        <div className="page-header-actions">
          <button type="button" className="btn-primary" onClick={startNewFile}>
            新建配置文件
          </button>
          <Link
            to={`/projects/${project}/apps/${name}`}
            className="btn-secondary"
          >
            返回应用
          </Link>
        </div>
      </div>

      <div className="config-page-layout">
        <aside className="config-sidebar">
          <div className="config-sidebar-header">
            <h2>文件列表</h2>
            {configs?.configMap && (
              <span className="config-map-badge mono">{configs.configMap}</span>
            )}
          </div>
          {loading && <p className="muted">加载配置文件中…</p>}
          {!loading && files.length === 0 && (
            <p className="muted">
              暂无配置文件。点击“新建配置文件”，填写任意容器内绝对路径。
            </p>
          )}
          <div className="config-file-nav">
            {files.map((file) => (
              <button
                key={file.mountPath}
                type="button"
                className={
                  file.mountPath === selectedPath
                    ? "config-file-nav-item config-file-nav-item--active"
                    : "config-file-nav-item"
                }
                onClick={() => selectFile(file)}
              >
                <span className="mono">{file.mountPath}</span>
                <small>{file.size} bytes</small>
              </button>
            ))}
          </div>
        </aside>

        <main className="config-editor-card">
          <form className="modal-form" onSubmit={handleSubmit}>
            <div className="function-section-header">
              <div>
                <h2>{isExisting ? "替换配置文件" : "创建配置文件"}</h2>
                <p className="muted">
                  发布后会写入应用 ConfigMap，并通过挂载引用触发新 Revision。
                </p>
              </div>
              <div className="config-publish-actions">
                <span className="muted">
                  {isDirty ? "有未发布修改" : "无未发布修改"}
                </span>
                <button type="submit" className="btn-primary" disabled={saving}>
                  {saving ? "发布中…" : "发布配置"}
                </button>
              </div>
            </div>

            <label>
              容器内文件路径 <span className="required">*</span>
              <input
                value={mountPath}
                onChange={(e) => setMountPath(e.target.value)}
                placeholder="/app/conf.yaml"
              />
              <span className="field-hint">
                不固定路径；同一个路径保存会替换，填写新路径会创建另一个配置文件。
              </span>
            </label>

            <label>
              <span className="config-editor-label-row">
                文件内容
                <span className="config-language-badge">
                  {editorLanguage.label}
                </span>
              </span>
              <CodeMirror
                value={content}
                minHeight="320px"
                basicSetup={{
                  lineNumbers: true,
                  foldGutter: true,
                  highlightActiveLine: true,
                  highlightSelectionMatches: true,
                }}
                extensions={editorExtensions}
                onChange={(value) => setContent(value)}
                placeholder="在这里粘贴配置内容，例如 YAML / TOML / JSON"
                className="config-code-editor"
              />
            </label>

            {error && <p className="form-error">{error}</p>}
            {message && <p className="form-success">{message}</p>}

            <div className="form-actions">
              <button type="submit" className="btn-primary" disabled={saving}>
                {saving ? "发布中…" : "发布配置"}
              </button>
              <button type="button" className="btn-secondary" onClick={startNewFile}>
                清空为新文件
              </button>
            </div>
          </form>

          <section className="config-diff-card">
            <div className="function-section-header">
              <div>
                <h2>Diff 对比</h2>
                <p className="muted">
                  左侧是已保存内容，右侧是当前编辑内容；新文件会以空文件作为基线。
                </p>
              </div>
            </div>
            <div className="config-diff-grid">
              <div className="config-diff-heading">已保存</div>
              <div className="config-diff-heading">当前编辑</div>
              {diffRows.length === 0 ? (
                <>
                  <pre className="config-diff-cell config-diff-cell--empty">
                    空文件
                  </pre>
                  <pre className="config-diff-cell config-diff-cell--empty">
                    空文件
                  </pre>
                </>
              ) : (
                diffRows.map((row, index) => (
                  <DiffLine key={`${row.kind}-${index}`} row={row} />
                ))
              )}
            </div>
          </section>
        </main>
      </div>
    </div>
  );
}

function DiffLine({ row }: { row: DiffRow }) {
  if (row.kind === "same") {
    return (
      <>
        <pre className="config-diff-cell">{row.oldLine || " "}</pre>
        <pre className="config-diff-cell">{row.newLine || " "}</pre>
      </>
    );
  }
  if (row.kind === "remove") {
    return (
      <>
        <pre className="config-diff-cell config-diff-cell--remove">
          - {row.oldLine || " "}
        </pre>
        <pre className="config-diff-cell config-diff-cell--blank"> </pre>
      </>
    );
  }
  return (
    <>
      <pre className="config-diff-cell config-diff-cell--blank"> </pre>
      <pre className="config-diff-cell config-diff-cell--add">
        + {row.newLine || " "}
      </pre>
    </>
  );
}
