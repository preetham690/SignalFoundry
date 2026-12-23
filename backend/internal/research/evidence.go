// Package research implements the real GitHub research pipeline runner.
package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"

	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/models"
)

// EvidenceExtractor handles deterministic evidence extraction and classification.
type EvidenceExtractor struct {
	db  *sql.DB
	log *slog.Logger
}

func NewEvidenceExtractor(db *sql.DB, log *slog.Logger) *EvidenceExtractor {
	return &EvidenceExtractor{db: db, log: log}
}

// ExtractEvidence processes all issues for a scan and creates evidence records.
// Returns the number of evidence records created.
func (e *EvidenceExtractor) ExtractEvidence(ctx context.Context, scanID int64) (int, error) {
	rows, err := e.db.Query(`
		SELECT i.id, i.repository_id, i.github_id, i.number, i.title, i.body, i.url,
		       i.labels, i.state, i.author_login, i.comments_count, i.created_at, i.updated_at,
		       r.full_name
		FROM issues i
		JOIN repositories r ON r.id = i.repository_id
		WHERE i.scan_id=?`, scanID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type issueRow struct {
		id            int64
		repoID        int64
		githubID      int64
		number        int
		title         string
		body          string
		url           string
		labelsJSON    string
		state         string
		author        string
		commentsCount int
		createdAt     string
		updatedAt     string
		repoFullName  string
	}

	var issues []issueRow
	for rows.Next() {
		var ir issueRow
		if err := rows.Scan(&ir.id, &ir.repoID, &ir.githubID, &ir.number, &ir.title, &ir.body,
			&ir.url, &ir.labelsJSON, &ir.state, &ir.author, &ir.commentsCount,
			&ir.createdAt, &ir.updatedAt, &ir.repoFullName); err != nil {
			return 0, err
		}
		issues = append(issues, ir)
	}

	created := 0
	for _, issue := range issues {
		if ctx.Err() != nil {
			return created, ctx.Err()
		}

		// Parse labels.
		var labels []string
		_ = json.Unmarshal([]byte(issue.labelsJSON), &labels)

		// Extract problem statement.
		problem := extractProblem(issue.title, issue.body)

		// Classify.
		classification, confidence := classifyIssue(issue.title, issue.body, labels)

		// Engagement = comments + 1 (the issue itself).
		engagement := issue.commentsCount + 1

		// Source URL is the issue URL.
		sourceURL := issue.url

		// Insert evidence (UNIQUE on scan_id + source_url prevents duplicates).
		_, err = e.db.Exec(`
			INSERT INTO evidence (scan_id, repository_id, issue_id, source_type, source_url,
				title, content, author, engagement, extracted_problem, classification,
				confidence, source_created_at, source_updated_at)
			VALUES (?, ?, ?, 'issue', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(scan_id, source_url) DO NOTHING`,
			scanID, issue.repoID, issue.id, sourceURL,
			issue.title, issue.body, issue.author, engagement,
			problem, classification, confidence,
			issue.createdAt, issue.updatedAt)
		if err != nil {
			e.log.Warn("insert evidence failed", "issue", issue.number, "error", err)
			continue
		}
		created++
	}

	e.log.Info("evidence extraction done", "scan", scanID, "created", created)
	return created, nil
}

// extractProblem derives a concise problem statement from title + body.
// Heuristic: first non-empty paragraph of body, or title if body is empty/template.
func extractProblem(title, body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return title
	}
	// Common issue template markers — stop at the first one.
	templateMarkers := []string{
		"### ", "## ", "# ", "---", "## Expected", "## Actual",
		"## Steps to Reproduce", "## Environment", "## Version",
		"### Description", "### Expected Behavior", "### Actual Behavior",
	}
	for _, m := range templateMarkers {
		if idx := strings.Index(body, m); idx > 0 {
			body = body[:idx]
			break
		}
	}
	// Take first paragraph (up to blank line or 500 chars).
	paragraphs := strings.Split(body, "\n\n")
	for _, p := range paragraphs {
		p = strings.TrimSpace(p)
		if p != "" && len(p) > 10 {
			if len(p) > 500 {
				p = p[:500] + "..."
			}
			return p
		}
	}
	// Fallback: title.
	if len(title) > 500 {
		title = title[:500] + "..."
	}
	return title
}

// classifyIssue returns (classification, confidence) based on labels + keywords.
// Priority: explicit labels > keyword scoring > fallback 'other'.
func classifyIssue(title, body string, labels []string) (string, float64) {
	text := strings.ToLower(title + " " + body)

	// Label-based classification (high confidence).
	labelMap := map[string]string{
		"bug":                 string(models.ClassBugReport),
		"bugs":                string(models.ClassBugReport),
		"crash":               string(models.ClassBugReport),
		"regression":          string(models.ClassBugReport),
		"feature":             string(models.ClassFeatureRequest),
		"enhancement":         string(models.ClassFeatureRequest),
		"feature request":     string(models.ClassFeatureRequest),
		"wishlist":            string(models.ClassFeatureRequest),
		"performance":         string(models.ClassPerformance),
		"slow":                string(models.ClassPerformance),
		"latency":             string(models.ClassPerformance),
		"reliability":         string(models.ClassReliability),
		"flaky":               string(models.ClassReliability),
		"unstable":            string(models.ClassReliability),
		"documentation":       string(models.ClassDocumentation),
		"docs":                string(models.ClassDocumentation),
		"typo":                string(models.ClassDocumentation),
		"security":            string(models.ClassSecurity),
		"vulnerability":       string(models.ClassSecurity),
		"cve":                 string(models.ClassSecurity),
		"integration":         string(models.ClassIntegration),
		"api":                 string(models.ClassIntegration),
		"connector":           string(models.ClassIntegration),
		"operational":         string(models.ClassOperational),
		"deployment":          string(models.ClassOperational),
		"docker":              string(models.ClassOperational),
		"kubernetes":          string(models.ClassOperational),
		"devex":               string(models.ClassDevEx),
		"developer experience": string(models.ClassDevEx),
		"ux":                  string(models.ClassDevEx),
		"setup":               string(models.ClassDevEx),
		"onboarding":          string(models.ClassDevEx),
	}
	for _, label := range labels {
		l := strings.ToLower(label)
		if class, ok := labelMap[l]; ok {
			return class, 0.85
		}
		// Partial match for compound labels like "type:bug", "kind/feature".
		for k, v := range labelMap {
			if strings.Contains(l, k) {
				return v, 0.8
			}
		}
	}

	// Keyword-based scoring (medium confidence).
	keywordScores := map[string]map[string]int{
		string(models.ClassBugReport):      {"error": 3, "fail": 3, "crash": 3, "panic": 3, "exception": 3, "bug": 2, "broken": 2, "incorrect": 2, "wrong": 2},
		string(models.ClassFeatureRequest): {"feature": 3, "enhance": 3, "add": 2, "support": 2, "request": 2, "would be nice": 2, "missing": 2},
		string(models.ClassPerformance):    {"slow": 3, "performance": 3, "latency": 3, "throughput": 2, "cpu": 2, "memory": 2, "optimize": 2},
		string(models.ClassReliability):    {"flaky": 3, "unstable": 3, "race": 3, "deadlock": 3, "leak": 3, "timeout": 2, "hang": 2},
		string(models.ClassDocumentation):  {"document": 3, "docs": 3, "readme": 2, "typo": 2, "comment": 2, "example": 2},
		string(models.ClassSecurity):       {"security": 3, "vulnerab": 3, "exploit": 3, "cve": 3, "auth": 2, "permission": 2, "encrypt": 2},
		string(models.ClassIntegration):    {"integrat": 3, "api": 2, "webhook": 2, "connector": 2, "plugin": 2, "sdk": 2},
		string(models.ClassOperational):    {"deploy": 3, "docker": 3, "kubernetes": 3, "k8s": 3, "ci/cd": 3, "pipeline": 2, "build": 2, "release": 2},
		string(models.ClassDevEx):          {"devex": 3, "developer experience": 3, "ux": 3, "setup": 2, "install": 2, "config": 2, "onboard": 2, "ease": 2},
	}

	bestClass := string(models.ClassOther)
	bestScore := 0
	for class, keywords := range keywordScores {
		score := 0
		for kw, weight := range keywords {
			if strings.Contains(text, kw) {
				score += weight
			}
		}
		if score > bestScore {
			bestScore = score
			bestClass = class
		}
	}

	confidence := 0.4
	if bestScore >= 5 {
		confidence = 0.65
	} else if bestScore >= 3 {
		confidence = 0.55
	}
	return bestClass, confidence
}

// Regex for issue template detection (unused but kept for reference).
var templateRegex = regexp.MustCompile(`(?i)(###|##|#)\s*(expected|actual|steps|environment|version|description|behavior)`)
// extractEvidence is the Runner method that delegates to EvidenceExtractor.
func (r *Runner) extractEvidence(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	r.updateProgress(rc, "extracting evidence", stageExtractingEvidence, "", 0, 0, 0, 0, "")
	extractor := NewEvidenceExtractor(r.db, r.log)
	created, err := extractor.ExtractEvidence(ctx, scan.ID)
	if err != nil {
		return err
	}
	r.updateProgress(rc, "evidence extracted", stageExtractingEvidence, "", 0, 0, 0, created, "")
	return nil
}