// TypeScript interfaces that mirror the SignalFoundry backend JSON contracts.
// Field names intentionally match the Go structs (snake_case) so that responses
// from the centralized API client can be assigned to these types directly.

// ---------------------------------------------------------------------------
// Pagination / envelope
// ---------------------------------------------------------------------------

export interface Meta {
  page: number;
  limit: number;
  total: number;
}

export interface Paged<T> {
  items: T[];
  meta: Meta;
}

export interface ErrorBody {
  code: string;
  message: string;
}

// ---------------------------------------------------------------------------
// Research / scans
// ---------------------------------------------------------------------------

export type ScanStatus =
  | "queued"
  | "running"
  | "completed"
  | "failed"
  | "cancelled";

export interface ScanLimits {
  max_repositories: number;
  max_issues_per_repo: number;
  max_comments_per_issue: number;
  max_search_pages: number;
}

export interface ScanProgress {
  phase: string;
  repositories_discovered: number;
  repositories_processed: number;
  issues_collected: number;
  evidence_records_created: number;
  last_error?: string;
  last_updated: string;
}

export interface Scan {
  id: number;
  name: string;
  objective: string;
  repo_queries: string[];
  issue_queries: string[];
  language_filter: string;
  min_stars: number;
  max_repo_age_days: number; // 0 = no limit
  limits: ScanLimits;
  status: ScanStatus;
  progress: ScanProgress;
  error_message: string;
  created_at: string;
  updated_at: string;
  started_at: string | null;
  completed_at: string | null;
  // Derived counters populated by the list / detail endpoints.
  repositories_inspected: number;
  issues_collected: number;
  opportunities_found: number;
}

export interface CreateScanRequest {
  name: string;
  objective: string;
  repo_queries?: string[];
  issue_queries?: string[];
  language?: string;
  min_stars?: number;
  max_repo_age_days?: number;
  limits?: ScanLimits;
}

export interface CreateScanResponse {
  scan: Scan;
  job_id: number;
}

export interface StartScanResponse {
  scan: Scan;
  job_id: number;
}

export interface CancelScanResponse {
  cancelled: boolean;
  scan_id: number;
  job_id?: number;
}

export interface ScanProgressResponse {
  scan_id: number;
  status: ScanStatus;
  progress: ScanProgress;
}

export interface ListScansParams {
  status?: ScanStatus | "";
  page?: number;
  limit?: number;
}

// ---------------------------------------------------------------------------
// Evidence
// ---------------------------------------------------------------------------

export type EvidenceClassification =
  | "bug_report"
  | "feature_request"
  | "performance_problem"
  | "reliability_problem"
  | "developer_experience_problem"
  | "documentation_problem"
  | "security_concern"
  | "integration_limitation"
  | "operational_complexity"
  | "other";

export interface Evidence {
  id: number;
  scan_id: number;
  repository_id: number | null;
  issue_id: number | null;
  source_type: string;
  source_url: string;
  title: string;
  content: string;
  author: string;
  engagement: number;
  extracted_problem: string;
  classification: string;
  confidence: number;
  created_at: string;
}

// Evidence rows returned by the API include two derived fields.
export interface EvidenceItem extends Evidence {
  repository: string;
  issue_number: number;
}

export interface ListEvidenceParams {
  scan_id?: number;
  repository?: string;
  classification?: string;
  date_from?: string;
  date_to?: string;
  min_engagement?: number;
  min_confidence?: number;
  page?: number;
  limit?: number;
}

// ---------------------------------------------------------------------------
// Opportunities
// ---------------------------------------------------------------------------

export type OpportunityStatus =
  | "new"
  | "investigating"
  | "shortlisted"
  | "rejected"
  | "validated"
  | "building";

export type ScoreDimension =
  | "evidence_strength"
  | "problem_severity"
  | "frequency_recurrence"
  | "differentiation"
  | "feasibility";

export interface OpportunityScore {
  dimension: ScoreDimension;
  score: number;
  explanation: string;
  is_manual: boolean;
}

export interface EvidenceIndependence {
  supporting_issue_count: number;
  supporting_repository_count: number;
  supporting_author_count: number;
  independent_repository_count: number;
  latest_evidence_at?: string;
  oldest_evidence_at?: string;
  signal_label: string;
}

export interface Opportunity {
  id: number;
  title: string;
  problem_statement: string;
  target_users: string[];
  problem_frequency: string;
  current_workarounds: string[];
  existing_solutions: string[];
  identified_gap: string;
  proposed_product: string;
  differentiation: string;
  open_source_foundation: string[];
  evidence_ids: number[];
  risks: string[];
  assumptions: string[];
  confidence: number;
  band: string;
  evidence_count: number;
  scores: OpportunityScore[];
  score_total: number;
  status: OpportunityStatus;
  notes: string;
  scan_ids: number[];
  created_at: string;
  updated_at: string;
  // Evidence independence metrics (optional, populated by detail endpoint).
  evidence_independence?: EvidenceIndependence;
}

export interface OpportunityNote {
  id: number;
  opportunity_id: number;
  body: string;
  created_at: string;
}

export interface OpportunityDetail {
  opportunity: Opportunity;
  notes: OpportunityNote[];
}

export interface ManualScoreAdjustment {
  dimension: ScoreDimension;
  score: number;
  explanation?: string;
}

export interface PatchOpportunityRequest {
  status?: OpportunityStatus;
  notes?: string;
  scores?: ManualScoreAdjustment[];
}

export interface AddNoteRequest {
  body: string;
}

export interface ListOpportunitiesParams {
  status?: OpportunityStatus | "";
  min_score?: number;
  scan_id?: number;
  target_user?: string;
  page?: number;
  limit?: number;
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

export interface SettingsSummary {
  github: {
    authenticated: boolean;
    api_base: string;
  };
  llm: {
    provider: string;
    base_url: string;
    model: string;
    timeout_seconds: number;
    has_key: boolean;
    configured: boolean;
  };
  app: {
    env: string;
    frontend_url: string;
  };
}

export interface LLMTestRequest {
  provider?: string;
  base_url?: string;
  api_key?: string;
  model?: string;
  timeout_seconds?: number;
}

export interface LLMTestResult {
  ok: boolean;
  model?: string;
  provider?: string;
  base_url?: string;
  model_known?: boolean;
  error?: string;
}

// ---------------------------------------------------------------------------
// Health
// ---------------------------------------------------------------------------

export interface HealthStatus {
  [key: string]: unknown;
}
