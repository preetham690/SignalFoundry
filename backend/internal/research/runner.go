// Package research implements the real GitHub research pipeline runner.
package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"signalfoundry/backend/internal/github"
	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/llm"
	"signalfoundry/backend/internal/models"
)

// Runner executes the full research pipeline for a scan.
type Runner struct {
	db         *sql.DB
	gh         *github.Client
	llm        llm.Provider
	llmTimeout time.Duration
	log        *slog.Logger
}

// NewRunner builds a runner with the given dependencies.
func NewRunner(db *sql.DB, gh *github.Client, llmProv llm.Provider, llmTimeout time.Duration, log *slog.Logger) *Runner {
	return &Runner{db: db, gh: gh, llm: llmProv, llmTimeout: llmTimeout, log: log}
}

// Run implements jobs.Runner. It executes the full pipeline with checkpointing
// and cancellation awareness. Progress is reported via rc.UpdateProgress.
func (r *Runner) Run(rc *jobs.RunContext) error {
	ctx := rc.Context
	scanID := rc.ScanID

	// Load scan configuration.
	scan, err := r.loadScan(scanID)
	if err != nil {
		return fmt.Errorf("load scan: %w", err)
	}

	// Determine resume point from previous job's progress.
	stage, llmStatus := r.resumePoint(scanID)
	r.log.Info("research runner starting", "scan", scanID, "resume_stage", stage, "llm_status", llmStatus)

	// Phase 1: Discover repositories.
	if stage <= stageCollectingRepos {
		if err := r.collectRepositories(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageFetchingRepos
	}

	// Phase 2: Fetch repository metadata + README.
	if stage <= stageFetchingRepos {
		if err := r.fetchRepositories(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageCollectingIssues
	}

	// Phase 3: Collect issues (global search + per-repo top issues).
	if stage <= stageCollectingIssues {
		if err := r.collectIssues(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageCollectingComments
	}

	// Phase 4: Collect issue comments.
	if stage <= stageCollectingComments {
		if err := r.collectComments(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageExtractingEvidence
	}

	// Phase 5: Extract evidence from issues.
	if stage <= stageExtractingEvidence {
		if err := r.extractEvidence(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageClusteringProblems
	}

	// Phase 6: Cluster problems.
	if stage <= stageClusteringProblems {
		if err := r.clusterProblems(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageAnalyzingLLM
	}

	// Phase 7: LLM analysis (cluster refinement + opportunity generation).
	if stage <= stageAnalyzingLLM {
		if err := r.analyzeWithLLM(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageGeneratingOpportunities
	}

	// Phase 8: Generate opportunities (deterministic fallback if LLM failed).
	if stage <= stageGeneratingOpportunities {
		if err := r.generateOpportunities(ctx, rc, scan); err != nil {
			return err
		}
		stage = stageComplete
	}

	// Final progress.
	_ = rc.UpdateProgress(models.ScanProgress{
		Phase:                  "complete",
		RepositoriesDiscovered: r.countRepos(scanID),
		RepositoriesProcessed:  r.countRepos(scanID),
		IssuesCollected:        r.countIssues(scanID),
		EvidenceCreated:        r.countEvidence(scanID),
		LastError:              "",
		UpdatedAt:              time.Now().UTC(),
		Stage:                  stageComplete,
		LLMStatus:              "completed",
	})
	r.log.Info("research runner completed", "scan", scanID)
	return nil
}

// Pipeline stages (ordered for resume logic).
const (
	stageCollectingRepos      = "collecting_repos"
	stageFetchingRepos        = "fetching_repositories"
	stageCollectingIssues     = "collecting_issues"
	stageCollectingComments   = "collecting_comments"
	stageExtractingEvidence   = "extracting_evidence"
	stageClusteringProblems   = "clustering_problems"
	stageAnalyzingLLM         = "analyzing_llm"
	stageGeneratingOpportunities = "generating_opportunities"
	stageComplete             = "complete"
)
// loadScan loads the scan configuration from the database.
func (r *Runner) loadScan(scanID int64) (*models.Scan, error) {
	row := r.db.QueryRow(`
		SELECT id, name, objective, repo_queries, issue_queries, language_filter,
		       min_stars, max_repo_age_days,
		       max_repositories, max_issues_per_repo, max_comments_per_issue, max_search_pages,
		       status, progress_json, error_message, created_at, updated_at
		FROM research_scans WHERE id=?`, scanID)
	var s models.Scan
	var repoQ, issueQ, progressJS, status, createdAt, updatedAt string
	if err := row.Scan(&s.ID, &s.Name, &s.Objective, &repoQ, &issueQ,
		&s.LanguageFilter, &s.MinStars, &s.MaxRepoAgeDays,
		&s.Limits.MaxRepositories, &s.Limits.MaxIssuesPerRepo,
		&s.Limits.MaxCommentsPerIssue, &s.Limits.MaxSearchPages,
		&status, &progressJS, &s.ErrorMessage, &createdAt, &updatedAt); err != nil {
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

// resumePoint reads the last job's progress to determine where to resume.
func (r *Runner) resumePoint(scanID int64) (stage, llmStatus string) {
	var progressJSON string
	err := r.db.QueryRow(`
		SELECT progress_json FROM jobs WHERE scan_id=? ORDER BY id DESC LIMIT 1`, scanID).Scan(&progressJSON)
	if err != nil {
		return stageCollectingRepos, ""
	}
	var p models.ScanProgress
	if err := json.Unmarshal([]byte(progressJSON), &p); err != nil {
		return stageCollectingRepos, ""
	}
	if p.Stage == "" {
		return stageCollectingRepos, ""
	}
	return p.Stage, p.LLMStatus
}

// updateProgress is a helper to set phase + counters + stage + llm_status.
func (r *Runner) updateProgress(rc *jobs.RunContext, phase, stage, llmStatus string, reposDisc, reposProc, issues, evidence int, lastErr string) {
	_ = rc.UpdateProgress(models.ScanProgress{
		Phase:                  phase,
		RepositoriesDiscovered: reposDisc,
		RepositoriesProcessed:  reposProc,
		IssuesCollected:        issues,
		EvidenceCreated:        evidence,
		LastError:              lastErr,
		UpdatedAt:              time.Now().UTC(),
		Stage:                  stage,
		LLMStatus:              llmStatus,
	})
}

func parseSQLiteTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return time.Now().UTC()
	}
	return t
}

// count helpers for final progress.
func (r *Runner) countRepos(scanID int64) int {
	var n int
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM repositories WHERE scan_id=?`, scanID).Scan(&n)
	return n
}
func (r *Runner) countIssues(scanID int64) int {
	var n int
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM issues WHERE scan_id=?`, scanID).Scan(&n)
	return n
}
func (r *Runner) countEvidence(scanID int64) int {
	var n int
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM evidence WHERE scan_id=?`, scanID).Scan(&n)
	return n
}
// ---------------------------------------------------------------------------
// Phase 1: Discover repositories via search queries.
// ---------------------------------------------------------------------------

func (r *Runner) collectRepositories(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	r.updateProgress(rc, "discovering repositories", stageCollectingRepos, "", 0, 0, 0, 0, "")

	seen := make(map[int64]bool)
	var totalDisc int

	for _, q := range scan.RepoQuery {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		query := q
		if scan.LanguageFilter != "" {
			query += " language:" + scan.LanguageFilter
		}
		if scan.MinStars > 0 {
			query += fmt.Sprintf(" stars:>=%d", scan.MinStars)
		}

		for page := 1; page <= scan.Limits.MaxSearchPages; page++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			items, total, err := r.gh.SearchRepositories(ctx, query, page, 100)
			if err != nil {
				if github.IsAuthError(err) {
					return fmt.Errorf("github authentication failed: %w", err)
				}
				r.log.Warn("repo search failed", "query", query, "page", page, "error", err)
				break
			}
			if totalDisc == 0 {
				totalDisc = total
			}

			for _, item := range items {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if seen[item.ID] {
					continue
				}
				seen[item.ID] = true

				// Age filter.
				if scan.MaxRepoAgeDays > 0 {
					created, err := time.Parse(time.RFC3339, item.CreatedAt)
					if err == nil && time.Since(created) > time.Duration(scan.MaxRepoAgeDays)*24*time.Hour {
						continue
					}
				}

				// Persist repository (upsert by scan_id + github_id).
				_, err = r.db.Exec(`
					INSERT INTO repositories (scan_id, github_id, full_name, url, description, language,
						stars, forks, open_issues, created_at, updated_at, default_branch,
						license_spdx, license_name)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(scan_id, github_id) DO UPDATE SET
						full_name=excluded.full_name, url=excluded.url, description=excluded.description,
						language=excluded.language, stars=excluded.stars, forks=excluded.forks,
						open_issues=excluded.open_issues, updated_at=excluded.updated_at,
						default_branch=excluded.default_branch, license_spdx=excluded.license_spdx,
						license_name=excluded.license_name`,
					scan.ID, item.ID, item.FullName, item.HTMLURL, item.Description, item.Language,
					item.Stargazers, item.Forks, item.OpenIssues, item.CreatedAt, item.UpdatedAt,
					item.DefaultBranch, item.License.SPDXID, item.License.Name)
				if err != nil {
					r.log.Warn("insert repo failed", "repo", item.FullName, "error", err)
				}

				if len(seen) >= scan.Limits.MaxRepositories {
					break
				}
			}
			if len(seen) >= scan.Limits.MaxRepositories {
				break
			}
			if len(items) < 100 {
				break
			}
		}
		if len(seen) >= scan.Limits.MaxRepositories {
			break
		}
	}

	r.updateProgress(rc, "discovered repositories", stageCollectingRepos, "", len(seen), 0, 0, 0, "")
	r.log.Info("repository discovery done", "scan", scan.ID, "count", len(seen))
	return nil
}
// ---------------------------------------------------------------------------
// Phase 2: Fetch repository metadata + README for each discovered repo.
// ---------------------------------------------------------------------------

func (r *Runner) fetchRepositories(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	rows, err := r.db.Query(`
		SELECT id, github_id, full_name, readme_fetched, fetch_error
		FROM repositories WHERE scan_id=?`, scan.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type repoRow struct {
		id           int64
		githubID     int64
		fullName     string
		readmeFetched int
		fetchError   string
	}
	var repos []repoRow
	for rows.Next() {
		var r repoRow
		if err := rows.Scan(&r.id, &r.githubID, &r.fullName, &r.readmeFetched, &r.fetchError); err != nil {
			return err
		}
		repos = append(repos, r)
	}

	processed := 0
	for _, repo := range repos {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Skip if already successfully fetched (readme_fetched=1 and no fetch_error).
		if repo.readmeFetched == 1 && repo.fetchError == "" {
			processed++
			r.updateProgress(rc, "fetching repositories", stageFetchingRepos, "", len(repos), processed, 0, 0, "")
			continue
		}

		// Fetch full repo detail (may have updated metadata).
		detail, err := r.gh.GetRepository(ctx, repo.fullName)
		if err != nil {
			if github.IsAuthError(err) {
				return fmt.Errorf("github authentication failed: %w", err)
			}
			_, _ = r.db.Exec(`UPDATE repositories SET fetch_error=? WHERE id=?`, err.Error(), repo.id)
			r.log.Warn("fetch repo failed", "repo", repo.fullName, "error", err)
			processed++
			r.updateProgress(rc, "fetching repositories", stageFetchingRepos, "", len(repos), processed, 0, 0, "")
			continue
		}

		// Fetch README.
		readme, _, err := r.gh.GetReadme(ctx, repo.fullName)
		if err != nil {
			if github.IsAuthError(err) {
				return fmt.Errorf("github authentication failed: %w", err)
			}
			_, _ = r.db.Exec(`UPDATE repositories SET fetch_error=? WHERE id=?`, err.Error(), repo.id)
			r.log.Warn("fetch readme failed", "repo", repo.fullName, "error", err)
		}

		licenseSPDX, licenseName := "", ""
		if detail.License != nil {
			licenseSPDX, licenseName = detail.License.SPDXID, detail.License.Name
		}

		_, err = r.db.Exec(`
			UPDATE repositories SET
				full_name=?, url=?, description=?, language=?, stars=?, forks=?,
				open_issues=?, created_at=?, updated_at=?, default_branch=?,
				license_spdx=?, license_name=?, readme=?, readme_fetched=1, fetch_error=''
			WHERE id=?`,
			detail.FullName, detail.HTMLURL, detail.Description, detail.Language,
			detail.Stargazers, detail.Forks, detail.OpenIssues,
			detail.CreatedAt, detail.UpdatedAt, detail.DefaultBranch,
			licenseSPDX, licenseName, readme, repo.id)
		if err != nil {
			r.log.Warn("update repo failed", "repo", repo.fullName, "error", err)
		}

		processed++
		if processed%5 == 0 || processed == len(repos) {
			r.updateProgress(rc, "fetching repositories", stageFetchingRepos, "", len(repos), processed, 0, 0, "")
		}
	}

	r.log.Info("repository fetch done", "scan", scan.ID, "processed", processed)
	return nil
}
// ---------------------------------------------------------------------------
// Phase 3: Collect issues (global search + per-repo top issues).
// ---------------------------------------------------------------------------

func (r *Runner) collectIssues(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	// First, get all repository IDs and full_names for this scan.
	repoRows, err := r.db.Query(`SELECT id, full_name FROM repositories WHERE scan_id=?`, scan.ID)
	if err != nil {
		return err
	}
	defer repoRows.Close()

	type repoInfo struct {
		id       int64
		fullName string
	}
	var repos []repoInfo
	for repoRows.Next() {
		var ri repoInfo
		if err := repoRows.Scan(&ri.id, &ri.fullName); err != nil {
			return err
		}
		repos = append(repos, ri)
	}

	// Track seen issues per repo to deduplicate.
	seen := make(map[int64]map[int]bool) // repoID -> issue number
	var totalIssues int

	// 3a: Global issue search queries (scoped to discovered repos).
	for _, q := range scan.IssueQuery {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for _, repo := range repos {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			query := fmt.Sprintf("%s repo:%s is:issue", q, repo.fullName)
			for page := 1; page <= scan.Limits.MaxSearchPages; page++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				items, _, err := r.gh.SearchIssues(ctx, query, page, 100)
				if err != nil {
					if github.IsAuthError(err) {
						return fmt.Errorf("github authentication failed: %w", err)
					}
					r.log.Warn("issue search failed", "query", query, "page", page, "error", err)
					break
				}
				for _, item := range items {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					if item.PullRequest != nil {
						continue // skip PRs
					}
					if seen[repo.id] == nil {
						seen[repo.id] = make(map[int]bool)
					}
					if seen[repo.id][item.Number] {
						continue
					}
					seen[repo.id][item.Number] = true

					// Persist issue.
					labels := make([]string, len(item.Labels))
					for i, l := range item.Labels {
						labels[i] = l.Name
					}
					labelsJSON, _ := json.Marshal(labels)
					_, err = r.db.Exec(`
						INSERT INTO issues (scan_id, repository_id, github_id, number, title, body, url,
							labels, state, author_login, is_pull_request, comments_count,
							created_at, updated_at)
						VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)
						ON CONFLICT(repository_id, number) DO UPDATE SET
							title=excluded.title, body=excluded.body, url=excluded.url,
							labels=excluded.labels, state=excluded.state,
							author_login=excluded.author_login, comments_count=excluded.comments_count,
							updated_at=excluded.updated_at`,
						scan.ID, repo.id, item.ID, item.Number, item.Title, item.Body, item.HTMLURL,
						string(labelsJSON), item.State, item.User.Login, item.Comments,
						item.CreatedAt, item.UpdatedAt)
					if err != nil {
						r.log.Warn("insert issue failed", "repo", repo.fullName, "number", item.Number, "error", err)
					}
					totalIssues++

					if totalIssues >= scan.Limits.MaxRepositories*scan.Limits.MaxIssuesPerRepo {
						break
					}
				}
				if len(items) < 100 {
					break
				}
			}
		}
	}

	// 3b: Per-repo top issues by comment count (to ensure depth even if global queries miss).
	for _, repo := range repos {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		query := fmt.Sprintf("repo:%s is:issue sort:comments-desc", repo.fullName)
		items, _, err := r.gh.SearchIssues(ctx, query, 1, scan.Limits.MaxIssuesPerRepo)
		if err != nil {
			if github.IsAuthError(err) {
				return fmt.Errorf("github authentication failed: %w", err)
			}
			r.log.Warn("per-repo issue search failed", "repo", repo.fullName, "error", err)
			continue
		}
		for _, item := range items {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if item.PullRequest != nil {
				continue
			}
			if seen[repo.id] == nil {
				seen[repo.id] = make(map[int]bool)
			}
			if seen[repo.id][item.Number] {
				continue
			}
			seen[repo.id][item.Number] = true

			labels := make([]string, len(item.Labels))
			for i, l := range item.Labels {
				labels[i] = l.Name
			}
			labelsJSON, _ := json.Marshal(labels)
			_, err = r.db.Exec(`
				INSERT INTO issues (scan_id, repository_id, github_id, number, title, body, url,
					labels, state, author_login, is_pull_request, comments_count,
					created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)
				ON CONFLICT(repository_id, number) DO UPDATE SET
					title=excluded.title, body=excluded.body, url=excluded.url,
					labels=excluded.labels, state=excluded.state,
					author_login=excluded.author_login, comments_count=excluded.comments_count,
					updated_at=excluded.updated_at`,
				scan.ID, repo.id, item.ID, item.Number, item.Title, item.Body, item.HTMLURL,
				string(labelsJSON), item.State, item.User.Login, item.Comments,
				item.CreatedAt, item.UpdatedAt)
			if err != nil {
				r.log.Warn("insert issue failed", "repo", repo.fullName, "number", item.Number, "error", err)
			}
			totalIssues++
		}
	}

	r.updateProgress(rc, "collected issues", stageCollectingIssues, "", len(repos), len(repos), totalIssues, 0, "")
	r.log.Info("issue collection done", "scan", scan.ID, "total", totalIssues)
	return nil
}

// ---------------------------------------------------------------------------
// Phase 4: Collect issue comments.
// ---------------------------------------------------------------------------

func (r *Runner) collectComments(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	rows, err := r.db.Query(`
		SELECT i.id, i.repository_id, i.number, r.full_name
		FROM issues i
		JOIN repositories r ON r.id = i.repository_id
		WHERE i.scan_id=?`, scan.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type issueInfo struct {
		id       int64
		repoID   int64
		number   int
		fullName string
	}
	var issues []issueInfo
	for rows.Next() {
		var ii issueInfo
		if err := rows.Scan(&ii.id, &ii.repoID, &ii.number, &ii.fullName); err != nil {
			return err
		}
		issues = append(issues, ii)
	}

	totalComments := 0
	for _, issue := range issues {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Check if already fetched (comments_count > 0 and we have comments in DB).
		var existingCount int
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM issue_comments WHERE issue_id=?`, issue.id).Scan(&existingCount)
		if existingCount > 0 {
			totalComments += existingCount
			continue
		}

		for page := 1; page <= 2; page++ { // max 2 pages = 200 comments, capped by MaxCommentsPerIssue
			if ctx.Err() != nil {
				return ctx.Err()
			}
			comments, err := r.gh.ListIssueComments(ctx, issue.fullName, issue.number, page, 100)
			if err != nil {
				if github.IsAuthError(err) {
					return fmt.Errorf("github authentication failed: %w", err)
				}
				r.log.Warn("fetch comments failed", "issue", issue.number, "page", page, "error", err)
				break
			}
			if len(comments) == 0 {
				break
			}
			for _, c := range comments {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if totalComments >= scan.Limits.MaxCommentsPerIssue {
					break
				}
				_, err = r.db.Exec(`
					INSERT INTO issue_comments (issue_id, github_id, author_login, body, url, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(issue_id, github_id) DO NOTHING`,
					issue.id, c.ID, c.User.Login, c.Body, c.HTMLURL, c.CreatedAt, c.UpdatedAt)
				if err != nil {
					r.log.Warn("insert comment failed", "error", err)
				}
				totalComments++
			}
			if len(comments) < 100 {
				break
			}
		}
	}

	r.updateProgress(rc, "collected comments", stageCollectingComments, "", len(issues), len(issues), len(issues), 0, "")
	r.log.Info("comment collection done", "scan", scan.ID, "total_comments", totalComments)
	return nil
}