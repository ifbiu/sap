import {
  businessStatusLabel,
  operationPhaseLabel,
} from "../utils/labels";
import { operationPhaseCategory } from "../utils/operations";

export function operationPhaseTagClass(phase?: string): string {
  const category = operationPhaseCategory(phase);
  if (category === "succeeded") return "tag--ok";
  if (category === "failed") return "tag--err";
  if (category === "running") return "tag--warn";
  return "tag--neutral";
}

export function businessStatusTagClass(status?: string): string {
  const value = (status ?? "").toLowerCase();
  if (value === "completed") return "tag--ok";
  if (value === "failed" || value === "timeout" || value === "canceled") {
    return "tag--err";
  }
  if (value === "processing" || value === "pending") return "tag--warn";
  return "tag--neutral";
}

export function OperationPhaseTag({ phase }: { phase?: string }) {
  return (
    <span className={`tag ${operationPhaseTagClass(phase)}`}>
      {operationPhaseLabel(phase)}
    </span>
  );
}

export function OperationBusinessTag({ status }: { status?: string }) {
  return (
    <span className={`tag ${businessStatusTagClass(status)}`}>
      {businessStatusLabel(status)}
    </span>
  );
}
