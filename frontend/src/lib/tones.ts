import type { OpportunityStatus, ScanStatus } from "@/lib/types";

export type Tone =
  | "neutral"
  | "success"
  | "warning"
  | "danger"
  | "info"
  | "accent"
  | "violet";

const SCAN_TONES: Record<ScanStatus, Tone> = {
  queued: "info",
  running: "accent",
  completed: "success",
  failed: "danger",
  cancelled: "neutral",
};

export function scanStatusTone(status: ScanStatus): Tone {
  return SCAN_TONES[status] ?? "neutral";
}

const OPP_TONES: Record<OpportunityStatus, Tone> = {
  new: "neutral",
  investigating: "info",
  shortlisted: "violet",
  rejected: "danger",
  validated: "success",
  building: "accent",
};

export function oppStatusTone(status: OpportunityStatus): Tone {
  return OPP_TONES[status] ?? "neutral";
}

const CLASSIFICATION_TONES: Record<string, Tone> = {
  bug_report: "danger",
  feature_request: "info",
  performance_problem: "warning",
  reliability_problem: "warning",
  developer_experience_problem: "violet",
  documentation_problem: "neutral",
  security_concern: "danger",
  integration_limitation: "accent",
  operational_complexity: "warning",
  other: "neutral",
};

export function classificationTone(classification: string): Tone {
  return CLASSIFICATION_TONES[classification] ?? "neutral";
}

/** Tone for a 0..100 total score. */
export function scoreTone(score: number): Tone {
  if (score >= 80) return "success";
  if (score >= 60) return "accent";
  if (score >= 40) return "warning";
  return "danger";
}
