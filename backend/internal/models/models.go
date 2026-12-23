// Package models defines the shared domain types used across the backend.
package models

import "time"

// ScanStatus is the lifecycle state of a research scan / job.
type ScanStatus string

const (
	ScanQueued    ScanStatus = "queued"
	ScanRunning   ScanStatus = "running"
	ScanCompleted ScanStatus = "completed"
	ScanFailed    ScanStatus = "failed"
	ScanCancelled ScanStatus = "cancelled"
)

// EvidenceClassification is a controlled vocabulary for evidence records.
type EvidenceClassification string

const (
	ClassBugReport      EvidenceClassification = "bug_report"
	ClassFeatureRequest EvidenceClassification = "feature_request"
	ClassPerformance    EvidenceClassification = "performance_problem"
	ClassReliability    EvidenceClassification = "reliability_problem"
	ClassDevEx          EvidenceClassification = "developer_experience_problem"
	ClassDocumentation  EvidenceClassification = "documentation_problem"
	ClassSecurity       EvidenceClassification = "security_concern"
	ClassIntegration    EvidenceClassification = "integration_limitation"
	ClassOperational    EvidenceClassification = "operational_complexity"
	ClassOther          EvidenceClassification = "other"
)

// AllClassifications lists every valid classification.
func AllClassifications() []string {
	return []string{
		string(ClassBugReport), string(ClassFeatureRequest), string(ClassPerformance),
		string(ClassReliability), string(ClassDevEx), string(ClassDocumentation),
		string(ClassSecurity), string(ClassIntegration), string(ClassOperational),
		string(ClassOther),
	}
}

// OpportunityStatus is the research pipeline state of an opportunity.
type OpportunityStatus string

const (
	OpNew           OpportunityStatus = "new"
	OpInvestigating OpportunityStatus = "investigating"
	OpShortlisted   OpportunityStatus = "shortlisted"
	OpRejected      OpportunityStatus = "rejected"
	OpValidated     OpportunityStatus = "validated"
	OpBuilding      OpportunityStatus = "building"
)

// ScanLimits are the configurable MVP limits for a scan.
type ScanLimits struct {
	MaxRepositories     int `json:"max_repositories"`
	MaxIssuesPerRepo    int `json:"max_issues_per_repo"`
	MaxCommentsPerIssue int `json:"max_comments_per_issue"`
	MaxSearchPages      int `json:"max_search_pages"`
}

// Scan is a configured research run.
type Scan struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Objective  string   `json:"objective"`
	RepoQuery  []string `json:"repo_queries"`
	IssueQuery []string `json:"issue_queries"`

	LanguageFilter string       `json:"language_filter"`
	MinStars       int          `json:"min_stars"`
	MaxRepoAgeDays int          `json:"max_repo_age_days"` // 0 = no limit
	Limits         ScanLimits   `json:"limits"`
	Status         ScanStatus   `json:"status"`
	Progress       ScanProgress `json:"progress"`
	ErrorMessage   string       `json:"error_message"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	StartedAt      *time.Time   `json:"started_at"`
	CompletedAt    *time.Time   `json:"completed_at"`
	// Derived counts populated by list endpoints.
	RepositoriesInspected int `json:"repositories_inspected"`
	IssuesCollected       int `json:"issues_collected"`
	OpportunitiesFound    int `json:"opportunities_found"`
}

// ScanProgress is the persisted, human-readable progress snapshot.
// Stage and LLMStatus are additive (omitempty) so older payloads keep
// deserialising unchanged.
type ScanProgress struct {
	Phase                  string    `json:"phase"`
	RepositoriesDiscovered int       `json:"repositories_discovered"`
	RepositoriesProcessed  int       `json:"repositories_processed"`
	IssuesCollected        int       `json:"issues_collected"`
	EvidenceCreated        int       `json:"evidence_records_created"`
	LastError              string    `json:"last_error,omitempty"`
	UpdatedAt              time.Time `json:"last_updated"`
	// Stage is the pipeline stage the runner is in (or just finished):
	// "collecting_repos", "fetching_repositories", "collecting_issues",
	// "collecting_comments", "extracting_evidence", "clustering_problems",
	// "analyzing_llm", "generating_opportunities", "complete".
	Stage string `json:"stage,omitempty"`
	// LLMStatus is "", "running", "completed" or "failed".
	LLMStatus string `json:"llm_status,omitempty"`
}

// NewCreateScanRequest is the payload for POST /research.
type NewCreateScanRequest struct {
	Name       string      `json:"name"`
	Objective  string      `json:"objective"`
	RepoQuery  []string    `json:"repo_queries"`
	IssueQuery []string    `json:"issue_queries"`
	Language   string      `json:"language,omitempty"`
	MinStars   *int        `json:"min_stars,omitempty"`
	MaxAgeDays *int        `json:"max_repo_age_days,omitempty"`
	Limits     *ScanLimits `json:"limits,omitempty"`
}

// RepoInfo is a discovered repository snapshot.
type RepoInfo struct {
	GitHubID      int64  `json:"github_id"`
	FullName      string `json:"full_name"`
	URL           string `json:"url"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	Stars         int    `json:"stars"`
	Forks         int    `json:"forks"`
	OpenIssues    int    `json:"open_issues"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	DefaultBranch string `json:"default_branch"`
	LicenseSPDX   string `json:"license_spdx"`
	LicenseName   string `json:"license_name"`
}

// Issue is a discovered GitHub issue snapshot.
type Issue struct {
	ID            int64    `json:"id"`
	ScanID        int64    `json:"scan_id"`
	RepositoryID  int64    `json:"repository_id"`
	GitHubID      int64    `json:"github_id"`
	Number        int      `json:"number"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	URL           string   `json:"url"`
	Labels        []string `json:"labels"`
	State         string   `json:"state"`
	AuthorLogin   string   `json:"author_login"`
	IsPullRequest bool     `json:"is_pull_request"`
	CommentsCount int      `json:"comments_count"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

// IssueComment is a comment snapshot.
type IssueComment struct {
	ID          int64  `json:"id"`
	IssueID     int64  `json:"issue_id"`
	GitHubID    int64  `json:"github_id"`
	AuthorLogin string `json:"author_login"`
	Body        string `json:"body"`
	URL         string `json:"url"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// Evidence is a normalized evidence record.
type Evidence struct {
	ID             int64   `json:"id"`
	ScanID         int64   `json:"scan_id"`
	RepositoryID   *int64  `json:"repository_id"`
	IssueID        *int64  `json:"issue_id"`
	SourceType     string  `json:"source_type"`
	SourceURL      string  `json:"source_url"`
	Title          string  `json:"title"`
	Content        string  `json:"content"`
	Author         string  `json:"author"`
	Engagement     int     `json:"engagement"`
	Problem        string  `json:"extracted_problem"`
	Classification string  `json:"classification"`
	Confidence     float64 `json:"confidence"`
	CreatedAt      string  `json:"created_at"`
}

// ScoreDimension is one scoring axis for an opportunity.
type ScoreDimension string

const (
	ScEvidenceStrength ScoreDimension = "evidence_strength"
	ScProblemSeverity  ScoreDimension = "problem_severity"
	ScFrequency        ScoreDimension = "frequency_recurrence"
	ScDifferentiation  ScoreDimension = "differentiation"
	ScFeasibility      ScoreDimension = "feasibility"
)

// DimensionMax is the maximum value per scoring dimension.
var DimensionMax = map[ScoreDimension]int{
	ScEvidenceStrength: 25,
	ScProblemSeverity:  20,
	ScFrequency:        20,
	ScDifferentiation:  20,
	ScFeasibility:      15,
}

// DimensionOrder is the canonical display order for dimensions.
var DimensionOrder = []ScoreDimension{
	ScEvidenceStrength, ScProblemSeverity, ScFrequency, ScDifferentiation, ScFeasibility,
}

// OpportunityScore is one explained score axis.
type OpportunityScore struct {
	Dimension   ScoreDimension `json:"dimension"`
	Score       int            `json:"score"`
	Explanation string         `json:"explanation"`
	IsManual    bool           `json:"is_manual"`
}

// Opportunity is a structured product hypothesis backed by evidence.
type Opportunity struct {
	ID              int64              `json:"id"`
	Title           string             `json:"title"`
	Problem         string             `json:"problem_statement"`
	TargetUsers     []string           `json:"target_users"`
	Frequency       string             `json:"problem_frequency"`
	Workarounds     []string           `json:"current_workarounds"`
	Existing        []string           `json:"existing_solutions"`
	Gap             string             `json:"identified_gap"`
	Product         string             `json:"proposed_product"`
	Differentiation string             `json:"differentiation"`
	OSFoundation    []string           `json:"open_source_foundation"`
	EvidenceIDs     []int64            `json:"evidence_ids"`
	Risks           []string           `json:"risks"`
	Assumptions     []string           `json:"assumptions"`
	Confidence      float64            `json:"confidence"`
	Band            string             `json:"band"`
	EvidenceCount   int                `json:"evidence_count"`
	Scores          []OpportunityScore `json:"scores"`
	ScoreTotal      int                `json:"score_total"`
	Status          OpportunityStatus  `json:"status"`
	Notes           string             `json:"notes"`
	ScanIDs         []int64            `json:"scan_ids"`
	CreatedAt       string             `json:"created_at"`
	UpdatedAt       string             `json:"updated_at"`
	// Evidence independence metrics (Task 3).
	EvidenceIndependence EvidenceIndependence `json:"evidence_independence,omitempty"`
}

// EvidenceIndependence describes the provenance of an opportunity's evidence.
// These metrics describe evidence provenance, NOT market demand.
type EvidenceIndependence struct {
	// SupportingIssueCount is the total number of distinct GitHub issues.
	SupportingIssueCount int `json:"supporting_issue_count"`
	// SupportingRepositoryCount is the total number of distinct repositories.
	SupportingRepositoryCount int `json:"supporting_repository_count"`
	// SupportingAuthorCount is the total number of distinct issue authors.
	SupportingAuthorCount int `json:"supporting_author_count"`
	// IndependentRepositoryCount counts repos not sharing common ownership
	// (uses distinct repository IDs; multiple issues from same repo = 1).
	IndependentRepositoryCount int `json:"independent_repository_count"`
	// LatestEvidenceAt is the most recent evidence timestamp.
	LatestEvidenceAt string `json:"latest_evidence_at,omitempty"`
	// OldestEvidenceAt is the oldest evidence timestamp.
	OldestEvidenceAt string `json:"oldest_evidence_at,omitempty"`
	// SignalLabel describes the evidence provenance (not market validation).
	SignalLabel string `json:"signal_label"`
}

// Signal labels for evidence provenance (not market demand).
const (
	SignalSingleProject        = "Single-project signal"
	SignalMultiIssue           = "Multi-issue signal"
	SignalMultiRepository      = "Multi-repository signal"
	SignalIndependentlyCorroborated = "Independently corroborated signal"
)

// DetermineSignalLabel assigns an evidence provenance label based on
// repository and issue counts. These labels describe evidence provenance,
// NOT market demand.
func DetermineSignalLabel(repoCount, issueCount int) string {
	if repoCount <= 1 {
		if issueCount > 1 {
			return SignalMultiIssue
		}
		return SignalSingleProject
	}
	if repoCount >= 2 && issueCount >= 2 {
		return SignalIndependentlyCorroborated
	}
	if repoCount > 1 {
		return SignalMultiRepository
	}
	return SignalSingleProject
}

// OpportunityNote is a private user note.
type OpportunityNote struct {
	ID            int64  `json:"id"`
	OpportunityID int64  `json:"opportunity_id"`
	Body          string `json:"body"`
	CreatedAt     string `json:"created_at"`
}

// OpportunityBand returns the human label for a total score.
func OpportunityBand(total int) string {
	switch {
	case total >= 80:
		return "Strong research candidate"
	case total >= 60:
		return "Worth investigating"
	case total >= 40:
		return "Weak or incomplete evidence"
	default:
		return "Reject or revisit"
	}
}

// LLMRun is a persisted LLM analysis attempt.
type LLMRun struct {
	ID         int64  `json:"id"`
	ScanID     int64  `json:"scan_id"`
	Stage      string `json:"stage"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
}

// SettingsSummary is what GET /settings exposes. Secrets are never included.
type SettingsSummary struct {
	GitHub struct {
		Authenticated bool   `json:"authenticated"`
		APIBase       string `json:"api_base"`
	} `json:"github"`
	LLM struct {
		Provider       string `json:"provider"`
		BaseURL        string `json:"base_url"`
		Model          string `json:"model"`
		TimeoutSeconds int    `json:"timeout_seconds"`
		HasKey         bool   `json:"has_key"`
		Configured     bool   `json:"configured"`
	} `json:"llm"`
	App struct {
		Env      string `json:"env"`
		Frontend string `json:"frontend_url"`
	} `json:"app"`
}

// LLMTestRequest is the payload for POST /settings/llm/test.
type LLMTestRequest struct {
	Provider       string `json:"provider,omitempty"`
	BaseURL        string `json:"base_url,omitempty"`
	APIKey         string `json:"api_key,omitempty"`
	Model          string `json:"model,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}
