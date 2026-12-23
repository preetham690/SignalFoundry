package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/models"
)

// JobKindResearch is the job kind for full research pipeline runs.
const JobKindResearch = "research"

// MVP default limits (per spec) and hard caps to keep scans bounded.
var (
	defaultLimits = models.ScanLimits{
		MaxRepositories:     30,
		MaxIssuesPerRepo:    15,
		MaxCommentsPerIssue: 10,
		MaxSearchPages:      5,
	}
	hardCaps = models.ScanLimits{
		MaxRepositories:     100,
		MaxIssuesPerRepo:    50,
		MaxCommentsPerIssue: 50,
		MaxSearchPages:      10,
	}
)

// handleCreateScan validates and persists a new scan, then enqueues its job.
func (a *API) handleCreateScan(w http.ResponseWriter, r *http.Request) {
	var req models.NewCreateScanRequest
	if err := decodeBody(w, r, &req, 64<<10); err != nil {
		writeError(w, err)
		return
	}
	if verr := validateScanRequest(&req); verr != nil {
		writeError(w, verr)
		return
	}

	repoQueries, _ := json.Marshal(req.RepoQuery)
	issueQueries, _ := json.Marshal(req.IssueQuery)
	minStars, maxAge := 0, 0
	if req.MinStars != nil {
		minStars = *req.MinStars
	}
	if req.MaxAgeDays != nil {
		maxAge = *req.MaxAgeDays
	}
	lim := defaultLimits
	if req.Limits != nil {
		lim = applyLimits(*req.Limits)
	}

	res, err := a.db.Exec(`
		INSERT INTO research_scans (
			name, objective, repo_queries, issue_queries, language_filter,
			min_stars, max_repo_age_days,
			max_repositories, max_issues_per_repo, max_comments_per_issue, max_search_pages,
			status
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'queued')`,
		strings.TrimSpace(req.Name),
		strings.TrimSpace(req.Objective),
		string(repoQueries), string(issueQueries), strings.TrimSpace(req.Language),
		minStars, maxAge,
		lim.MaxRepositories, lim.MaxIssuesPerRepo, lim.MaxCommentsPerIssue, lim.MaxSearchPages)
	if err != nil {
		writeError(w, internalError("create scan: %v", err))
		return
	}
	scanID, err := res.LastInsertId()
	if err != nil {
		writeError(w, internalError("create scan: %v", err))
		return
	}

	jobID, err := a.queue.Enqueue(scanID, JobKindResearch)
	if err != nil {
		writeError(w, internalError("enqueue job: %v", err))
		return
	}

	scan, err := a.getScanByID(scanID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scan": scan, "job_id": jobID}, nil)
}

// validateScanRequest enforces the research configuration contract.
func validateScanRequest(req *models.NewCreateScanRequest) error {
	if strings.TrimSpace(req.Name) == "" {
		return validationError("scan name is required")
	}
	if len(req.Name) > 200 {
		return validationError("scan name must be at most 200 characters")
	}
	if strings.TrimSpace(req.Objective) == "" {
		return validationError("research objective is required")
	}
	if len(req.RepoQuery) == 0 && len(req.IssueQuery) == 0 {
		return validationError("provide at least one repository or issue search query")
	}
	for _, q := range append(append([]string{}, req.RepoQuery...), req.IssueQuery...) {
		if strings.TrimSpace(q) == "" {
			return validationError("search queries must be non-empty strings")
		}
	}
	if len(req.RepoQuery) > 20 || len(req.IssueQuery) > 20 {
		return validationError("at most 20 queries per search type")
	}
	if req.MinStars != nil && *req.MinStars < 0 {
		return validationError("min_stars must be >= 0")
	}
	if req.MaxAgeDays != nil && *req.MaxAgeDays < 0 {
		return validationError("max_repo_age_days must be >= 0")
	}
	// A zero field means "use the MVP default" (applyLimits fills it), so
	// only negative values are invalid.
	if req.Limits != nil {
		for _, v := range []int{
			req.Limits.MaxRepositories, req.Limits.MaxIssuesPerRepo,
			req.Limits.MaxCommentsPerIssue, req.Limits.MaxSearchPages,
		} {
			if v < 0 {
				return validationError("limits must be zero (default) or a positive integer")
			}
		}
	}
	return nil
}

// applyLimits fills zero fields with MVP defaults and clamps to hard caps.
func applyLimits(in models.ScanLimits) models.ScanLimits {
	out := in
	if out.MaxRepositories <= 0 {
		out.MaxRepositories = defaultLimits.MaxRepositories
	}
	if out.MaxIssuesPerRepo <= 0 {
		out.MaxIssuesPerRepo = defaultLimits.MaxIssuesPerRepo
	}
	if out.MaxCommentsPerIssue <= 0 {
		out.MaxCommentsPerIssue = defaultLimits.MaxCommentsPerIssue
	}
	if out.MaxSearchPages <= 0 {
		out.MaxSearchPages = defaultLimits.MaxSearchPages
	}
	if out.MaxRepositories > hardCaps.MaxRepositories {
		out.MaxRepositories = hardCaps.MaxRepositories
	}
	if out.MaxIssuesPerRepo > hardCaps.MaxIssuesPerRepo {
		out.MaxIssuesPerRepo = hardCaps.MaxIssuesPerRepo
	}
	if out.MaxCommentsPerIssue > hardCaps.MaxCommentsPerIssue {
		out.MaxCommentsPerIssue = hardCaps.MaxCommentsPerIssue
	}
	if out.MaxSearchPages > hardCaps.MaxSearchPages {
		out.MaxSearchPages = hardCaps.MaxSearchPages
	}
	return out
}

// handleListScans returns scans (newest first) with derived counters.
func (a *API) handleListScans(w http.ResponseWriter, r *http.Request) {
	page, limit := pageParams(r)
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" && !validScanStatus(statusFilter) {
		writeError(w, validationError("invalid status filter %q", statusFilter))
		return
	}

	where := ""
	var args []any
	if statusFilter != "" {
		where = " WHERE s.status = ?"
		args = append(args, statusFilter)
	}

	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM research_scans s"+where, args...).Scan(&total); err != nil {
		writeError(w, internalError("count scans: %v", err))
		return
	}

	listQuery := `
		SELECT s.id, s.name, s.objective, s.repo_queries, s.issue_queries,
			s.language_filter, s.min_stars, s.max_repo_age_days,
			s.max_repositories, s.max_issues_per_repo, s.max_comments_per_issue, s.max_search_pages,
			s.status, s.progress_json, s.error_message, s.created_at, s.updated_at,
			(SELECT COUNT(*) FROM repositories rr WHERE rr.scan_id = s.id),
			(SELECT COUNT(*) FROM issues ii WHERE ii.scan_id = s.id),
			(SELECT COUNT(*) FROM opportunity_scan os WHERE os.scan_id = s.id)
		FROM research_scans s` + where + `
		ORDER BY s.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset(page, limit))

	rows, err := a.db.Query(listQuery, args...)
	if err != nil {
		writeError(w, internalError("list scans: %v", err))
		return
	}
	defer rows.Close()

	scans, err := scanRows(rows)
	if err != nil {
		writeError(w, internalError("list scans: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": scans}, &Meta{Page: page, Limit: limit, Total: total})
}

// handleGetScan fetches a single scan.
func (a *API) handleGetScan(w http.ResponseWriter, r *http.Request) {
	scan, err := a.getScanByPath(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, scan, nil)
}

// handleStartScan enqueues a fresh run for a scan in a terminal state.
func (a *API) handleStartScan(w http.ResponseWriter, r *http.Request) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var status string
	if err := a.db.QueryRow(`SELECT status FROM research_scans WHERE id=?`, id).Scan(&status); err != nil {
		writeError(w, notFound("scan %d not found", id))
		return
	}
	if status == string(models.ScanQueued) || status == string(models.ScanRunning) {
		writeError(w, conflictError("scan is already %s; cancel it before starting again", status))
		return
	}

	jobID, err := a.queue.Enqueue(id, JobKindResearch)
	if err != nil {
		writeError(w, internalError("enqueue job: %v", err))
		return
	}
	if _, err := a.db.Exec(`
		UPDATE research_scans SET status='queued', error_message='', updated_at=datetime('now') WHERE id=?`, id); err != nil {
		writeError(w, internalError("update scan status: %v", err))
		return
	}
	scan, err := a.getScanByID(id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scan": scan, "job_id": jobID}, nil)
}

// handleCancelScan cancels the active job or marks a queued scan cancelled.
func (a *API) handleCancelScan(w http.ResponseWriter, r *http.Request) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		writeError(w, err)
		return
	}
	jobID, err := jobs.LatestJobForScan(a.db, id)
	if err != nil {
		writeError(w, internalError("find scan job: %v", err))
		return
	}
	if jobID == 0 {
		if _, err := a.db.Exec(`
			UPDATE research_scans SET status='cancelled', updated_at=datetime('now') WHERE id=? AND status='queued'`, id); err != nil {
			writeError(w, internalError("cancel scan: %v", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "scan_id": id}, nil)
		return
	}
	if err := a.queue.Cancel(jobID); err != nil {
		writeError(w, internalError("cancel job: %v", err))
		return
	}
	if _, err := a.db.Exec(`
		UPDATE research_scans SET status='cancelled', error_message='', updated_at=datetime('now') WHERE id=?`, id); err != nil {
		writeError(w, internalError("cancel scan: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "scan_id": id, "job_id": jobID}, nil)
}

// handleScanProgress returns current status plus the persisted progress payload.
func (a *API) handleScanProgress(w http.ResponseWriter, r *http.Request) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var status, progressJSON string
	if err := a.db.QueryRow(`
		SELECT s.status, COALESCE(j.progress_json, s.progress_json)
		FROM research_scans s
		LEFT JOIN jobs j ON j.id = (SELECT id FROM jobs WHERE scan_id = s.id ORDER BY id DESC LIMIT 1)
		WHERE s.id = ?`, id).Scan(&status, &progressJSON); err != nil {
		writeError(w, notFound("scan %d not found", id))
		return
	}
	var progress models.ScanProgress
	if err := json.Unmarshal(orBytes(progressJSON), &progress); err != nil {
		progress = models.ScanProgress{}
	}
	a.fillScanCounts(id, &progress)
	writeJSON(w, http.StatusOK, map[string]any{
		"scan_id":  id,
		"status":   status,
		"progress": progress,
	}, nil)
}

// fillScanCounts refreshes the live counters in a progress snapshot.
func (a *API) fillScanCounts(scanID int64, p *models.ScanProgress) {
	err := a.db.QueryRow(`
		SELECT
			COALESCE((SELECT COUNT(*) FROM repositories WHERE scan_id=?), 0),
			COALESCE((SELECT COUNT(*) FROM issues WHERE scan_id=?), 0),
			COALESCE((SELECT COUNT(*) FROM evidence WHERE scan_id=?), 0)`,
		scanID, scanID, scanID).
		Scan(&p.RepositoriesDiscovered, &p.IssuesCollected, &p.EvidenceCreated)
	if err != nil {
		a.log.Warn("fill scan counts", "scan", scanID, "error", err)
	}
}

func orBytes(s string) []byte {
	if s == "" {
		return []byte("{}")
	}
	return []byte(s)
}

func validScanStatus(s string) bool {
	switch s {
	case "queued", "running", "completed", "failed", "cancelled":
		return true
	}
	return false
}

// scanIDFromPath parses and validates the {id} path parameter.
func (a *API) scanIDFromPath(r *http.Request) (int64, error) {
	id, err := parseURLID(r)
	if err != nil {
		return 0, validationError("invalid scan id")
	}
	return id, nil
}

// getScanByID loads a full scan record.
func (a *API) getScanByID(id int64) (*models.Scan, error) {
	row := a.db.QueryRow(`
		SELECT id, name, objective, repo_queries, issue_queries, language_filter,
			min_stars, max_repo_age_days,
			max_repositories, max_issues_per_repo, max_comments_per_issue, max_search_pages,
			status, progress_json, error_message, created_at, updated_at
		FROM research_scans WHERE id=?`, id)
	s, err := scanFromRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("scan %d not found", id)
	}
	if err != nil {
		return nil, internalError("load scan: %v", err)
	}
	a.fillScanCounts(id, &s.Progress)
	var repoCount, issueCount, oppCount int
	_ = a.db.QueryRow(`
		SELECT
			COALESCE((SELECT COUNT(*) FROM repositories WHERE scan_id=?),0),
			COALESCE((SELECT COUNT(*) FROM issues WHERE scan_id=?),0),
			COALESCE((SELECT COUNT(*) FROM opportunity_scan WHERE scan_id=?),0)`,
		id, id, id).Scan(&repoCount, &issueCount, &oppCount)
	s.RepositoriesInspected = repoCount
	s.IssuesCollected = issueCount
	s.OpportunitiesFound = oppCount
	return s, nil
}

// getScanByPath is the path-parameter convenience wrapper.
func (a *API) getScanByPath(r *http.Request) (*models.Scan, error) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		return nil, err
	}
	return a.getScanByID(id)
}

// scanFromRow scans the 15 scan columns shared by list/detail queries.
func scanFromRow(row interface{ Scan(...any) error }) (*models.Scan, error) {
	var (
		s          models.Scan
		repoQ      string
		issueQ     string
		progressJS string
		status     string
		createdAt  string
		updatedAt  string
	)
	err := row.Scan(&s.ID, &s.Name, &s.Objective, &repoQ, &issueQ,
		&s.LanguageFilter, &s.MinStars, &s.MaxRepoAgeDays,
		&s.Limits.MaxRepositories, &s.Limits.MaxIssuesPerRepo,
		&s.Limits.MaxCommentsPerIssue, &s.Limits.MaxSearchPages,
		&status, &progressJS, &s.ErrorMessage, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	s.Status = models.ScanStatus(status)
	s.CreatedAt = parseSQLiteTime(createdAt)
	s.UpdatedAt = parseSQLiteTime(updatedAt)
	_ = json.Unmarshal([]byte(repoQ), &s.RepoQuery)
	_ = json.Unmarshal([]byte(issueQ), &s.IssueQuery)
	_ = json.Unmarshal([]byte(progressJS), &s.Progress)
	return &s, nil
}

// parseSQLiteTime parses SQLite's `datetime('now')` UTC output.
func parseSQLiteTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return time.Now().UTC()
	}
	return t
}

// handleClusterQuality returns the cluster quality evaluation for a scan.
func (a *API) handleClusterQuality(w http.ResponseWriter, r *http.Request) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		writeError(w, err)
		return
	}

	// Load all clusters for the scan.
	rows, err := a.db.Query(`
		SELECT id, title, description, raw_json
		FROM problem_clusters WHERE scan_id=? ORDER BY id`, id)
	if err != nil {
		writeError(w, internalError("query clusters: %v", err))
		return
	}
	defer rows.Close()

	type clusterInfo struct {
		ID          int64
		Title       string
		Description string
		RawJSON     string
	}
	var clusters []clusterInfo
	for rows.Next() {
		var cr clusterInfo
		if err := rows.Scan(&cr.ID, &cr.Title, &cr.Description, &cr.RawJSON); err != nil {
			writeError(w, internalError("scan cluster: %v", err))
			return
		}
		clusters = append(clusters, cr)
	}

	// Build the evaluation report.
	report := map[string]any{
		"scan_id":   id,
		"clusters":  []any{},
	}

	for _, cr := range clusters {
		var raw struct {
			EvidenceIDs []int64 `json:"evidence_ids"`
			RepoCount   int     `json:"repo_count"`
		}
		_ = json.Unmarshal([]byte(cr.RawJSON), &raw)

		// Query evidence details.
		summary := map[string]any{
			"cluster_id":        cr.ID,
			"title":            cr.Title,
			"problem_summary":  cr.Description,
		}

		if len(raw.EvidenceIDs) > 0 {
			placeholders := make([]string, len(raw.EvidenceIDs))
			args := make([]any, 0, len(raw.EvidenceIDs))
			for i, eid := range raw.EvidenceIDs {
				placeholders[i] = "?"
				args = append(args, eid)
			}
			inClause := strings.Join(placeholders, ",")

			var distinctRepos, distinctAuthors, totalCount int
			_ = a.db.QueryRow(fmt.Sprintf(`
				SELECT COUNT(DISTINCT repository_id), COUNT(DISTINCT author), COUNT(*)
				FROM evidence WHERE id IN (%s)`, inClause), args...).
				Scan(&distinctRepos, &distinctAuthors, &totalCount)

			summary["total_evidence_count"] = totalCount
			summary["distinct_repository_count"] = distinctRepos
			summary["distinct_author_count"] = distinctAuthors

			// Classification distribution.
			classRows, _ := a.db.Query(fmt.Sprintf(`
				SELECT classification, COUNT(*) FROM evidence WHERE id IN (%s) GROUP BY classification`, inClause), args...)
			classDist := map[string]int{}
			if classRows != nil {
				for classRows.Next() {
					var class string
					var count int
					if err := classRows.Scan(&class, &count); err == nil {
						classDist[class] = count
					}
				}
				_ = classRows.Close()
			}
			summary["classification_distribution"] = classDist

			// Evidence links.
			linkRows, _ := a.db.Query(fmt.Sprintf(`
				SELECT source_url FROM evidence WHERE id IN (%s) AND source_url != '' LIMIT 5`, inClause), args...)
			links := []string{}
			if linkRows != nil {
				for linkRows.Next() {
					var link string
					if err := linkRows.Scan(&link); err == nil {
						links = append(links, link)
					}
				}
				_ = linkRows.Close()
			}
			summary["supporting_evidence_links"] = links

			// Quality flags.
			flags := []string{}
			qualityScore := 0.5
			if distinctRepos == 1 {
				flags = append(flags, "single-repository cluster: cross-project validation not available")
				qualityScore -= 0.2
			}
			if len(classDist) > 3 {
				flags = append(flags, fmt.Sprintf("diverse classifications (%d types): potential false-positive grouping", len(classDist)))
				qualityScore -= 0.15
			}
			if totalCount < 2 {
				flags = append(flags, "insufficient evidence for reliable clustering")
				qualityScore -= 0.3
			}
			if distinctRepos >= 2 {
				qualityScore += 0.15
			}
			if distinctAuthors >= 3 {
				qualityScore += 0.1
			}
			if qualityScore < 0 {
				qualityScore = 0
			}
			if qualityScore > 1 {
				qualityScore = 1
			}
			summary["quality_flags"] = flags
			summary["quality_score"] = qualityScore
		} else {
			summary["total_evidence_count"] = 0
			summary["quality_flags"] = []string{"no linked evidence"}
			summary["quality_score"] = 0.0
		}

		report["clusters"] = append(report["clusters"].([]any), summary)
	}

	report["total_clusters"] = len(clusters)
	writeJSON(w, http.StatusOK, report, nil)
}

// scanRows decodes a full list row (17 base scan columns + 3 derived counters).
func scanRows(rows *sql.Rows) ([]models.Scan, error) {
	var out []models.Scan
	for rows.Next() {
		var (
			s          models.Scan
			repoQ      string
			issueQ     string
			progressJS string
			status     string
			createdAt  string
			updatedAt  string
			repoCount  int
			issueCount int
			oppCount   int
		)
		err := rows.Scan(&s.ID, &s.Name, &s.Objective, &repoQ, &issueQ,
			&s.LanguageFilter, &s.MinStars, &s.MaxRepoAgeDays,
			&s.Limits.MaxRepositories, &s.Limits.MaxIssuesPerRepo,
			&s.Limits.MaxCommentsPerIssue, &s.Limits.MaxSearchPages,
			&status, &progressJS, &s.ErrorMessage, &createdAt, &updatedAt,
			&repoCount, &issueCount, &oppCount)
		if err != nil {
			return nil, err
		}
		s.Status = models.ScanStatus(status)
		s.CreatedAt = parseSQLiteTime(createdAt)
		s.UpdatedAt = parseSQLiteTime(updatedAt)
		_ = json.Unmarshal([]byte(repoQ), &s.RepoQuery)
		_ = json.Unmarshal([]byte(issueQ), &s.IssueQuery)
		_ = json.Unmarshal([]byte(progressJS), &s.Progress)
		s.RepositoriesInspected = repoCount
		s.IssuesCollected = issueCount
		s.OpportunitiesFound = oppCount
		out = append(out, s)
	}
	if out == nil {
		out = []models.Scan{}
	}
	return out, rows.Err()
}
