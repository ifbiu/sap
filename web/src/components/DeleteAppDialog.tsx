import { useState } from "react";
import type { DeleteApplicationCleanup } from "../api/types";

export const defaultDeleteCleanup = (): DeleteApplicationCleanup => ({
  application: true,
  deployGit: true,
  tekton: true,
  argocd: true,
  runtime: true,
  gitlab: false,
  harbor: false,
});

type Option = {
  key: keyof DeleteApplicationCleanup;
  label: string;
  hint: string;
  required?: boolean;
  disabled?: boolean;
};

const OPTIONS: Option[] = [
  {
    key: "application",
    label: "SAP 应用记录",
    hint: "删除 Application CR（必选）",
    required: true,
  },
  {
    key: "deployGit",
    label: "Deploy 仓库 manifest",
    hint: "从 GitLab sap/deploy 移除 Knative 配置目录",
  },
  {
    key: "tekton",
    label: "Tekton 构建",
    hint: "删除 Build CR 与 PipelineRun",
  },
  {
    key: "argocd",
    label: "Argo CD 应用",
    hint: "删除 argocd 命名空间中的 Argo Application",
  },
  {
    key: "runtime",
    label: "Knative 运行时",
    hint: "删除 Knative Service 与 DomainMapping",
  },
  {
    key: "gitlab",
    label: "GitLab 源码仓库",
    hint: "永久删除 GitLab 上的项目（不可恢复，请谨慎）",
  },
  {
    key: "harbor",
    label: "Harbor 镜像",
    hint: "暂未实现，勾选后仅提示需在 Harbor 手动清理",
    disabled: true,
  },
];

export function DeleteAppDialog({
  appName,
  open,
  busy,
  error,
  onClose,
  onConfirm,
}: {
  appName: string;
  open: boolean;
  busy: boolean;
  error: string | null;
  onClose: () => void;
  onConfirm: (cleanup: DeleteApplicationCleanup) => void;
}) {
  const [cleanup, setCleanup] = useState<DeleteApplicationCleanup>(
    defaultDeleteCleanup
  );

  if (!open) {
    return null;
  }

  const toggle = (key: keyof DeleteApplicationCleanup, checked: boolean) => {
    if (key === "application") {
      return;
    }
    setCleanup((prev) => ({ ...prev, [key]: checked }));
  };

  return (
    <div className="modal-overlay" role="presentation" onClick={onClose}>
      <div
        className="modal-card"
        role="dialog"
        aria-labelledby="delete-app-title"
        onClick={(e) => e.stopPropagation()}
      >
        <h2 id="delete-app-title">删除应用 · {appName}</h2>
        <p className="muted">
          选择要一并清理的资源。未勾选的项将保留在平台上。
        </p>

        <ul className="delete-options">
          {OPTIONS.map((opt) => (
            <li key={opt.key}>
              <label className="delete-option">
                <input
                  type="checkbox"
                  checked={cleanup[opt.key]}
                  disabled={busy || opt.required || opt.disabled}
                  onChange={(e) => toggle(opt.key, e.target.checked)}
                />
                <span>
                  <strong>{opt.label}</strong>
                  <span className="field-hint">{opt.hint}</span>
                </span>
              </label>
            </li>
          ))}
        </ul>

        {error && <p className="form-error">{error}</p>}

        <div className="form-actions">
          <button
            type="button"
            className="btn-danger"
            disabled={busy}
            onClick={() => onConfirm(cleanup)}
          >
            {busy ? "删除中…" : "确认删除"}
          </button>
          <button
            type="button"
            className="btn-secondary"
            disabled={busy}
            onClick={onClose}
          >
            取消
          </button>
        </div>
      </div>
    </div>
  );
}
