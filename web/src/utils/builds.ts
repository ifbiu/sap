import type { Build } from "../api/types";

/** Build 名称后缀常为时间戳，用于按新旧排序。 */
export function buildRecencyKey(name: string): bigint {
  const i = name.lastIndexOf("-");
  if (i < 0) return 0n;
  try {
    return BigInt(name.slice(i + 1));
  } catch {
    return 0n;
  }
}

export function sortBuildsNewestFirst(builds: Build[]): Build[] {
  return [...builds].sort(
    (a, b) =>
      Number(buildRecencyKey(b.name) - buildRecencyKey(a.name)) ||
      b.name.localeCompare(a.name)
  );
}

export function tektonPipelineRunUrl(
  project: string,
  pipelineRun?: string
): string | null {
  if (!pipelineRun) return null;
  return `http://tekton.candide.local/#/namespaces/sap-${project}/pipelineruns/${pipelineRun}`;
}
