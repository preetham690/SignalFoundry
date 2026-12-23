// Package research implements the real GitHub research pipeline runner.
package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/models"
)

// clusterData is the internal representation used during clustering.
type clusterData struct {
	evidenceIDs    []int64
	repoIDs        map[int64]bool
	terms          map[string]int
	classification string
	avgConfidence  float64
}

// clusterProblems groups evidence records into problem clusters.
func (r *Runner) clusterProblems(ctx context.Context, rc *jobs.RunContext, scan *models.Scan) error {
	r.updateProgress(rc, "clustering problems", stageClusteringProblems, "", 0, 0, 0, 0, "")

	type evidenceRow struct {
		ID             int64
		RepositoryID   *int64
		Title          string
		Content        string
		Problem        string
		Classification string
		Confidence     float64
		Engagement     int
	}
	var evidence []evidenceRow
	rows, err := r.db.Query(`
		SELECT id, repository_id, title, content, extracted_problem, classification, confidence, engagement
		FROM evidence WHERE scan_id=?`, scan.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var er evidenceRow
		if err := rows.Scan(&er.ID, &er.RepositoryID, &er.Title, &er.Content,
			&er.Problem, &er.Classification, &er.Confidence, &er.Engagement); err != nil {
			return err
		}
		evidence = append(evidence, er)
	}

	if len(evidence) == 0 {
		r.log.Info("no evidence to cluster", "scan", scan.ID)
		r.updateProgress(rc, "no evidence to cluster", stageClusteringProblems, "", 0, 0, 0, 0, "")
		return nil
	}

	termSets := make(map[int64]map[string]bool)
	for _, ev := range evidence {
		termSets[ev.ID] = tokenize(ev.Title + " " + ev.Problem)
	}

	const jaccardThreshold = 0.25
	const crossClassificationThreshold = 0.15

	var clusters []*clusterData
	for _, ev := range evidence {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		evTerms := termSets[ev.ID]
		bestCluster := -1
		bestScore := 0.0

		for i, cluster := range clusters {
			// Convert cluster.terms (map[string]int) to map[string]bool for jaccard.
			clusterTerms := make(map[string]bool, len(cluster.terms))
			for t := range cluster.terms {
				clusterTerms[t] = true
			}
			sim := jaccard(evTerms, clusterTerms)
			if cluster.classification == ev.Classification {
				sim += 0.1
			}
			if sim > bestScore {
				bestScore = sim
				bestCluster = i
			}
		}

		accepted := false
		if bestCluster >= 0 {
			if bestScore >= jaccardThreshold {
				accepted = true
			} else if clusters[bestCluster].classification == ev.Classification && bestScore >= crossClassificationThreshold {
				accepted = true
			}
		}

		if accepted {
			cluster := clusters[bestCluster]
			cluster.evidenceIDs = append(cluster.evidenceIDs, ev.ID)
			if ev.RepositoryID != nil {
				cluster.repoIDs[*ev.RepositoryID] = true
			}
			for t := range evTerms {
				cluster.terms[t]++
			}
		} else {
			cluster := &clusterData{
				evidenceIDs:   []int64{ev.ID},
				repoIDs:       make(map[int64]bool),
				terms:         make(map[string]int),
				classification: ev.Classification,
				avgConfidence:  ev.Confidence,
			}
			if ev.RepositoryID != nil {
				cluster.repoIDs[*ev.RepositoryID] = true
			}
			for t := range evTerms {
				cluster.terms[t] = 1
			}
			clusters = append(clusters, cluster)
		}
	}

	for _, cluster := range clusters {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(cluster.evidenceIDs) < 1 {
			continue
		}

		topTermsList := topTerms(cluster.terms, 3)
		title := strings.Join(topTermsList, " + ")
		if title == "" {
			title = "Uncategorized problem"
		}
		title = title + " (" + cluster.classification + ")"

		desc := fmt.Sprintf("%d evidence items across %d repositories. Classification: %s.",
			len(cluster.evidenceIDs), len(cluster.repoIDs), cluster.classification)

		repoCount := len(cluster.repoIDs)
		avgConf := cluster.avgConfidence
		if repoCount > 1 {
			avgConf = avgConf*0.9 + 0.1
		}

		lim := "Deterministic clustering without embeddings; may split related issues or merge unrelated ones."
		if repoCount == 1 {
			lim += " Single-repo cluster: cross-project validation not available."
		}

		rawJSON := map[string]any{
			"evidence_ids":      cluster.evidenceIDs,
			"repository_ids":    cluster.repoIDs,
			"repo_count":        repoCount,
			"confidence":        avgConf,
			"terms":             topTerms(cluster.terms, 10),
			"known_limitations": lim,
			"classification":    cluster.classification,
		}
		rawJSONBytes, _ := json.Marshal(rawJSON)

		var clusterID int64
		err := r.db.QueryRow(`SELECT id FROM problem_clusters WHERE scan_id=? AND title=?`, scan.ID, title).Scan(&clusterID)
		if err == sql.ErrNoRows {
			res, insErr := r.db.Exec(`
				INSERT INTO problem_clusters (scan_id, title, description, evidence_count, raw_json)
				VALUES (?, ?, ?, ?, ?)`,
				scan.ID, title, desc, len(cluster.evidenceIDs), string(rawJSONBytes))
			if insErr != nil {
				return insErr
			}
			clusterID, _ = res.LastInsertId()
		} else if err == nil {
			_, _ = r.db.Exec(`
				UPDATE problem_clusters SET description=?, evidence_count=?, raw_json=?, updated_at=datetime('now') WHERE id=?`,
				desc, len(cluster.evidenceIDs), string(rawJSONBytes), clusterID)
		} else {
			return err
		}

		r.log.Info("cluster persisted", "scan", scan.ID, "cluster", clusterID, "title", title, "evidence", len(cluster.evidenceIDs), "repos", repoCount)
	}

	r.updateProgress(rc, "problems clustered", stageClusteringProblems, "", 0, 0, 0, len(evidence), "")
	r.log.Info("clustering done", "scan", scan.ID, "clusters", len(clusters))
	return nil
}

// tokenize normalizes text into a set of lowercase terms.
// Markdown formatting characters are stripped before tokenization.
func tokenize(text string) map[string]bool {
	text = strings.ToLower(text)
	// Strip markdown characters that pollute cluster titles.
	for _, ch := range []string{"**", "`", "[", "]", "#"} {
		text = strings.ReplaceAll(text, ch, " ")
	}
	stopwords := map[string]bool{
		"the": true, "a": true, "an": true, "is": true, "are": true, "was": true, "were": true,
		"be": true, "been": true, "being": true, "have": true, "has": true, "had": true,
		"do": true, "does": true, "did": true, "would": true, "should": true, "could": true,
		"can": true, "will": true, "just": true, "that": true, "this": true, "these": true,
		"those": true, "it": true, "its": true, "as": true, "at": true, "by": true, "for": true,
		"with": true, "about": true, "between": true, "into": true, "through": true, "during": true,
		"before": true, "after": true, "above": true, "below": true, "to": true, "from": true,
		"up": true, "down": true, "in": true, "out": true, "on": true, "off": true, "over": true,
		"under": true, "again": true, "further": true, "then": true, "once": true, "here": true,
		"there": true, "when": true, "where": true, "why": true, "how": true, "all": true,
		"any": true, "both": true, "each": true, "few": true, "more": true, "most": true,
		"some": true, "such": true, "no": true, "nor": true, "not": true, "only": true,
		"own": true, "same": true, "so": true, "than": true, "too": true, "very": true,
		"if": true, "or": true, "and": true, "but": true, "while": true, "because": true,
		"until": true, "unless": true, "although": true,
	}
	var terms map[string]bool
	for _, word := range strings.Fields(text) {
		word = strings.Trim(word, ".,!?:;\"'()[]{}<>")
		if len(word) < 3 {
			continue
		}
		if stopwords[word] {
			continue
		}
		if terms == nil {
			terms = make(map[string]bool)
		}
		terms[word] = true
	}
	if terms == nil {
		terms = make(map[string]bool)
	}
	return terms
}

// jaccard computes Jaccard similarity between two term sets.
func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	intersection := 0
	for t := range a {
		if b[t] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// topTerms returns the top n most frequent terms.
func topTerms(terms map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	var sorted []kv
	for k, v := range terms {
		sorted = append(sorted, kv{k, v})
	}
	for i := 0; i < n && i < len(sorted); i++ {
		maxIdx := i
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].v > sorted[maxIdx].v {
				maxIdx = j
			}
		}
		sorted[i], sorted[maxIdx] = sorted[maxIdx], sorted[i]
	}
	out := make([]string, 0, n)
	for i := 0; i < n && i < len(sorted); i++ {
		out = append(out, sorted[i].k)
	}
	return out
}