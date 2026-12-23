// Package research implements the real GitHub research pipeline runner.
package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"signalfoundry/backend/internal/models"
)

// ClusterQualitySummary is the evaluation result for a single cluster.
type ClusterQualitySummary struct {
	// ClusterID is the database ID.
	ClusterID int64 `json:"cluster_id"`
	// Title is the cluster title.
	Title string `json:"title"`
	// ProblemSummary is a brief description.
	ProblemSummary string `json:"problem_summary"`
	// TotalEvidenceCount is the number of evidence records.
	TotalEvidenceCount int `json:"total_evidence_count"`
	// DistinctRepositoryCount is the number of distinct repositories.
	DistinctRepositoryCount int `json:"distinct_repository_count"`
	// DistinctAuthorCount is the number of distinct authors.
	DistinctAuthorCount int `json:"distinct_author_count"`
	// ClassificationDistribution maps classification to count.
	ClassificationDistribution map[string]int `json:"classification_distribution"`
	// SupportingEvidenceLinks is a list of evidence source URLs.
	SupportingEvidenceLinks []string `json:"supporting_evidence_links,omitempty"`
	// QualityFlags are identified issues with this cluster.
	QualityFlags []string `json:"quality_flags"`
	// QualityScore is a heuristic 0-1 score (higher = better quality).
	QualityScore float64 `json:"quality_score"`
}

// ClusterEvaluationReport is the full evaluation for a scan.
type ClusterEvaluationReport struct {
	ScanID int64 `json:"scan_id"`
	// TotalClusters is the total number of clusters evaluated.
	TotalClusters int `json:"total_clusters"`
	// Clusters is the per-cluster evaluation.
	Clusters []ClusterQualitySummary `json:"clusters"`
	// WeakIndependenceOpportunities lists cluster IDs with weak evidence independence.
	WeakIndependenceClusters []int64 `json:"weak_independence_clusters,omitempty"`
	// SuspectedFalsePositives lists cluster IDs suspected of false-positive grouping.
	SuspectedFalsePositives []int64 `json:"suspected_false_positives,omitempty"`
}

// clusterEvalRow is the internal representation for evaluation.
type clusterEvalRow struct {
	ID          int64
	Title       string
	Description string
	RawJSON     string
}

// loadClustersForEvaluation loads clusters with their raw JSON for evaluation.
func (r *Runner) loadClustersForEvaluation(scanID int64) ([]clusterEvalRow, error) {
	rows, err := r.db.Query(`
		SELECT id, title, description, raw_json
		FROM problem_clusters WHERE scan_id=? ORDER BY id`, scanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clusters []clusterEvalRow
	for rows.Next() {
		var cr clusterEvalRow
		if err := rows.Scan(&cr.ID, &cr.Title, &cr.Description, &cr.RawJSON); err != nil {
			return nil, err
		}
		clusters = append(clusters, cr)
	}
	return clusters, rows.Err()
}

// EvaluateClusterQuality runs the cluster quality evaluation for a scan.
func (r *Runner) EvaluateClusterQuality(ctx context.Context, scanID int64) (*ClusterEvaluationReport, error) {
	report := &ClusterEvaluationReport{ScanID: scanID}

	clusters, err := r.loadClustersForEvaluation(scanID)
	if err != nil {
		return nil, fmt.Errorf("load clusters: %w", err)
	}

	for _, cluster := range clusters {
		summary, err := r.evaluateSingleCluster(ctx, scanID, cluster)
		if err != nil {
			r.log.Warn("cluster evaluation failed", "cluster", cluster.ID, "error", err)
			continue
		}
		report.Clusters = append(report.Clusters, *summary)
		report.TotalClusters++

		if summary.DistinctRepositoryCount == 1 && summary.TotalEvidenceCount >= 2 {
			report.WeakIndependenceClusters = append(report.WeakIndependenceClusters, cluster.ID)
		}
		if summary.QualityScore < 0.3 {
			report.SuspectedFalsePositives = append(report.SuspectedFalsePositives, cluster.ID)
		}
	}

	return report, nil
}

// evaluateSingleCluster computes the quality summary for one cluster.
func (r *Runner) evaluateSingleCluster(ctx context.Context, scanID int64, cluster clusterEvalRow) (*ClusterQualitySummary, error) {
	var raw struct {
		EvidenceIDs []int64 `json:"evidence_ids"`
	}
	_ = json.Unmarshal([]byte(cluster.RawJSON), &raw)

	summary := &ClusterQualitySummary{
		ClusterID:                  cluster.ID,
		Title:                      cluster.Title,
		ProblemSummary:             cluster.Description,
		ClassificationDistribution: map[string]int{},
		QualityFlags:               []string{},
	}

	if len(raw.EvidenceIDs) == 0 {
		summary.QualityScore = 0.0
		summary.QualityFlags = append(summary.QualityFlags, "no linked evidence")
		return summary, nil
	}

	placeholders := make([]string, len(raw.EvidenceIDs))
	args := make([]any, 0, len(raw.EvidenceIDs))
	for i, id := range raw.EvidenceIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	placeholdersStr := strings.Join(placeholders, ",")

	var distinctRepoCount, distinctAuthorCount, totalEvidenceCount int
	err := r.db.QueryRow(fmt.Sprintf(`
		SELECT COUNT(DISTINCT repository_id), COUNT(DISTINCT author), COUNT(*)
		FROM evidence WHERE id IN (%s)`, placeholdersStr), args...).
		Scan(&distinctRepoCount, &distinctAuthorCount, &totalEvidenceCount)
	if err != nil {
		return nil, fmt.Errorf("count evidence: %w", err)
	}

	rows, err := r.db.Query(fmt.Sprintf(`
		SELECT classification, COUNT(*) FROM evidence WHERE id IN (%s) GROUP BY classification`, placeholdersStr), args...)
	if err == nil {
		for rows.Next() {
			var class string
			var count int
			if err := rows.Scan(&class, &count); err == nil {
				summary.ClassificationDistribution[class] = count
			}
		}
		_ = rows.Close()
	}

	var evidenceLinks []string
	linkRows, err := r.db.Query(fmt.Sprintf(`
		SELECT source_url FROM evidence WHERE id IN (%s) AND source_url != '' LIMIT 5`, placeholdersStr), args...)
	if err == nil {
		for linkRows.Next() {
			var link string
			if err := linkRows.Scan(&link); err == nil {
				evidenceLinks = append(evidenceLinks, link)
			}
		}
		_ = linkRows.Close()
	}
	summary.SupportingEvidenceLinks = evidenceLinks

	summary.DistinctRepositoryCount = distinctRepoCount
	summary.DistinctAuthorCount = distinctAuthorCount
	summary.TotalEvidenceCount = totalEvidenceCount

	flags := []string{}
	score := 0.5

	if distinctRepoCount == 1 {
		flags = append(flags, "single-repository cluster: cross-project validation not available")
		score -= 0.2
	}
	if len(summary.ClassificationDistribution) > 3 {
		flags = append(flags, fmt.Sprintf("diverse classifications (%d types): potential false-positive grouping", len(summary.ClassificationDistribution)))
		score -= 0.15
	}
	if totalEvidenceCount < 2 {
		flags = append(flags, "insufficient evidence for reliable clustering")
		score -= 0.3
	}
	if totalEvidenceCount > len(summary.ClassificationDistribution)*2 {
		flags = append(flags, "potentially duplicate or near-duplicate evidence")
		score -= 0.1
	}
	if distinctRepoCount >= 2 {
		score += 0.15
	}
	if distinctAuthorCount >= 3 {
		score += 0.1
	}

	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}
	summary.QualityScore = score
	summary.QualityFlags = flags

	return summary, nil
}

// GetClusterEvidence returns the evidence records belonging to a cluster.
func (r *Runner) GetClusterEvidence(ctx context.Context, clusterID int64) ([]models.Evidence, error) {
	var rawJSON string
	err := r.db.QueryRow(`SELECT raw_json FROM problem_clusters WHERE id=?`, clusterID).Scan(&rawJSON)
	if err != nil {
		return nil, err
	}

	var raw struct {
		EvidenceIDs []int64 `json:"evidence_ids"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
		return nil, err
	}

	if len(raw.EvidenceIDs) == 0 {
		return []models.Evidence{}, nil
	}

	placeholders := make([]string, len(raw.EvidenceIDs))
	args := make([]any, 0, len(raw.EvidenceIDs))
	for i, id := range raw.EvidenceIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	rows, err := r.db.Query(fmt.Sprintf(`
		SELECT id, scan_id, repository_id, issue_id, source_type, source_url,
			title, content, author, engagement, extracted_problem,
			classification, confidence, created_at
		FROM evidence WHERE id IN (%s) ORDER BY id`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var evidence []models.Evidence
	for rows.Next() {
		var e models.Evidence
		var repoID, issueID *int64
		if err := rows.Scan(&e.ID, &e.ScanID, &repoID, &issueID,
			&e.SourceType, &e.SourceURL, &e.Title, &e.Content, &e.Author,
			&e.Engagement, &e.Problem, &e.Classification, &e.Confidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.RepositoryID = repoID
		e.IssueID = issueID
		evidence = append(evidence, e)
	}
	if evidence == nil {
		evidence = []models.Evidence{}
	}
	return evidence, rows.Err()
}