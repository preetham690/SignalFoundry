import type {
  EvidenceClassification,
  OpportunityStatus,
  ScanLimits,
  ScanStatus,
  ScoreDimension,
} from "@/lib/types";

// Canonical controlled vocabulary from the backend (models.AllClassifications).
export const CLASSIFICATIONS: EvidenceClassification[] = [
  "bug_report",
  "feature_request",
  "performance_problem",
  "reliability_problem",
  "developer_experience_problem",
  "documentation_problem",
  "security_concern",
  "integration_limitation",
  "operational_complexity",
  "other",
];

export const SCAN_STATUSES: ScanStatus[] = [
  "queued",
  "running",
  "completed",
  "failed",
  "cancelled",
];

export const OPPORTUNITY_STATUSES: OpportunityStatus[] = [
  "new",
  "investigating",
  "shortlisted",
  "rejected",
  "validated",
  "building",
];

export interface DimensionInfo {
  key: ScoreDimension;
  label: string;
  max: number;
}

// Mirrors models.DimensionMax / DimensionOrder in the backend.
export const SCORE_DIMENSIONS: DimensionInfo[] = [
  { key: "evidence_strength", label: "Evidence strength", max: 25 },
  { key: "problem_severity", label: "Problem severity", max: 20 },
  { key: "frequency_recurrence", label: "Frequency / recurrence", max: 20 },
  { key: "differentiation", label: "Differentiation", max: 20 },
  { key: "feasibility", label: "Feasibility", max: 15 },
];

export const SCORE_TOTAL_MAX = SCORE_DIMENSIONS.reduce(
  (sum, d) => sum + d.max,
  0,
);

// Backend defaults + hard caps (from internal/api/research.go).
export const DEFAULT_SCAN_LIMITS: ScanLimits = {
  max_repositories: 30,
  max_issues_per_repo: 15,
  max_comments_per_issue: 10,
  max_search_pages: 5,
};

export const SCAN_LIMIT_CAPS: ScanLimits = {
  max_repositories: 100,
  max_issues_per_repo: 50,
  max_comments_per_issue: 50,
  max_search_pages: 10,
};

// Human-readable labels for free-text fields.
export const CLASSIFICATION_LABELS: Record<string, string> = {
  bug_report: "Bug report",
  feature_request: "Feature request",
  performance_problem: "Performance",
  reliability_problem: "Reliability",
  developer_experience_problem: "Developer experience",
  documentation_problem: "Documentation",
  security_concern: "Security",
  integration_limitation: "Integration",
  operational_complexity: "Operations",
  other: "Other",
};

export const SCAN_STATUS_LABELS: Record<ScanStatus, string> = {
  queued: "Queued",
  running: "Running",
  completed: "Completed",
  failed: "Failed",
  cancelled: "Cancelled",
};

export const OPPORTUNITY_STATUS_LABELS: Record<OpportunityStatus, string> = {
  new: "New",
  investigating: "Investigating",
  shortlisted: "Shortlisted",
  rejected: "Rejected",
  validated: "Validated",
  building: "Building",
};

export function isTerminalScan(status: ScanStatus | undefined): boolean {
  return (
    status === "completed" ||
    status === "failed" ||
    status === "cancelled"
  );
}
