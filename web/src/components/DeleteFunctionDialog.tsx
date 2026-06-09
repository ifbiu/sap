import { useState } from "react";
import type { DeleteFunctionCleanup } from "../api/types";

export const defaultDeleteFunctionCleanup = (): DeleteFunctionCleanup => ({
  function: true,
  application: true,
  workspace: true,
  schedules: true,
  deployGit: true,
  tekton: true,
  argocd: true,
  runtime: true,
  gitlab: false,
  harbor: false,
});

type Option = {
  key: keyof DeleteFunctionCleanup;
  label: string;
  hint: string;
  required?: boolean;
  disabled?: boolean;
};

const OPTIONS: Option[] = [
  {
    key: "function",
    label: "SAP 函数记录",
    hint: "删除 Function CR（必选）",
    required: true,
  },
  {
    key: "application",
    label: "关联应用记录",
    hint: "删除函数发布时创建的 Application CR",
  },
  {
    key: "workspace",
    label: "OpenVSCode 工作区",
    hint: "删除编辑器 Deployment、Service 与源码快照 ConfigMap",
  },
  {
    key: "schedules",
    label: "定时触发",
    hint: "删除引用该函数的 Schedule",
  },
  {
    key: "deployGit",
    label: "Deploy 仓库 manifest",
    hint: "从 GitLab sap/deploy 移除发布配置目录",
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

export function DeleteFunctionDialog({
  functionName,
  open,
  busy,
  error,
  onClose,
  onConfirm,
}: {
  functionName: string;
  open: boolean;
  busy: boolean;
  error: string | null;
  onClose: () => void;
  onConfirm: (cleanup: DeleteFunctionCleanup) => void;
}) {
  const [cleanup, setCleanup] = useState<DeleteFunctionCleanup>(
    defaultDeleteFunctionCleanup
  );

  if (!open) {
    return null;
  }

  const toggle = (key: keyof DeleteFunctionCleanup, checked: boolean) => {
    if (key === "function") {
      return;
    }
    setCleanup((prev) => ({ ...prev, [key]: checked }));
  };

  return (
    <div className="modal-overlay" role="presentation" onClick={onClose}>
      <div
        className="modal-card"
        role="dialog"
        aria-labelledby="delete-function-title"
        onClick={(e) => e.stopPropagation()}
      >
        <h2 id="delete-function-title">删除函数 · {functionName}</h2>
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
