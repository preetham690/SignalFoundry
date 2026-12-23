// Package research: external_research.go
// Implements the external evidence research pipeline that extends Scan
// results with Hacker News and Stack Exchange data.
package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/models"
	"signalfoundry/backend/internal/source"
)

// extEvidence represents external evidence metadata used for independence checking.
// Two evidence items are considered independent only if independence can be
// positively established from available metadata. Missing metadata does NOT
// prove independence.
type extEvidence struct {
	id             int64
	sourceURL      string
	author         string
	sourceProvider string
	documentID     sql.NullInt64
	// content is the raw evidence text used for near-duplicate detection
	// (isDuplicateContent). It may be empty; empty content never proves
	// duplication on its own.
	content string
}

// ExternalRunner executes external source research for a scan.
type ExternalRunner struct {
	db  *sql.DB
	reg *source.Registry
	log *slog.Logger
}

// NewExternalRunner builds an external research runner.
func NewExternalRunner(db *sql.DB, reg *source.Registry, log *slog.Logger) *ExternalRunner {
	return &ExternalRunner{db: db, reg: reg, log: log}
}

// RunExternalResearch executes the external evidence pipeline for a scan.
func (r *ExternalRunner) RunExternalResearch(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	r.log.Info("external research starting", "scan", scan.ID)

	clusters, err := r.loadClustersWithEvidence(scan.ID)
	if err != nil {
		return err
	}
	if len(clusters) == 0 {
		r.log.Info("no clusters to enrich", "scan", scan.ID)
		return nil
	}

	totalExternal := 0
	for _, cl := range clusters {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		queries := r.buildSearchQueries(cl)
		if len(queries) == 0 {
			continue
		}
		for _, adapter := range r.reg.All() {
			if !adapter.Configured() {
				continue
			}
			for _, q := range queries {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				results, err := adapter.Search(ctx, source.SearchOptions{
					Query: q, Page: 1, PageSize: 20, SortBy: "relevance",
				})
				if err != nil {
					r.log.Warn("external search failed", "provider", adapter.Name(), "query", q, "error", err)
					continue
				}
				if results.Err != "" {
					r.log.Warn("external search returned error", "provider", adapter.Name(), "query", q, "error", results.Err)
				}
				stored, _ := r.storeExternalResults(ctx, scan.ID, cl.ID, adapter.Name(), results.Items)
				totalExternal += stored
			}
		}
	}

	r.log.Info("external research done", "scan", scan.ID, "external_evidence", totalExternal)

	if totalExternal > 0 {
		if err := r.correlateCrossSource(ctx, scan.ID); err != nil {
			r.log.Warn("cross-source correlation failed", "error", err)
		}
	}
	if err := r.updateValidationStatuses(ctx, scan.ID); err != nil {
		r.log.Warn("update validation statuses failed", "error", err)
	}
	return nil
}

// Run implements jobs.Runner for the external research pipeline.
// It loads the scan configuration from the database and delegates to RunExternalResearch.
func (r *ExternalRunner) Run(rc *jobs.RunContext) error {
	scan, err := r.loadScanConfig(rc.ScanID)
	if err != nil {
		return err
	}
	return r.RunExternalResearch(rc.Context, rc, scan)
}

// loadScanConfig loads the scan record needed by RunExternalResearch.
func (r *ExternalRunner) loadScanConfig(scanID int64) (*models.Scan, error) {
	var s models.Scan
	var repoQ, issueQ, progressJS, status, createdAt, updatedAt string
	err := r.db.QueryRow(`
		SELECT id, name, objective, repo_queries, issue_queries, language_filter,
		       min_stars, max_repo_age_days,
		       max_repositories, max_issues_per_repo, max_comments_per_issue, max_search_pages,
		       status, progress_json, error_message, created_at, updated_at
		FROM research_scans WHERE id=?`, scanID).
		Scan(&s.ID, &s.Name, &s.Objective, &repoQ, &issueQ,
			&s.LanguageFilter, &s.MinStars, &s.MaxRepoAgeDays,
			&s.Limits.MaxRepositories, &s.Limits.MaxIssuesPerRepo,
			&s.Limits.MaxCommentsPerIssue, &s.Limits.MaxSearchPages,
			&status, &progressJS, &s.ErrorMessage, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	s.Status = models.ScanStatus(status)
	return &s, nil
}

type clusterWithEvidence struct {
	ID             int64
	Title          string
	Description    string
	Classification string
	SampleProblems []string
	EvidenceIDs    []int64
}

// loadClustersWithEvidence loads all clusters for a scan with their evidence.
func (r *ExternalRunner) loadClustersWithEvidence(scanID int64) ([]clusterWithEvidence, error) {
	rows, err := r.db.Query(`
		SELECT id, title, description, raw_json
		FROM problem_clusters WHERE scan_id=? ORDER BY evidence_count DESC`, scanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []clusterWithEvidence
	for rows.Next() {
		var cl clusterWithEvidence
		var rawJSON string
		if err := rows.Scan(&cl.ID, &cl.Title, &cl.Description, &rawJSON); err != nil {
			return nil, err
		}
		var raw struct {
			EvidenceIDs    []int64 `json:"evidence_ids"`
			Classification string  `json:"classification"`
		}
		_ = json.Unmarshal([]byte(rawJSON), &raw)
		cl.EvidenceIDs = raw.EvidenceIDs
		cl.Classification = raw.Classification

		if len(cl.EvidenceIDs) > 0 {
			placeholders := make([]string, len(cl.EvidenceIDs))
			args := make([]any, len(cl.EvidenceIDs))
			for i, id := range cl.EvidenceIDs {
				placeholders[i] = "?"
				args[i] = id
			}
			inClause := strings.Join(placeholders, ",")
			evRows, _ := r.db.Query(fmt.Sprintf(
				`SELECT extracted_problem FROM evidence WHERE id IN (%s) AND extracted_problem != '' ORDER BY engagement DESC LIMIT 5`, inClause), args...)
			if evRows != nil {
				for evRows.Next() {
					var p string
					_ = evRows.Scan(&p)
					if len(p) > 120 {
						p = p[:120] + "..."
					}
					cl.SampleProblems = append(cl.SampleProblems, p)
				}
				_ = evRows.Close()
			}
		}
		out = append(out, cl)
	}
	return out, rows.Err()
}

// buildSearchQueries generates search queries from a cluster.
func (r *ExternalRunner) buildSearchQueries(cl clusterWithEvidence) []string {
	var queries []string
	title := strings.TrimSpace(cl.Title)
	if idx := strings.Index(title, " ("); idx > 0 {
		title = title[:idx]
	}
	if title != "" {
		queries = append(queries, title)
	}
	for _, p := range cl.SampleProblems {
		if len(queries) >= 3 {
			break
		}
		queries = append(queries, p)
	}
	if cl.Classification != "" && cl.Classification != "other" {
		queries = append(queries, cl.Classification+" problem")
	}
	return queries
}

// storeExternalResults saves search results as external_documents + evidence.
func (r *ExternalRunner) storeExternalResults(ctx context.Context, scanID, clusterID int64, provider source.Provider, items []source.SearchResult) (int, error) {
	stored := 0
	for _, item := range items {
		if ctx.Err() != nil {
			return stored, ctx.Err()
		}
		if strings.TrimSpace(item.Content) == "" && strings.TrimSpace(item.Title) == "" {
			continue
		}

		// Insert external document (dedup on scan_id + provider + source_id).
		var docID int64
		err := r.db.QueryRow(`
			INSERT INTO external_documents (scan_id, provider, source_id, url, title, content, author, published_at, engagement, tags, raw_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '{}')
			ON CONFLICT(scan_id, provider, source_id) DO UPDATE SET
				url=excluded.url, title=excluded.title, content=excluded.content,
				author=excluded.author, published_at=excluded.published_at,
				engagement=excluded.engagement, tags=excluded.tags
			RETURNING id`,
			scanID, string(provider), item.SourceID, item.URL, item.Title, item.Content,
			item.Author, item.PublishedAt, item.Engagement, jsonArray(item.Tags)).Scan(&docID)
		if err != nil {
			r.log.Warn("insert external document failed", "provider", provider, "source_id", item.SourceID, "error", err)
			continue
		}

		classification, confidence := classifyExternalContent(item.Title, item.Content, "")
		sourceURL := item.URL
		_, err = r.db.Exec(`
			INSERT INTO evidence (scan_id, repository_id, issue_id, source_type, source_url, source_provider, document_id,
				title, content, author, engagement, extracted_problem, classification, confidence, source_created_at, source_updated_at)
			VALUES (?, NULL, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(scan_id, source_url) DO NOTHING`,
			scanID, string(provider), sourceURL, string(provider), docID,
			item.Title, item.Content, item.Author, item.Engagement,
			item.Content, classification, confidence, item.PublishedAt, item.PublishedAt)
		if err != nil {
			r.log.Warn("insert external evidence failed", "provider", provider, "error", err)
			continue
		}
		stored++
	}
	return stored, nil
}

// jsonArray serializes a string slice to a JSON array string.
func jsonArray(arr []string) string {
	b, _ := json.Marshal(arr)
	return string(b)
}

// classifyExternalContent classifies external content using keyword heuristics.
func classifyExternalContent(title, content, clusterClass string) (string, float64) {
	text := strings.ToLower(title + " " + content)
	if clusterClass != "" && clusterClass != "other" {
		return clusterClass, 0.7
	}
	keywordScores := map[string]map[string]int{
		"bug_report":                   {"error": 3, "fail": 3, "crash": 3, "bug": 2, "broken": 2},
		"feature_request":              {"feature": 3, "enhance": 3, "add": 2, "support": 2, "missing": 2},
		"performance_problem":          {"slow": 3, "performance": 3, "latency": 3, "throughput": 2},
		"reliability_problem":          {"flaky": 3, "unstable": 3, "deadlock": 3, "timeout": 2},
		"integration_limitation":       {"integrat": 3, "api": 2, "webhook": 2, "connector": 2},
		"operational_complexity":       {"deploy": 3, "docker": 3, "kubernetes": 3, "pipeline": 2},
		"developer_experience_problem": {"devex": 3, "ux": 3, "setup": 2, "install": 2},
		"documentation_problem":        {"document": 3, "docs": 3, "readme": 2, "example": 2},
		"security_concern":             {"security": 3, "vulnerab": 3, "exploit": 3, "cve": 3},
	}
	bestClass := "other"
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

// correlateCrossSource finds GitHub + external evidence pairs that likely
// describe the same problem and records them in cross_source_matches.
func (r *ExternalRunner) correlateCrossSource(ctx context.Context, scanID int64) error {
	rows, err := r.db.Query(`SELECT id FROM problem_clusters WHERE scan_id=?`, scanID)
	if err != nil {
		return err
	}
	defer rows.Close()

	var clusterIDs []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		clusterIDs = append(clusterIDs, id)
	}

	for _, cid := range clusterIDs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Get GitHub evidence for this cluster.
		ghRows, _ := r.db.Query(`
			SELECT e.id, e.extracted_problem, e.classification
			FROM evidence e
			JOIN cluster_evidence ce ON ce.evidence_id = e.id
			WHERE ce.cluster_id = ? AND e.source_provider = 'github'
			ORDER BY e.engagement DESC`, cid)
		if ghRows == nil {
			continue
		}
		var ghEvidences []struct {
			ID      int64
			Problem string
			Class   string
		}
		for ghRows.Next() {
			var e struct {
				ID      int64
				Problem string
				Class   string
			}
			_ = ghRows.Scan(&e.ID, &e.Problem, &e.Class)
			ghEvidences = append(ghEvidences, e)
		}
		_ = ghRows.Close()

		// Get external evidence for this cluster.
		extRows, _ := r.db.Query(`
			SELECT e.id, e.extracted_problem, e.classification, e.source_provider
			FROM evidence e
			JOIN cluster_evidence ce ON ce.evidence_id = e.id
			WHERE ce.cluster_id = ? AND e.source_provider != 'github'
			ORDER BY e.engagement DESC`, cid)
		if extRows == nil {
			continue
		}
		var extEvidences []struct {
			ID       int64
			Problem  string
			Class    string
			Provider string
		}
		for extRows.Next() {
			var e struct {
				ID       int64
				Problem  string
				Class    string
				Provider string
			}
			_ = extRows.Scan(&e.ID, &e.Problem, &e.Class, &e.Provider)
			extEvidences = append(extEvidences, e)
		}
		_ = extRows.Close()

		// Correlation: same classification + Jaccard similarity >= 0.4.
		// Higher threshold (0.4 vs 0.25) ensures stronger evidence of same problem.
		// Only records matches that could contribute to valid corroboration.
		for _, gh := range ghEvidences {
			for _, ext := range extEvidences {
				if gh.Class != ext.Class {
					continue
				}
				if gh.Class == "other" || ext.Class == "other" {
					continue // Require meaningful classification match (relevance)
				}
				sim := jaccardSimilarity(gh.Problem, ext.Problem)
				if sim >= 0.4 {
					_, _ = r.db.Exec(`
						INSERT INTO cross_source_matches (cluster_id, github_ev_id, external_ev_id, confidence, explanation)
						VALUES (?, ?, ?, ?, ?)
						ON CONFLICT DO NOTHING`,
						cid, gh.ID, ext.ID, sim, fmt.Sprintf("Jaccard similarity %.2f on %s evidence", sim, ext.Provider))
				}
			}
		}
	}
	return nil
}

// jaccardSimilarity computes word-level Jaccard similarity.
func jaccardSimilarity(a, b string) float64 {
	setA := tokenizeForJaccard(a)
	setB := tokenizeForJaccard(b)
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	intersection := 0
	for w := range setA {
		if setB[w] {
			intersection++
		}
	}
	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func tokenizeForJaccard(text string) map[string]bool {
	text = strings.ToLower(text)
	stopwords := map[string]bool{
		"the": true, "a": true, "an": true, "is": true, "are": true, "and": true, "or": true,
		"to": true, "of": true, "in": true, "for": true, "with": true, "on": true, "as": true,
		"by": true, "at": true, "from": true, "this": true, "that": true, "it": true, "be": true,
	}
	set := make(map[string]bool)
	for _, w := range strings.Fields(text) {
		w = strings.Trim(w, ".,!?:;\"'()[]{}<>")
		if len(w) < 3 || stopwords[w] {
			continue
		}
		set[w] = true
	}
	return set
}

// hasValidCorroboration checks if an opportunity has valid cross-source corroboration.
// Requirements (requirement 3):
// - At least one cross-source match with confidence >= 0.4
// - Matching classification between GitHub and external evidence (relevance)
// - External evidence from at least 2 distinct providers OR 2+ independent external evidence items
// - External evidence must be linked to the opportunity's cluster
func (r *ExternalRunner) hasValidCorroboration(ctx context.Context, opportunityID int64) bool {
	// Get the cluster ID for this opportunity.
	var clusterID int64
	err := r.db.QueryRow(`SELECT cluster_id FROM opportunities WHERE id = ?`, opportunityID).Scan(&clusterID)
	if err != nil {
		return false
	}

	// Count high-confidence cross-source matches with matching classification.
	var highConfMatches int
	err = r.db.QueryRow(`
		SELECT COUNT(*) FROM cross_source_matches csm
		JOIN evidence gh ON gh.id = csm.github_ev_id
		JOIN evidence ext ON ext.id = csm.external_ev_id
		WHERE csm.cluster_id = ?
		  AND csm.confidence >= 0.4
		  AND gh.classification = ext.classification
		  AND gh.classification != 'other'
		  AND ext.classification != 'other'`, clusterID).Scan(&highConfMatches)
	if err != nil || highConfMatches == 0 {
		return false
	}

	// Check independence using available metadata.
	// We need at least 2 genuinely independent external evidence items.
	// Independence criteria (all must be satisfied for a pair to count as independent):
	// 1. Different source URLs (duplicate URLs = same document, not independent)
	// 2. Different authors (when author metadata is available; missing author != proof of independence)
	// 3. Different source providers OR different external_documents (document_id)
	// 4. Not from the same discussion/thread (same document_id = same source document)
	//
	// If metadata is insufficient to establish independence, we do NOT assume independence.
	// The opportunity stays at discovery_only.

	// First, get all qualifying external evidence with their metadata,
	// including content for near-duplicate detection.
	rows, err := r.db.Query(`
		SELECT DISTINCT
			ext.id,
			ext.source_url,
			ext.author,
			ext.source_provider,
			ext.document_id,
			ext.content
		FROM cross_source_matches csm
		JOIN evidence ext ON ext.id = csm.external_ev_id
		WHERE csm.cluster_id = ?
		  AND csm.confidence >= 0.4
		  AND ext.source_provider != 'github'
		  AND ext.classification != 'other'`, clusterID)
	if err != nil {
		return false
	}
	defer rows.Close()

	var evidences []extEvidence
	for rows.Next() {
		var e extEvidence
		if err := rows.Scan(&e.id, &e.sourceURL, &e.author, &e.sourceProvider, &e.documentID, &e.content); err != nil {
			return false
		}
		evidences = append(evidences, e)
	}

	if len(evidences) < 2 {
		return false
	}

	// Count genuinely independent evidence pairs.
	// Two evidence items are independent if:
	// - Different source URLs (required)
	// - Different authors (when both have authors; if either missing, cannot confirm independence via author)
	// - Different document_id (when both have document_id; same document_id = same source document)
	// - Different source_provider (provides additional independence signal)
	//
	// We require at least ONE pair of evidence items that are demonstrably independent.
	independentPairs := 0
	for i := 0; i < len(evidences); i++ {
		for j := i + 1; j < len(evidences); j++ {
			if r.areIndependent(evidences[i], evidences[j]) {
				independentPairs++
			}
		}
	}

	// Also check the two-provider route: at least 2 distinct providers with at least
	// one evidence item each that passes the independence check against the other provider's items.
	distinctProviders := make(map[string]bool)
	for _, e := range evidences {
		distinctProviders[e.sourceProvider] = true
	}

	// Requirement: either
	// (a) at least 2 distinct providers AND at least one independent cross-provider pair, OR
	// (b) at least 2 independent evidence items (regardless of provider count)
	hasTwoProviders := len(distinctProviders) >= 2
	hasIndependentPair := independentPairs > 0

	if !hasIndependentPair {
		return false
	}

	if hasTwoProviders {
		// Verify there's at least one independent pair across different providers
		crossProviderIndependent := false
		for i := 0; i < len(evidences); i++ {
			for j := i + 1; j < len(evidences); j++ {
				if evidences[i].sourceProvider != evidences[j].sourceProvider && r.areIndependent(evidences[i], evidences[j]) {
					crossProviderIndependent = true
					break
				}
			}
			if crossProviderIndependent {
				break
			}
		}
		if !crossProviderIndependent {
			return false
		}
		return true
	}

	// Single provider path: need at least 2 independent evidence items from that provider
	return hasIndependentPair
}

// duplicateContentJaccardThreshold is the word-level Jaccard similarity at or
// above which two evidence contents are treated as near-duplicates of the
// same underlying discussion. This threshold only ever REJECTS independence;
// it never grants it.
const duplicateContentJaccardThreshold = 0.70

// isDuplicateContent reports whether two evidence contents are near-duplicates,
// i.e. likely refer to the same underlying discussion or duplicated content
// (for example the same discussion cross-posted under different URLs or
// providers).
//
// This is heuristic near-duplicate detection, NOT complete discussion-level
// deduplication: heavily paraphrased or superficially reworded duplicates are
// not caught, and the check operates on the stored content, which is capped
// in length and may be empty.
//
// If either content is empty or has no significant tokens, no duplication
// judgment is possible and false is returned: missing content is never treated
// as duplication, and never as independence.
func isDuplicateContent(a, b string) bool {
	setA := tokenizeForJaccard(a)
	setB := tokenizeForJaccard(b)
	if len(setA) == 0 || len(setB) == 0 {
		return false
	}
	return jaccardSimilarity(a, b) >= duplicateContentJaccardThreshold
}

// areIndependent checks if two external evidence items are genuinely
// independent.
//
// Hard requirement: two non-empty, different source URLs, compared after
// trimming surrounding whitespace only (no case folding or other
// canonicalization). An empty or whitespace-only URL carries no identity,
// and two URLs that are identical apart from surrounding whitespace are the
// same URL.
//
// Independence is established only by PRESENT metadata:
//   - different verified source providers, when BOTH provider values are
//     non-empty after normalization;
//   - distinct authors (both present, after whitespace normalization); or
//   - distinct source documents (document_id).
//
// Missing metadata never proves independence: absent author, document, or
// provider fields are simply ignored. Distinct content only avoids the
// duplicate-content rejection below; it does not by itself prove
// independence.
//
// A pair that refers to the same underlying discussion or duplicated
// content is NOT independent even when its URLs, document_ids, authors, or
// providers differ (detected via isDuplicateContent, a heuristic
// near-duplicate check).
func (r *ExternalRunner) areIndependent(a, b extEvidence) bool {
	// 1. Two non-empty, different source URLs are a hard requirement.
	// URLs are normalized by trimming surrounding whitespace only, before
	// the empty check and the equality check.
	urlA := strings.TrimSpace(a.sourceURL)
	urlB := strings.TrimSpace(b.sourceURL)
	if urlA == "" || urlB == "" {
		return false
	}
	if urlA == urlB {
		return false
	}

	// 2. Same document_id = same source document / discussion thread
	// (e.g., same Hacker News thread, same Reddit post). Different comments
	// from the same discussion share a document_id and never count as
	// independent sources.
	if a.documentID.Valid && b.documentID.Valid && a.documentID.Int64 == b.documentID.Int64 {
		return false
	}

	// 3. Author check (normalized): authors are compared after trimming
	// surrounding whitespace, so the same author with different surrounding
	// whitespace is still the same author. If both have authors, they must
	// differ. If either author is missing/empty, we cannot confirm
	// independence via author; missing author does NOT count as evidence of
	// independence.
	authorA := strings.TrimSpace(a.author)
	authorB := strings.TrimSpace(b.author)
	if authorA != "" && authorB != "" && authorA == authorB {
		return false
	}

	// 4. Near-duplicate content: items that refer to the same underlying
	// discussion or duplicated content are not independent even when they
	// have different URLs, document_ids, authors, or providers (e.g., a
	// cross-posted question on two platforms). Heuristic only — see
	// isDuplicateContent.
	if isDuplicateContent(a.content, b.content) {
		return false
	}

	// 5. Different verified source providers is a positive independence
	// signal, but only when BOTH provider values are present (non-empty
	// after trimming whitespace) and differ. Missing or empty provider
	// metadata never establishes independence on its own.
	providerA := strings.TrimSpace(a.sourceProvider)
	providerB := strings.TrimSpace(b.sourceProvider)
	if providerA != "" && providerB != "" && providerA != providerB {
		return true
	}

	// 6. Otherwise (same provider, or a missing/empty provider value),
	// independence must be positively established by distinct authors
	// (both present, normalized) or distinct document_ids.
	if authorA != "" && authorB != "" && authorA != authorB {
		return true
	}
	if a.documentID.Valid && b.documentID.Valid && a.documentID.Int64 != b.documentID.Int64 {
		return true
	}

	// Cannot establish independence with available metadata
	return false
}

// calculateCrossSourceConfidence computes a confidence score based on match quality.
// Retains individual match confidence values and requires at least one qualifying match
// with confidence >= 0.4, matching classification and verified evidence independence.
// Aggregate confidence is not used as the sole qualification for corroboration.
func (r *ExternalRunner) calculateCrossSourceConfidence(ctx context.Context, opportunityID int64) float64 {
	var clusterID int64
	err := r.db.QueryRow(`SELECT cluster_id FROM opportunities WHERE id = ?`, opportunityID).Scan(&clusterID)
	if err != nil {
		return 0.0
	}

	// Get individual qualifying match confidences (confidence >= 0.4, matching classification).
	// We do NOT use average confidence as the sole qualification for corroboration,
	// as this can conceal weak individual matches.
	rows, err := r.db.Query(`
		SELECT DISTINCT csm.confidence
		FROM cross_source_matches csm
		JOIN evidence gh ON gh.id = csm.github_ev_id
		JOIN evidence ext ON ext.id = csm.external_ev_id
		WHERE csm.cluster_id = ?
		  AND csm.confidence >= 0.4
		  AND gh.classification = ext.classification
		  AND gh.classification != 'other'
		  AND ext.classification != 'other'`, clusterID)
	if err != nil {
		return 0.0
	}
	defer rows.Close()

	var qualifyingConfidences []float64
	for rows.Next() {
		var conf float64
		if err := rows.Scan(&conf); err != nil {
			continue
		}
		qualifyingConfidences = append(qualifyingConfidences, conf)
	}

	if len(qualifyingConfidences) == 0 {
		return 0.0
	}

	// Check if at least one qualifying match has confidence >= 0.4 (already guaranteed by query)
	// and return the highest qualifying confidence as the representative score.
	// This ensures we don't use average to conceal weak matches.
	maxConf := qualifyingConfidences[0]
	for _, conf := range qualifyingConfidences[1:] {
		if conf > maxConf {
			maxConf = conf
		}
	}

	// Return the maximum qualifying confidence, with a note that this represents
	// the best individual match, not an average that could conceal weak matches.
	return maxConf
}

// isStatusUpgrade returns true if newStatus is a valid upgrade from currentStatus.
// Status hierarchy (monotonic): discovery_only < cross_source_corroborated < competition_researched
// < customer_validation_pending < customer_validated
// Automated research can only reach cross_source_corroborated.
func isStatusUpgrade(current, next string) bool {
	rank := map[string]int{
		"discovery_only":              0,
		"cross_source_corroborated":   1,
		"competition_researched":      2,
		"customer_validation_pending": 3,
		"customer_validated":          4,
	}
	currRank := rank[current]
	nextRank := rank[next]
	// Allow same status (no change) or upgrade.
	return nextRank >= currRank
}

// updateValidationStatuses refreshes the opportunity_validation table.
// Implements strict validation status semantics:
//   - discovery_only: GitHub evidence exists, but external corroboration has not been established.
//   - cross_source_corroborated: At least one relevant external source independently supports the same
//     underlying problem, with sufficient evidence (relevance + independence requirements).
//   - competition_researched: Competitor research has actually been performed and findings recorded
//     (including explicit no-relevant-competitor finding).
//   - customer_validation_pending / customer_validated: Only set via manual/customer research, never by automated research.
//
// Status updates are monotonic (never downgrade). Failed/partial research never advances status.
// Zero relevant external evidence leaves status at discovery_only.
func (r *ExternalRunner) updateValidationStatuses(ctx context.Context, scanID int64) error {
	rows, err := r.db.Query(`
		SELECT o.id FROM opportunities o
		JOIN opportunity_scan os ON os.opportunity_id = o.id
		WHERE os.scan_id = ?`, scanID)
	if err != nil {
		return err
	}
	defer rows.Close()

	var oppIDs []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		oppIDs = append(oppIDs, id)
	}

	for _, oid := range oppIDs {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Load current validation status to enforce monotonicity.
		var currentStatus string
		err := r.db.QueryRow(`SELECT status FROM opportunity_validation WHERE opportunity_id = ?`, oid).Scan(&currentStatus)
		if err == sql.ErrNoRows {
			currentStatus = "discovery_only"
		} else if err != nil {
			r.log.Warn("load current validation status failed", "opportunity", oid, "error", err)
			currentStatus = "discovery_only"
		}

		// Never downgrade from customer validation states (requirement 7).
		if currentStatus == "customer_validation_pending" || currentStatus == "customer_validated" {
			r.log.Debug("skipping validation update for customer-validated opportunity", "opportunity", oid, "status", currentStatus)
			continue
		}

		var extCount, providerCount, crossCount, compCount int
		_ = r.db.QueryRow(`
			SELECT COUNT(DISTINCT e.id) FROM opportunity_evidence oe
			JOIN evidence e ON e.id = oe.evidence_id
			WHERE oe.opportunity_id = ? AND e.source_provider != 'github'`, oid).Scan(&extCount)
		_ = r.db.QueryRow(`
			SELECT COUNT(DISTINCT e.source_provider) FROM opportunity_evidence oe
			JOIN evidence e ON e.id = oe.evidence_id
			WHERE oe.opportunity_id = ? AND e.source_provider != 'github'`, oid).Scan(&providerCount)
		_ = r.db.QueryRow(`
			SELECT COUNT(*) FROM cross_source_matches csm
			JOIN problem_clusters pc ON pc.id = csm.cluster_id
			JOIN opportunities o ON o.cluster_id = pc.id
			WHERE o.id = ?`, oid).Scan(&crossCount)
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM competitor_facts WHERE opportunity_id=?`, oid).Scan(&compCount)

		// Determine if we have *relevant* corroboration (requirement 3).
		// Jaccard similarity alone is NOT sufficient. We require:
		// 1. At least one cross-source match with confidence >= 0.4 (stronger than 0.25)
		// 2. The external evidence must be from a DIFFERENT provider than GitHub (independence)
		// 3. The external evidence must have matching classification (relevance)
		// 4. At least 2 distinct external providers OR 2+ independent external evidence items
		hasCorroboration := r.hasValidCorroboration(ctx, oid)

		// Determine new status based on strict rules.
		newStatus := currentStatus

		// Only advance from discovery_only if we have valid corroboration.
		if currentStatus == "discovery_only" && hasCorroboration {
			newStatus = "cross_source_corroborated"
		}

		// competition_researched is ONLY set when competitor research is explicitly performed
		// (via API or manual process), NOT automatically after external research.
		// The compCount > 0 check here only reflects whether facts exist, not whether
		// research was performed. We do NOT auto-advance based on compCount.
		// (Requirement 2: do not automatically advance to competition_researched)

		// Monotonicity: never downgrade (requirement 6).
		if !isStatusUpgrade(currentStatus, newStatus) {
			newStatus = currentStatus
		}

		// Calculate cross-source confidence based on match quality.
		crossConf := r.calculateCrossSourceConfidence(ctx, oid)

		_, _ = r.db.Exec(`
			INSERT INTO opportunity_validation (opportunity_id, status, external_evidence_count, cross_source_confidence, competitor_researched, updated_at)
			VALUES (?, ?, ?, ?, ?, datetime('now'))
			ON CONFLICT(opportunity_id) DO UPDATE SET
				status=excluded.status, external_evidence_count=excluded.external_evidence_count,
				cross_source_confidence=excluded.cross_source_confidence,
				competitor_researched=excluded.competitor_researched, updated_at=datetime('now')`,
			oid, newStatus, extCount, crossConf, compCount)
	}
	return nil
}
