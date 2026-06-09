import axios, { AxiosError, type AxiosRequestConfig } from "axios";
import { clearToken, getToken } from "../auth/token";
import type {
  Application,
  ApplicationConfigFilesResponse,
  ApplicationConfigFile,
  Build,
  CreateApplicationRequest,
  CreateBuildRequest,
  CreateFunctionDraftRequest,
  CreateFunctionScheduleRequest,
  CreateProjectRequest,
  DeleteApplicationRequest,
  DeleteApplicationResponse,
  DeleteFunctionRequest,
  DeleteFunctionResponse,
  FunctionResource,
  GenerateFunctionRequest,
  GenerateFunctionResponse,
  GitGroup,
  GitProject,
  LogsLink,
  LogsResponse,
  PatchApplicationRequest,
  PatchProjectRequest,
  PatchScheduleRequest,
  Project,
  PublishFunctionRequest,
  PublishFunctionResponse,
  SaveFunctionWorkspaceRequest,
  SaveFunctionWorkspaceResponse,
  SaveApplicationConfigFileRequest,
  Schedule,
  SourceStatus,
  CreateScheduleRequest,
  StartFunctionWorkspaceRequest,
  StartFunctionWorkspaceResponse,
  SyncFunctionWorkspaceResponse,
  TriggerScheduleResponse,
  Operation,
} from "./types";

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public body?: unknown
  ) {
    super(message);
    this.name = "ApiError";
  }
}

function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) {
    return err;
  }
  if (axios.isAxiosError(err)) {
    const ax = err as AxiosError<{ message?: string; error?: string }>;
    const status = ax.response?.status ?? 0;
    const data = ax.response?.data;
    const msg =
      data?.message ?? data?.error ?? ax.message ?? "请求失败";
    return new ApiError(msg, status, data);
  }
  if (err instanceof Error) {
    return new ApiError(err.message, 0);
  }
  return new ApiError("请求失败", 0);
}

/** Shared axios instance with auth header and 401 redirect to login. */
export const http = axios.create({
  baseURL: "",
  headers: { "Content-Type": "application/json" },
  timeout: 60_000,
});

http.interceptors.request.use((config) => {
  const token = getToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

http.interceptors.response.use(
  (response) => response,
  (error) => {
    if (axios.isAxiosError(error) && error.response?.status === 401) {
      clearToken();
      const path = window.location.pathname;
      if (!path.startsWith("/login")) {
        window.location.assign(
          `/login?from=${encodeURIComponent(path + window.location.search)}`
        );
      }
    }
    return Promise.reject(error);
  }
);

async function request<T>(config: AxiosRequestConfig): Promise<T> {
  try {
    const res = await http.request<T>(config);
    return res.data;
  } catch (err) {
    throw toApiError(err);
  }
}

export const api = {
  health: () => request<{ status: string }>({ url: "/health", method: "GET" }),

  listProjects: () =>
    request<Project[]>({ url: "/api/v1/projects", method: "GET" }),

  getProject: (name: string) =>
    request<Project>({
      url: `/api/v1/projects/${encodeURIComponent(name)}`,
      method: "GET",
    }),

  createProject: (body: CreateProjectRequest) =>
    request<Project>({
      url: "/api/v1/projects",
      method: "POST",
      data: body,
    }),

  updateProject: (name: string, body: PatchProjectRequest) =>
    request<Project>({
      url: `/api/v1/projects/${encodeURIComponent(name)}`,
      method: "PATCH",
      data: body,
    }),

  deleteProject: (name: string) =>
    request<void>({
      url: `/api/v1/projects/${encodeURIComponent(name)}`,
      method: "DELETE",
    }),

  listApplications: (project: string) =>
    request<Application[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications`,
      method: "GET",
    }),

  getApplication: (project: string, name: string) =>
    request<Application>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(name)}`,
      method: "GET",
    }),

  createApplication: (project: string, body: CreateApplicationRequest) =>
    request<Application>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications`,
      method: "POST",
      data: body,
    }),

  updateApplication: (
    project: string,
    appName: string,
    body: PatchApplicationRequest
  ) =>
    request<Application>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}`,
      method: "PATCH",
      data: body,
    }),

  deleteApplication: (
    project: string,
    appName: string,
    body: DeleteApplicationRequest
  ) =>
    request<DeleteApplicationResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}`,
      method: "DELETE",
      data: body,
    }),

  listApplicationConfigFiles: (project: string, appName: string) =>
    request<ApplicationConfigFilesResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/configs`,
      method: "GET",
    }),

  saveApplicationConfigFile: (
    project: string,
    appName: string,
    body: SaveApplicationConfigFileRequest
  ) =>
    request<ApplicationConfigFile>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/configs/files`,
      method: "PUT",
      data: body,
    }),

  listSchedules: (project: string) =>
    request<Schedule[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules`,
      method: "GET",
    }),

  getSchedule: (project: string, schedule: string) =>
    request<Schedule>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}`,
      method: "GET",
    }),

  createSchedule: (project: string, body: CreateScheduleRequest) =>
    request<Schedule>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules`,
      method: "POST",
      data: body,
    }),

  patchSchedule: (
    project: string,
    schedule: string,
    body: PatchScheduleRequest
  ) =>
    request<Schedule>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}`,
      method: "PATCH",
      data: body,
    }),

  deleteSchedule: (project: string, schedule: string) =>
    request<void>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}`,
      method: "DELETE",
    }),

  triggerSchedule: (project: string, schedule: string) =>
    request<TriggerScheduleResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}/runs`,
      method: "POST",
    }),

  getFunction: (project: string, name: string) =>
    request<FunctionResource>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}`,
      method: "GET",
    }),

  listFunctions: (project: string) =>
    request<FunctionResource[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions`,
      method: "GET",
    }),

  deleteFunction: (
    project: string,
    name: string,
    body: DeleteFunctionRequest
  ) =>
    request<DeleteFunctionResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}`,
      method: "DELETE",
      data: body,
    }),

  createFunctionDraft: (project: string, body: CreateFunctionDraftRequest) =>
    request<FunctionResource>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/drafts`,
      method: "POST",
      data: body,
    }),

  generateFunction: (
    project: string,
    name: string,
    body: GenerateFunctionRequest = {}
  ) =>
    request<GenerateFunctionResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/generate`,
      method: "POST",
      data: body,
    }),

  startFunctionWorkspace: (
    project: string,
    name: string,
    body: StartFunctionWorkspaceRequest = {}
  ) =>
    request<StartFunctionWorkspaceResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/workspace`,
      method: "POST",
      data: body,
    }),

  saveFunctionWorkspace: (
    project: string,
    name: string,
    body: SaveFunctionWorkspaceRequest = {}
  ) =>
    request<SaveFunctionWorkspaceResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/save`,
      method: "POST",
      data: body,
    }),

  syncFunctionWorkspace: (project: string, name: string, branch?: string) =>
    request<SyncFunctionWorkspaceResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/workspace/sync`,
      method: "POST",
      data: branch ? { branch } : {},
    }),

  publishFunction: (
    project: string,
    name: string,
    body: PublishFunctionRequest = {}
  ) =>
    request<PublishFunctionResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/publish`,
      method: "POST",
      data: body,
    }),

  triggerFunctionBuild: (project: string, name: string, gitRevision?: string) =>
    request<Build>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/builds`,
      method: "POST",
      data: gitRevision ? { gitRevision } : {},
    }),

  createFunctionSchedule: (
    project: string,
    name: string,
    body: CreateFunctionScheduleRequest
  ) =>
    request<Schedule>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/schedules`,
      method: "POST",
      data: body,
    }),

  listFunctionBuilds: (project: string, name: string) =>
    request<Build[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/builds`,
      method: "GET",
    }),

  getFunctionLogsLink: (project: string, name: string) =>
    request<LogsLink>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/logs/link`,
      method: "GET",
    }),

  getFunctionLogs: (project: string, name: string, tail = 100) =>
    request<LogsResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/functions/${encodeURIComponent(name)}/logs?tail=${tail}`,
      method: "GET",
    }),

  listBuilds: (project: string, appName: string) =>
    request<Build[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/builds`,
      method: "GET",
    }),

  getBuild: (project: string, appName: string, buildId: string) =>
    request<Build>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/builds/${encodeURIComponent(buildId)}`,
      method: "GET",
    }),

  createBuild: (
    project: string,
    appName: string,
    body: CreateBuildRequest = {}
  ) =>
    request<Build>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/builds`,
      method: "POST",
      data: body,
    }),

  getLogsLink: (project: string, appName: string, buildName?: string) =>
    request<LogsLink>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/logs/link${
        buildName ? `?build=${encodeURIComponent(buildName)}` : ""
      }`,
      method: "GET",
    }),

  getLogs: (project: string, appName: string, tail = 100, buildName?: string) =>
    request<LogsResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/logs?tail=${tail}${
        buildName ? `&build=${encodeURIComponent(buildName)}` : ""
      }`,
      method: "GET",
    }),

  getScheduleLogsLink: (project: string, schedule: string) =>
    request<LogsLink>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}/logs/link`,
      method: "GET",
    }),

  getScheduleLogs: (project: string, schedule: string, tail = 100) =>
    request<LogsResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/schedules/${encodeURIComponent(schedule)}/logs?tail=${tail}`,
      method: "GET",
    }),

  listGitGroups: () =>
    request<GitGroup[]>({ url: "/api/v1/git/groups", method: "GET" }),

  listGitProjects: (group: string) =>
    request<GitProject[]>({
      url: `/api/v1/git/groups/${encodeURIComponent(group)}/projects`,
      method: "GET",
    }),

  getSourceStatus: (project: string, appName: string) =>
    request<SourceStatus>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/applications/${encodeURIComponent(appName)}/source/status`,
      method: "GET",
    }),

  listOperations: (project: string) =>
    request<Operation[]>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/operations`,
      method: "GET",
    }),

  getOperation: (project: string, name: string) =>
    request<Operation>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/operations/${encodeURIComponent(name)}`,
      method: "GET",
    }),

  getOperationLogsLink: (project: string, operation: string) =>
    request<LogsLink>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/operations/${encodeURIComponent(operation)}/logs/link`,
      method: "GET",
    }),

  getOperationLogs: (
    project: string,
    operation: string,
    tail = 100,
    opts?: { prioritizeErrors?: boolean }
  ) => {
    const params = new URLSearchParams({ tail: String(tail) });
    if (opts?.prioritizeErrors) {
      params.set("prioritizeErrors", "1");
    }
    return request<LogsResponse>({
      url: `/api/v1/projects/${encodeURIComponent(project)}/operations/${encodeURIComponent(operation)}/logs?${params}`,
      method: "GET",
    });
  },
};

// Re-export token helpers for pages that set/clear on login/logout.
export { clearToken, getToken, setToken } from "../auth/token";
export { isAuthenticated } from "../auth/token";
