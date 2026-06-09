import { FormEvent, useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { api, clearToken, isAuthenticated, setToken } from "../api/client";

export function LoginPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const from =
    (location.state as { from?: { pathname?: string } } | null)?.from
      ?.pathname ?? "/projects";

  const [token, setTokenInput] = useState("dev-token");
  const [error, setError] = useState<string | null>(null);
  const [checking, setChecking] = useState(false);

  useEffect(() => {
    if (isAuthenticated()) {
      navigate(from, { replace: true });
    }
  }, [from, navigate]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const value = token.trim();
    if (!value) {
      setError("请输入 Token");
      return;
    }
    setError(null);
    setChecking(true);
    try {
      setToken(value);
      await api.health();
      await api.listProjects();
      navigate(from, { replace: true });
    } catch (err) {
      clearToken();
      setError(
        err instanceof Error
          ? err.message
          : "无法连接 API，请先执行 make run-api"
      );
    } finally {
      setChecking(false);
    }
  }

  return (
    <div className="login-page">
      <form className="login-card" onSubmit={handleSubmit}>
        <h1>SAP 控制台</h1>
        <p className="hint">
          开发模式：输入 Access Token，登录后将以{" "}
          <code>Authorization: Bearer</code> 访问 API。
        </p>
        <label>
          Access Token
          <input
            type="password"
            value={token}
            onChange={(e) => setTokenInput(e.target.value)}
            autoComplete="off"
            placeholder="dev-token"
          />
        </label>
        {error && <p className="form-error">{error}</p>}
        <button type="submit" disabled={checking}>
          {checking ? "验证连接中…" : "登录"}
        </button>
      </form>
    </div>
  );
}
