/** API DTOs aligned with sap-api-server JSON responses. */

export interface Project {
  name: string;
  displayName?: string;
  domain?: string;
  phase?: string;
  namespace?: string;
  build?: ProjectBuild;
  counts: ProjectCounts;
  canDelete: boolean;
}

export interface ProjectCounts {
  applications: number;
  functions: number;
  schedules: number;
  builds: number;
}

export interface ProjectQuota {
  cpu?: string;
  memory?: string;
  maxApplications?: number;
}

export interface ProjectBuild {
  args?: Record<string, string>;
}

export interface CreateProjectRequest {
  name: string;
  displayName?: string;
  domain?: string;
  quota?: ProjectQuota;
  build?: ProjectBuild;
}

export interface PatchProjectRequest {
  displayName?: string;
  domain?: string;
  quota?: ProjectQuota;
  build?: ProjectBuild;
}

export interface ApplicationSource {
  gitUrl: string;
  branch?: string;
  subPath?: string;
  dockerfile?: string;
}

export interface ApplicationScaling {
  minScale?: number;
  maxScale?: number;
  targetConcurrency?: number;
}

export interface ApplicationRoute {
  hosts?: string[];
  paths?: string[];
}

export interface ApplicationResources {
  cpu?: string;
  memory?: string;
}

export interface ApplicationProbe {
  type?: "tcp" | "http";
  path?: string;
  port?: number;
  initialDelaySeconds?: number;
  periodSeconds?: number;
  timeoutSeconds?: number;
  failureThreshold?: number;
}

export interface ApplicationHealthChecks {
  readiness?: ApplicationProbe;
  liveness?: ApplicationProbe;
}

export interface Application {
  name: string;
  project: string;
  runtime: string;
  phase?: string;
  url?: string;
  image?: string;
  build?: string;
  ready: boolean;
  synced: boolean;
  source?: ApplicationSource;
  port?: number;
  scaling?: ApplicationScaling;
  resources?: ApplicationResources;
  healthChecks?: ApplicationHealthChecks;
  route?: ApplicationRoute;
}

export interface ApplicationConfigFile {
  mountPath: string;
  key?: string;
  size: number;
  content?: string;
}

export interface ApplicationConfigFilesResponse {
  configMap: string;
  files: ApplicationConfigFile[];
}

export interface SaveApplicationConfigFileRequest {
  mountPath: string;
  content: string;
}

export interface CreateApplicationRequest {
  name: string;
  source: ApplicationSource;
  port?: number;
  route?: ApplicationRoute;
  scaling?: ApplicationScaling;
  resources?: ApplicationResources;
  healthChecks?: ApplicationHealthChecks;
}

export interface PatchApplicationRequest {
  source?: Partial<ApplicationSource>;
  port?: number;
  route?: ApplicationRoute;
  scaling?: ApplicationScaling;
  resources?: ApplicationResources;
  healthChecks?: ApplicationHealthChecks;
}

/** Resources to remove when deleting an application. */
export interface DeleteApplicationCleanup {
  application: boolean;
  deployGit: boolean;
  tekton: boolean;
  argocd: boolean;
  runtime: boolean;
  gitlab: boolean;
  harbor: boolean;
}

export interface DeleteApplicationRequest {
  cleanup: DeleteApplicationCleanup;
}

export interface DeleteApplicationResult {
  item: string;
  deleted?: boolean;
  skipped?: boolean;
  error?: string;
}

export interface DeleteApplicationResponse {
  results: DeleteApplicationResult[];
}

/** Resources to remove when deleting a function. */
export interface DeleteFunctionCleanup {
  function: boolean;
  application: boolean;
  workspace: boolean;
  schedules: boolean;
  deployGit: boolean;
  tekton: boolean;
  argocd: boolean;
  runtime: boolean;
  gitlab: boolean;
  harbor: boolean;
}

export interface DeleteFunctionRequest {
  cleanup: DeleteFunctionCleanup;
}

export interface DeleteFunctionResponse {
  results: DeleteApplicationResult[];
}

export interface Build {
  name: string;
  application: string;
  phase?: string;
  image?: string;
  gitRevision?: string;
  pipelineRun?: string;
  message?: string;
}

export interface CreateBuildRequest {
  gitRevision?: string;
}

export interface EnvVarSource {
  secretKeyRef?: {
    name: string;
    key?: string;
  };
}

export interface EnvVar {
  name: string;
  value?: string;
  valueFrom?: EnvVarSource;
}

export interface SecretRef {
  name: string;
}

export interface JobTemplate {
  image?: string;
  command?: string[];
  args?: string[];
  env?: EnvVar[];
  secrets?: SecretRef[];
}

export interface ScheduleJobTemplate {
  timeoutSeconds?: number;
  parallelism?: number;
  backoffLimit?: number;
  resources?: {
    cpu?: string;
    memory?: string;
  };
}

export interface Schedule {
  name: string;
  project: string;
  triggerType?: "Cron" | "Once" | "Times";
  cron?: string;
  runAt?: string;
  runTimes?: string[];
  timezone?: string;
  applicationRef?: string;
  functionRef?: string;
  template?: JobTemplate;
  jobTemplate?: ScheduleJobTemplate;
  lastScheduleTime?: string;
  lastRunStatus?: string;
  lastRunMessage?: string;
}

export interface FunctionSource {
  mode?: string;
  repoURL?: string;
  branch?: string;
  path?: string;
}

export interface FunctionBuild {
  strategy?: string;
  dockerfile?: string;
}

export type FunctionLanguage = "python" | "golang" | "rust";
export type FunctionRuntime = "http" | "worker";

export interface FunctionResource {
  name: string;
  project: string;
  language: FunctionLanguage;
  runtime: FunctionRuntime;
  phase?: string;
  image?: string;
  url?: string;
  latestBuild?: string;
  commitSHA?: string;
  source: FunctionSource;
  entrypoint?: string;
  build?: FunctionBuild;
  route?: {
    hosts?: string[];
    paths?: string[];
  };
  scheduleRefs?: string[];
}

export interface CreateFunctionDraftRequest {
  name: string;
  language: FunctionLanguage;
  runtime: FunctionRuntime;
  description?: string;
  entrypoint?: string;
  source?: FunctionSource;
  build?: FunctionBuild;
  route?: {
    hosts?: string[];
    paths?: string[];
  };
}

export interface GenerateFunctionRequest {
  language?: FunctionLanguage;
  runtime?: FunctionRuntime;
  description?: string;
  template?: string;
  overwrite?: boolean;
}

export interface GenerateFunctionResponse {
  name: string;
  project: string;
  language: FunctionLanguage;
  runtime: FunctionRuntime;
  entrypoint: string;
  files: Array<{ path: string; content: string }>;
}

export interface StartFunctionWorkspaceRequest {
  image?: string;
}

export interface StartFunctionWorkspaceResponse {
  function: string;
  project: string;
  deployment: string;
  service: string;
  configMap: string;
  editorUrl: string;
  status: string;
}

export interface SyncFunctionWorkspaceResponse {
  function: string;
  project: string;
  configMap: string;
  branch: string;
  commitSHA?: string;
  snapshotSHA: string;
  files: number;
  restarted: boolean;
}

export interface SaveFunctionWorkspaceRequest {
  message?: string;
  branch?: string;
}

export interface SaveFunctionWorkspaceResponse {
  function: string;
  project: string;
  configMap: string;
  snapshotSHA: string;
  commitSHA?: string;
  gitUrl?: string;
  gitSaved: boolean;
  warning?: string;
  files: Array<{ path: string; content: string }>;
}

export interface PublishFunctionRequest {
  message?: string;
  runtime?: "http" | "worker";
  buildStrategy?: string;
  branch?: string;
  port?: number;
  route?: ApplicationRoute;
  scaling?: ApplicationScaling;
  env?: Array<{ name: string; value?: string }>;
}

export interface PublishFunctionResponse {
  function: string;
  project: string;
  application?: Application;
  build: Build;
  snapshotSHA: string;
  commitSHA: string;
  gitUrl: string;
  url?: string;
  warning?: string;
}

export interface CreateFunctionScheduleRequest {
  name: string;
  triggerType?: "Cron" | "Once" | "Times";
  cron?: string;
  runAt?: string;
  runTimes?: string[];
  timezone?: string;
  template?: JobTemplate;
  jobTemplate?: ScheduleJobTemplate;
}

export interface CreateScheduleRequest {
  name: string;
  triggerType?: "Cron" | "Once" | "Times";
  cron?: string;
  runAt?: string;
  runTimes?: string[];
  timezone?: string;
  applicationRef?: string;
  functionRef?: string;
  template?: JobTemplate;
  jobTemplate?: ScheduleJobTemplate;
}

export interface PatchScheduleRequest {
  triggerType?: "Cron" | "Once" | "Times";
  cron?: string;
  runAt?: string;
  runTimes?: string[];
  timezone?: string;
  applicationRef?: string;
  functionRef?: string;
  template?: JobTemplate;
  jobTemplate?: ScheduleJobTemplate;
}

export interface TriggerScheduleResponse {
  project: string;
  schedule: string;
  job: string;
  status: string;
  message?: string;
  started?: string;
}

export interface LogsLink {
  project: string;
  application?: string;
  function?: string;
  schedule?: string;
  operation?: string;
  build?: string;
  namespace: string;
  logql: string;
  grafanaUrl: string;
  tektonUrl?: string;
  pipelineRun?: string;
  workflowName?: string;
  argoWorkflowUrl?: string;
}

export interface LogLine {
  timestamp: string;
  line: string;
}

export interface GitGroup {
  id: number;
  name: string;
  path: string;
  fullPath: string;
}

export interface GitProject {
  name: string;
  path: string;
  pathWithNamespace?: string;
  httpUrlToRepo?: string;
  webUrl?: string;
  defaultBranch?: string;
  emptyRepo: boolean;
}

export interface SourceStatus {
  ready: boolean;
  phase: string;
  message: string;
  hint?: string;
  gitUrl?: string;
  branch?: string;
  group?: string;
  repo?: string;
  gitlabWebUrl?: string;
  gitlabEnabled: boolean;
}

export interface LogsResponse {
  project: string;
  application?: string;
  function?: string;
  schedule?: string;
  operation?: string;
  build?: string;
  pipelineRun?: string;
  workflowName?: string;
  argoWorkflowUrl?: string;
  logql: string;
  grafanaUrl: string;
  lines: LogLine[];
}

export interface OperationOwner {
  kind: string;
  name: string;
}

export interface OperationBusiness {
  taskType?: string;
  taskId?: string;
  status?: string;
  processedShards?: number;
  totalShards?: number;
  progressPercentage?: number;
  backupVersion?: string;
  restoreVersion?: string;
  errorMessage?: string;
  suspectedOrphan?: boolean;
  orphanReason?: string;
  statusMismatch?: boolean;
  fetchError?: string;
  updatedAt?: string;
}

export interface Operation {
  name: string;
  project: string;
  owner: OperationOwner;
  operationType: string;
  idempotencyKey?: string;
  image?: string;
  command?: string[];
  args?: string[];
  phase?: string;
  workflowName?: string;
  businessStatus?: string;
  business?: OperationBusiness;
  message?: string;
  startedAt?: string;
  finishedAt?: string;
  timeoutSeconds?: number;
}
