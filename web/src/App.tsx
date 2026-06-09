import { lazy, Suspense } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { isAuthenticated } from "./auth/token";
import { RequireAuth } from "./auth/RequireAuth";
import { MainLayout } from "./layouts/MainLayout";
import { AppBuildsPage } from "./pages/AppBuildsPage";
import { AppLogsPage } from "./pages/AppLogsPage";
import { AppDetailPage } from "./pages/AppDetailPage";
import { AppRuntimeSettingsPage } from "./pages/AppRuntimeSettingsPage";
import { AppsPage } from "./pages/AppsPage";
import { FunctionEditorPage } from "./pages/FunctionEditorPage";
import { FunctionsPage } from "./pages/FunctionsPage";
import { NewAppPage } from "./pages/NewAppPage";
import { NewFunctionPage } from "./pages/NewFunctionPage";
import { LoginPage } from "./pages/LoginPage";
import { NewProjectPage } from "./pages/NewProjectPage";
import { ProjectsPage } from "./pages/ProjectsPage";
import { NewSchedulePage } from "./pages/NewSchedulePage";
import { ScheduleDetailPage } from "./pages/ScheduleDetailPage";
import { ScheduleLogsPage } from "./pages/ScheduleLogsPage";
import { OperationDetailPage } from "./pages/OperationDetailPage";
import { OperationsPage } from "./pages/OperationsPage";
import { SchedulesPage } from "./pages/SchedulesPage";

const AppConfigFilesPage = lazy(() =>
  import("./pages/AppConfigFilesPage").then((module) => ({
    default: module.AppConfigFilesPage,
  }))
);

function RootRedirect() {
  return (
    <Navigate to={isAuthenticated() ? "/projects" : "/login"} replace />
  );
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <MainLayout />
          </RequireAuth>
        }
      >
        <Route path="/" element={<Navigate to="/projects" replace />} />
        <Route path="/projects" element={<ProjectsPage />} />
        <Route path="/projects/new" element={<NewProjectPage />} />
        <Route path="/projects/:project/apps" element={<AppsPage />} />
        <Route path="/projects/:project/apps/new" element={<NewAppPage />} />
        <Route path="/projects/:project/functions" element={<FunctionsPage />} />
        <Route
          path="/projects/:project/functions/new"
          element={<NewFunctionPage />}
        />
        <Route path="/projects/:project/schedules" element={<SchedulesPage />} />
        <Route
          path="/projects/:project/operations"
          element={<OperationsPage />}
        />
        <Route
          path="/projects/:project/operations/:operation"
          element={<OperationDetailPage />}
        />
        <Route
          path="/projects/:project/schedules/new"
          element={<NewSchedulePage />}
        />
        <Route
          path="/projects/:project/schedules/:name/logs"
          element={<ScheduleLogsPage />}
        />
        <Route
          path="/projects/:project/schedules/:name"
          element={<ScheduleDetailPage />}
        />
        <Route
          path="/projects/:project/functions/:name/editor"
          element={<FunctionEditorPage />}
        />
        <Route
          path="/projects/:project/apps/:name/builds"
          element={<AppBuildsPage />}
        />
        <Route
          path="/projects/:project/apps/:name/logs"
          element={<AppLogsPage />}
        />
        <Route
          path="/projects/:project/apps/:name/configs"
          element={
            <Suspense fallback={<p className="muted">加载配置编辑器中…</p>}>
              <AppConfigFilesPage />
            </Suspense>
          }
        />
        <Route
          path="/projects/:project/apps/:name/settings"
          element={<AppRuntimeSettingsPage />}
        />
        <Route
          path="/projects/:project/apps/:name"
          element={<AppDetailPage />}
        />
      </Route>
      <Route path="*" element={<RootRedirect />} />
    </Routes>
  );
}
