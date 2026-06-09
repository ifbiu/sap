import type { Operation } from "../api/types";

export type OperationPhaseFilter = "all" | "running" | "succeeded" | "failed";

const RUNNING_PHASES = new Set(["Pending", "Submitted", "Running"]);
const FAILED_PHASES = new Set(["Failed", "Error", "Timeout", "Canceled"]);

export function operationPhaseCategory(phase?: string): OperationPhaseFilter {
  const value = (phase ?? "Pending").trim();
  if (RUNNING_PHASES.has(value)) return "running";
  if (value === "Succeeded") return "succeeded";
  if (FAILED_PHASES.has(value)) return "failed";
  return "all";
}

export function matchesOperationPhaseFilter(
  op: Operation,
  filter: OperationPhaseFilter
): boolean {
  if (filter === "all") return true;
  return operationPhaseCategory(op.phase) === filter;
}

export function matchesOperationApplicationFilter(
  op: Operation,
  application: string
): boolean {
  if (!application || application === "all") return true;
  return op.owner?.name === application;
}

export function matchesOperationTypeFilter(
  op: Operation,
  operationType: string
): boolean {
  if (!operationType || operationType === "all") return true;
  return op.operationType === operationType;
}

export function filterOperations(
  items: Operation[],
  filters: {
    application: string;
    phase: OperationPhaseFilter;
    operationType: string;
  }
): Operation[] {
  return items.filter(
    (op) =>
      matchesOperationApplicationFilter(op, filters.application) &&
      matchesOperationPhaseFilter(op, filters.phase) &&
      matchesOperationTypeFilter(op, filters.operationType)
  );
}

export function uniqueOperationApplications(items: Operation[]): string[] {
  const names = new Set<string>();
  for (const op of items) {
    const name = op.owner?.name?.trim();
    if (name) names.add(name);
  }
  return [...names].sort();
}

export function uniqueOperationTypes(items: Operation[]): string[] {
  const types = new Set<string>();
  for (const op of items) {
    const value = op.operationType?.trim();
    if (value) types.add(value);
  }
  return [...types].sort();
}

export function operationProgressLabel(op: Operation): string | null {
  const biz = op.business;
  if (!biz || biz.totalShards == null || biz.totalShards <= 0) return null;
  const processed = biz.processedShards ?? 0;
  const total = biz.totalShards;
  const pct =
    biz.progressPercentage != null
      ? Math.round(biz.progressPercentage)
      : Math.round((processed / total) * 100);
  return `${processed}/${total}（${pct}%）`;
}

export function formatOperationTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
}

export function operationsForApplication(
  items: Operation[],
  applicationName: string
): Operation[] {
  const app = applicationName.trim();
  if (!app) return [];
  return items.filter((op) => {
    const ownerName = op.owner?.name?.trim();
    if (ownerName !== app) return false;
    const kind = (op.owner?.kind ?? "Application").trim().toLowerCase();
    return kind === "" || kind === "application";
  });
}

export function sortOperationsNewestFirst(items: Operation[]): Operation[] {
  return [...items].sort((a, b) => {
    const ta = Date.parse(a.startedAt ?? "") || 0;
    const tb = Date.parse(b.startedAt ?? "") || 0;
    if (tb !== ta) return tb - ta;
    return b.name.localeCompare(a.name);
  });
}

export function hasActiveOperations(items: Operation[]): boolean {
  return items.some((op) => operationPhaseCategory(op.phase) === "running");
}
