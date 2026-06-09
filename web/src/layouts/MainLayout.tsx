import { Link, Outlet, useNavigate, useParams, useMatch } from "react-router-dom";
import { clearToken } from "../auth/token";

export function MainLayout() {
  const { project: projectParam } = useParams<{ project?: string }>();
  const appsMatch = useMatch("/projects/:project/apps/*");
  const functionsMatch = useMatch("/projects/:project/functions/*");
  const schedulesMatch = useMatch("/projects/:project/schedules/*");
  const operationsMatch = useMatch("/projects/:project/operations/*");
  const project =
    projectParam ??
    appsMatch?.params.project ??
    functionsMatch?.params.project ??
    schedulesMatch?.params.project ??
    operationsMatch?.params.project;
  const navigate = useNavigate();

  function logout() {
    clearToken();
    navigate("/login", { replace: true });
  }

  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="brand">SAP</div>
        <nav>
          <Link to="/projects">项目</Link>
          {project && (
            <>
              <Link to={`/projects/${project}/apps`}>应用</Link>
              <Link to={`/projects/${project}/functions`}>函数计算</Link>
              <Link to={`/projects/${project}/schedules`}>定时任务</Link>
              <Link to={`/projects/${project}/operations`}>运行记录</Link>
            </>
          )}
        </nav>
        <button type="button" className="logout" onClick={logout}>
          退出登录
        </button>
      </aside>
      <div className="main">
        <header className="topbar">
          <span className="topbar-title">
            Serverless Application Platform
          </span>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
