// Package research implements the real GitHub research pipeline runner.
package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/models"
)

// generateOpportunities creates opportunity records from problem clusters.
func (r *Runner) generateOpportunities(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	r.updateProgress(rc, "generating opportunities", stageGeneratingOpportunities, "", 0, 0, 0, 0, "")

	clusters, err := r.loadClustersForOpportunities(scan.ID)
	if err != nil {
		return err
	}

	// Load existing opportunity IDs for this scan (to avoid duplicates on rerun).
	existingOppIDs := make(map[int64]bool)
	rows, _ := r.db.Query(`SELECT opportunity_id FROM opportunity_scan WHERE scan_id=?`, scan.ID)
	if rows != nil {
		for rows.Next() {
			var oppID int64
			if err := rows.Scan(&oppID); err == nil {
				existingOppIDs[oppID] = true
			}
		}
		_ = rows.Close()
	}

	created := 0
	for _, cluster := range clusters {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Only generate opportunities for clusters with sufficient evidence.
		if len(cluster.EvidenceIDs) < 2 {
			continue
		}

		// Check if an opportunity already exists for this cluster.
		var oppID int64
		err := r.db.QueryRow(`SELECT id FROM opportunities WHERE cluster_id=?`, cluster.ID).Scan(&oppID)
		if err == nil && existingOppIDs[oppID] {
			created++
			continue
		}

		// Build the opportunity from cluster data.
		opp := r.buildOpportunity(cluster, scan)

		jsonField := func(v any) string {
			b, _ := json.Marshal(v)
			return string(b)
		}
		targetUsers := jsonField(opp.TargetUsers)
		workarounds := jsonField(opp.Workarounds)
		existing := jsonField(opp.Existing)
		osFoundation := jsonField(opp.OSFoundation)
		evidenceIDs := jsonField(opp.EvidenceIDs)
		risks := jsonField(opp.Risks)
		assumptions := jsonField(opp.Assumptions)

		var newOppID int64
		if err == nil {
			_, err = r.db.Exec(`
				UPDATE opportunities SET title=?, problem_statement=?, target_users=?, problem_frequency=?,
					current_workarounds=?, existing_solutions=?, identified_gap=?, proposed_product=?,
					differentiation=?, open_source_foundation=?, evidence_ids=?, risks=?, assumptions=?,
					confidence=?, score_total=?, cluster_id=?, updated_at=datetime('now') WHERE id=?`,
				opp.Title, opp.Problem, targetUsers, opp.Frequency,
				workarounds, existing, opp.Gap, opp.Product,
				opp.Differentiation, osFoundation, evidenceIDs, risks, assumptions,
				opp.Confidence, opp.ScoreTotal, cluster.ID, oppID)
			if err != nil {
				r.log.Warn("update opportunity failed", "cluster", cluster.ID, "error", err)
				continue
			}
			newOppID = oppID
		} else {
			res, insErr := r.db.Exec(`
				INSERT INTO opportunities (title, problem_statement, target_users, problem_frequency,
					current_workarounds, existing_solutions, identified_gap, proposed_product,
					differentiation, open_source_foundation, evidence_ids, risks, assumptions,
					confidence, score_total, status, cluster_id)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'new', ?)`,
				opp.Title, opp.Problem, targetUsers, opp.Frequency,
				workarounds, existing, opp.Gap, opp.Product,
				opp.Differentiation, osFoundation, evidenceIDs, risks, assumptions,
				opp.Confidence, opp.ScoreTotal, cluster.ID)
			if insErr != nil {
				r.log.Warn("insert opportunity failed", "cluster", cluster.ID, "error", insErr)
				continue
			}
			newOppID, _ = res.LastInsertId()
		}

		_, _ = r.db.Exec(`
			INSERT INTO opportunity_scan (opportunity_id, scan_id) VALUES (?, ?)
			ON CONFLICT(opportunity_id, scan_id) DO NOTHING`, newOppID, scan.ID)

		for _, evID := range cluster.EvidenceIDs {
			_, _ = r.db.Exec(`
				INSERT INTO opportunity_evidence (opportunity_id, evidence_id) VALUES (?, ?)
				ON CONFLICT(opportunity_id, evidence_id) DO NOTHING`, newOppID, evID)
		}

		for _, s := range opp.Scores {
			_, _ = r.db.Exec(`
				INSERT INTO opportunity_scores (opportunity_id, dimension, score, explanation, is_manual)
				VALUES (?, ?, ?, ?, 0)
				ON CONFLICT(opportunity_id, dimension) DO UPDATE SET
					score=excluded.score, explanation=excluded.explanation, updated_at=datetime('now')`,
				newOppID, string(s.Dimension), s.Score, s.Explanation)
		}

		created++
		r.log.Info("opportunity generated", "scan", scan.ID, "opportunity", newOppID, "cluster", cluster.ID, "title", opp.Title)
	}

	r.updateProgress(rc, "opportunities generated", stageGeneratingOpportunities, "", 0, 0, 0, 0, "")
	r.log.Info("opportunity generation done", "scan", scan.ID, "created", created)
	return nil
}

// opportunityDraft is the internal representation of an opportunity being generated.
type opportunityDraft struct {
	Title            string
	Problem          string
	TargetUsers      []string
	Frequency        string
	Workarounds      []string
	Existing         []string
	Gap              string
	Product          string
	Differentiation  string
	OSFoundation     []string
	EvidenceIDs      []int64
	Risks            []string
	Assumptions      []string
	Confidence       float64
	ScoreTotal       int
	Scores           []models.OpportunityScore
}

// clusterForOpportunity is the cluster data needed for opportunity generation.
type clusterForOpportunity struct {
	ID             int64
	Title          string
	Description    string
	EvidenceIDs    []int64
	RepoCount      int
	RepoNames      []string
	Classification string
	SampleProblems []string
}

// buildOpportunity creates an opportunity from a cluster using deterministic logic.
// Distinguishes observed facts from hypotheses explicitly.
func (r *Runner) buildOpportunity(cluster clusterForOpportunity, scan *models.Scan) *opportunityDraft {
	evidenceCount := len(cluster.EvidenceIDs)
	repoCount := cluster.RepoCount

	title := cluster.Title
	if len(title) > 100 {
		title = title[:100]
	}

	// Determine the evidence signal label (provenance, not market validation).
	signalLabel := models.DetermineSignalLabel(repoCount, evidenceCount)

	problem := fmt.Sprintf("%s Observed in %d GitHub issue(s) across %d repository/repositories. Evidence provenance: %s. ",
		cluster.Description, evidenceCount, repoCount, signalLabel)
	if len(cluster.SampleProblems) > 0 {
		problem += "Key patterns: " + strings.Join(cluster.SampleProblems[:min(3, len(cluster.SampleProblems))], "; ") + "."
	}

	var targetUsers []string
	switch cluster.Classification {
	case "bug_report", "reliability_problem":
		targetUsers = []string{"Developers using this technology in production", "SREs / Platform engineers"}
	case "performance_problem":
		targetUsers = []string{"Performance-sensitive applications", "High-throughput system operators"}
	case "feature_request":
		targetUsers = []string{"Developers seeking this capability", "Teams building on this stack"}
	case "developer_experience_problem":
		targetUsers = []string{"New developers onboarding to this stack", "Engineering teams valuing DX"}
	case "operational_complexity":
		targetUsers = []string{"DevOps / SRE teams", "Platform engineers managing deployments"}
	case "integration_limitation":
		targetUsers = []string{"Developers integrating multiple systems", "API consumers"}
	case "documentation_problem":
		targetUsers = []string{"Developers new to this technology", "Technical writers"}
	case "security_concern":
		targetUsers = []string{"Security-conscious teams", "Compliance-focused organizations"}
	default:
		targetUsers = []string{"Developers and technical teams"}
	}

	frequency := fmt.Sprintf("%d issue reports detected", evidenceCount)
	if repoCount > 1 {
		frequency += fmt.Sprintf(" across %d repositories", repoCount)
	}

	workarounds := []string{"No documented workarounds found in collected evidence"}
	if evidenceCount > 3 {
		workarounds = []string{"Users report ad-hoc workarounds in issue comments", "Some users fork/patch the source"}
	}

	existing := []string{"The identified open-source projects address parts of this problem"}

	gap := fmt.Sprintf("No existing solution fully addresses this combined problem set. The gap is in %s.", cluster.Classification)

	product := fmt.Sprintf("A focused tool that addresses: %s", title)
	if repoCount > 1 {
		product += fmt.Sprintf(" by integrating capabilities observed across %d independent projects.", repoCount)
	}

	differentiation := "Differentiation not established (no competitor analysis performed). The opportunity is defined by the gap in current open-source solutions, not by claimed uniqueness."

	osFoundation := cluster.RepoNames

	risks := []string{
		"GitHub issue volume does not prove willingness to pay or market demand (evidence provenance signal only, not market validation)",
		"No competitor research performed — uniqueness not established",
		"Cluster may conflate distinct problems (deterministic clustering limitation)",
	}
	if repoCount == 1 {
		risks = append(risks, fmt.Sprintf("Single-repo cluster: evidence is limited to one project (%s). Cross-project validation not available.", signalLabel))
	} else {
		risks = append(risks, fmt.Sprintf("Multi-repository signal (%d repos): evidence spans multiple projects but may share common ownership or user base.", repoCount))
	}

	assumptions := []string{
		"Assumes GitHub issue reporters represent the target user segment",
		"Assumes the observed problem frequency will persist",
		"Assumes the identified gap is not already solved by an existing commercial product",
	}

	confidence := 0.3
	if evidenceCount >= 5 {
		confidence = 0.5
	}
	if repoCount >= 2 {
		confidence += 0.15
	}
	if repoCount >= 3 {
		confidence += 0.1
	}
	if confidence > 0.85 {
		confidence = 0.85
	}

	scores := []models.OpportunityScore{
		{
			Dimension:   models.ScEvidenceStrength,
			Score:       min(25, evidenceCount*3),
			Explanation: fmt.Sprintf("%d evidence records support this opportunity.", evidenceCount),
		},
		{
			Dimension:   models.ScProblemSeverity,
			Score:       severityScore(cluster.Classification),
			Explanation: "Based on classification severity weighting.",
		},
		{
			Dimension:   models.ScFrequency,
			Score:       min(20, evidenceCount*2),
			Explanation: fmt.Sprintf("%d independent reports detected.", evidenceCount),
		},
		{
			Dimension:   models.ScDifferentiation,
			Score:       5,
			Explanation: "Low differentiation score: no competitor research performed.",
		},
		{
			Dimension:   models.ScFeasibility,
			Score:       8,
			Explanation: "Feasibility estimate based on open-source foundations identified.",
		},
	}
	scoreTotal := 0
	for _, s := range scores {
		scoreTotal += s.Score
	}

	return &opportunityDraft{
		Title:           title,
		Problem:         problem,
		TargetUsers:     targetUsers,
		Frequency:       frequency,
		Workarounds:     workarounds,
		Existing:        existing,
		Gap:             gap,
		Product:         product,
		Differentiation: differentiation,
		OSFoundation:    osFoundation,
		EvidenceIDs:     cluster.EvidenceIDs,
		Risks:           risks,
		Assumptions:     assumptions,
		Confidence:      confidence,
		ScoreTotal:      scoreTotal,
		Scores:          scores,
	}
}

// loadClustersForOpportunities loads clusters with full membership for opportunity generation.
func (r *Runner) loadClustersForOpportunities(scanID int64) ([]clusterForOpportunity, error) {
	clusters, err := r.loadClusters(scanID)
	if err != nil {
		return nil, err
	}

	var result []clusterForOpportunity
	for _, cr := range clusters {
		co := clusterForOpportunity{
			ID:             cr.ID,
			Title:          cr.Title,
			Description:    cr.Description,
			RepoCount:      cr.RepoCount,
			SampleProblems: cr.SampleProblems,
		}

		// Load evidence IDs and classification from raw_json.
		var rawJSON string
		_ = r.db.QueryRow(`SELECT raw_json FROM problem_clusters WHERE id=?`, cr.ID).Scan(&rawJSON)
		var raw struct {
			EvidenceIDs    []int64 `json:"evidence_ids"`
			Classification string   `json:"classification"`
		}
		_ = json.Unmarshal([]byte(rawJSON), &raw)
		co.EvidenceIDs = raw.EvidenceIDs
		co.Classification = raw.Classification

		// Load repo names.
		if len(co.EvidenceIDs) > 0 {
			nameRows, _ := r.db.Query(`
				SELECT DISTINCT rr.full_name FROM evidence e
				JOIN repositories rr ON rr.id = e.repository_id
				WHERE e.scan_id=? AND e.extracted_problem != ''
				ORDER BY rr.full_name`, scanID)
			if nameRows != nil {
				for nameRows.Next() {
					var name string
					_ = nameRows.Scan(&name)
					co.RepoNames = append(co.RepoNames, name)
				}
				_ = nameRows.Close()
			}
		}

		result = append(result, co)
	}
	return result, nil
}

// severityScore maps a classification to a severity score (0-20).
func severityScore(classification string) int {
	switch classification {
	case "security_concern":
		return 18
	case "reliability_problem":
		return 16
	case "performance_problem":
		return 14
	case "operational_complexity":
		return 12
	case "integration_limitation":
		return 10
	case "bug_report":
		return 10
	case "developer_experience_problem":
		return 8
	case "documentation_problem":
		return 6
	case "feature_request":
		return 8
	default:
		return 5
	}
}