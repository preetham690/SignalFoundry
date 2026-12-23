package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"signalfoundry/backend/internal/models"
)

// handleListOpportunities returns opportunity cards with filters.
//
// Query params: status, min_score, scan_id, target_user (substring).
func (a *API) handleListOpportunities(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	where := []string{"1=1"}
	var args []any

	if v := strings.TrimSpace(q.Get("status")); v != "" {
		if !validOpportunityStatus(v) {
			writeError(w, validationError("invalid status filter %q", v))
			return
		}
		where = append(where, "o.status = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("min_score")); v != "" {
		if n, ok := parsePositive(v, -1); ok {
			where = append(where, "o.score_total >= ?")
			args = append(args, n)
		} else {
			writeError(w, validationError("min_score must be a positive integer"))
			return
		}
	}
	if v := strings.TrimSpace(q.Get("scan_id")); v != "" {
		if n, ok := parsePositive(v, -1); ok {
			where = append(where, `EXISTS (SELECT 1 FROM opportunity_scan os WHERE os.opportunity_id = o.id AND os.scan_id = ?)`)
			args = append(args, n)
		} else {
			writeError(w, validationError("scan_id must be a positive integer"))
			return
		}
	}
	if v := strings.TrimSpace(q.Get("target_user")); v != "" {
		where = append(where, "o.target_users LIKE ?")
		args = append(args, "%"+v+"%")
	}
	whereSQL := strings.Join(where, " AND ")

	page, limit := pageParams(r)
	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM opportunities o WHERE "+whereSQL, args...).Scan(&total); err != nil {
		writeError(w, internalError("count opportunities: %v", err))
		return
	}

	rows, err := a.db.Query(`
		SELECT o.id, o.title, o.problem_statement, o.target_users, o.problem_frequency,
			o.current_workarounds, o.existing_solutions, o.identified_gap, o.proposed_product,
			o.differentiation, o.open_source_foundation, o.evidence_ids, o.risks, o.assumptions,
			o.confidence, o.score_total, o.status, o.notes, o.created_at, o.updated_at,
			(SELECT COUNT(*) FROM opportunity_evidence oe WHERE oe.opportunity_id = o.id),
			(SELECT GROUP_CONCAT(os.scan_id) FROM opportunity_scan os WHERE os.opportunity_id = o.id)
		FROM opportunities o
		WHERE `+whereSQL+`
		ORDER BY o.score_total DESC, o.id DESC
		LIMIT ? OFFSET ?`,
		append(args, limit, offset(page, limit))...)
	if err != nil {
		writeError(w, internalError("query opportunities: %v", err))
		return
	}
	defer rows.Close()

	items, err := opportunityRows(rows)
	if err != nil {
		writeError(w, internalError("query opportunities: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, &Meta{Page: page, Limit: limit, Total: total})
}

// handleGetOpportunity returns one opportunity with scores, notes and scan links.
func (a *API) handleGetOpportunity(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	opps, err := a.getOpportunities(id)
	if err != nil {
		writeError(w, err)
		return
	}
	opp := opps[0]
	if err := a.fillOpportunityExtras(&opp); err != nil {
		writeError(w, internalError("load opportunity details: %v", err))
		return
	}

	var notes []models.OpportunityNote
	nrows, err := a.db.Query(`SELECT id, opportunity_id, body, created_at FROM opportunity_notes WHERE opportunity_id=? ORDER BY id`, id)
	if err != nil {
		writeError(w, internalError("load notes: %v", err))
		return
	}
	defer nrows.Close()
	for nrows.Next() {
		var n models.OpportunityNote
		if err := nrows.Scan(&n.ID, &n.OpportunityID, &n.Body, &n.CreatedAt); err != nil {
			writeError(w, internalError("load notes: %v", err))
			return
		}
		notes = append(notes, n)
	}
	if notes == nil {
		notes = []models.OpportunityNote{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"opportunity": opp, "notes": notes}, nil)
}

// handlePatchOpportunity updates status, notes and/or manual score adjustments.
type patchOpportunityRequest struct {
	Status *models.OpportunityStatus `json:"status,omitempty"`
	Notes  *string                   `json:"notes,omitempty"`
	Scores []manualScoreAdjustment   `json:"scores,omitempty"`
}

type manualScoreAdjustment struct {
	Dimension   models.ScoreDimension `json:"dimension"`
	Score       int                   `json:"score"`
	Explanation string                `json:"explanation,omitempty"`
}

func (a *API) handlePatchOpportunity(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	var req patchOpportunityRequest
	if err := decodeBody(w, r, &req, 16<<10); err != nil {
		writeError(w, err)
		return
	}
	changed, verr := a.applyPatch(id, req)
	if verr != nil {
		writeError(w, verr)
		return
	}
	if !changed {
		writeError(w, validationError("request contains no updatable fields"))
		return
	}
	opps, err := a.getOpportunities(id)
	if err != nil {
		writeError(w, err)
		return
	}
	opp := opps[0]
	_ = a.fillOpportunityExtras(&opp)
	writeJSON(w, http.StatusOK, opp, nil)
}

// applyPatch validates and persists an opportunity update.
func (a *API) applyPatch(id int64, req patchOpportunityRequest) (bool, error) {
	changed := false
	if req.Status != nil {
		if !validOpportunityStatus(string(*req.Status)) {
			return changed, validationError("invalid status %q", *req.Status)
		}
		if _, err := a.db.Exec(`UPDATE opportunities SET status=?, updated_at=datetime('now') WHERE id=?`, string(*req.Status), id); err != nil {
			return changed, internalError("update status: %v", err)
		}
		changed = true
	}
	if req.Notes != nil {
		if len(*req.Notes) > 4000 {
			return changed, validationError("notes must be at most 4000 characters")
		}
		if _, err := a.db.Exec(`UPDATE opportunities SET notes=?, updated_at=datetime('now') WHERE id=?`, *req.Notes, id); err != nil {
			return changed, internalError("update notes: %v", err)
		}
		changed = true
	}
	if len(req.Scores) > 0 {
		if err := a.applyManualScores(id, req.Scores); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// applyManualScores upserts manual dimension scores and recomputes the total.
func (a *API) applyManualScores(id int64, adj []manualScoreAdjustment) error {
	for _, s := range adj {
		max := models.DimensionMax[s.Dimension]
		if max == 0 {
			return validationError("unknown score dimension %q", s.Dimension)
		}
		if s.Score < 0 || s.Score > max {
			return validationError("dimension %q score must be between 0 and %d", s.Dimension, max)
		}
		if _, err := a.db.Exec(`
			INSERT INTO opportunity_scores (opportunity_id, dimension, score, explanation, is_manual, updated_at)
			VALUES (?, ?, ?, ?, 1, datetime('now'))
			ON CONFLICT (opportunity_id, dimension)
			DO UPDATE SET score=excluded.score, explanation=excluded.explanation,
				is_manual=1, updated_at=datetime('now')`,
			id, string(s.Dimension), s.Score, s.Explanation); err != nil {
			return internalError("save manual score: %v", err)
		}
	}
	var total int
	if err := a.db.QueryRow(`
		SELECT COALESCE(SUM(score),0) FROM opportunity_scores WHERE opportunity_id=?`, id).Scan(&total); err != nil {
		return internalError("recompute score total: %v", err)
	}
	if _, err := a.db.Exec(`UPDATE opportunities SET score_total=? WHERE id=?`, total, id); err != nil {
		return internalError("recompute score total: %v", err)
	}
	return nil
}

// handleAddNote appends a private note.
func (a *API) handleAddNote(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := decodeBody(w, r, &req, 16<<10); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Body) == "" {
		writeError(w, validationError("note body is required"))
		return
	}
	if len(req.Body) > 4000 {
		writeError(w, validationError("note body must be at most 4000 characters"))
		return
	}
	res, err := a.db.Exec(`INSERT INTO opportunity_notes (opportunity_id, body) VALUES (?, ?)`, id, strings.TrimSpace(req.Body))
	if err != nil {
		writeError(w, internalError("save note: %v", err))
		return
	}
	noteID, err := res.LastInsertId()
	if err != nil {
		writeError(w, internalError("note id: %v", err))
		return
	}
	var note models.OpportunityNote
	if err := a.db.QueryRow(`SELECT id, opportunity_id, body, created_at FROM opportunity_notes WHERE id=?`, noteID).
		Scan(&note.ID, &note.OpportunityID, &note.Body, &note.CreatedAt); err != nil {
		writeError(w, internalError("load note: %v", err))
		return
	}
	_, _ = a.db.Exec(`UPDATE opportunities SET updated_at=datetime('now') WHERE id=?`, id)
	writeJSON(w, http.StatusCreated, note, nil)
}

// handleOpportunityEvidence lists supporting evidence for an opportunity.
func (a *API) handleOpportunityEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	if _, err := a.getOpportunities(id); err != nil {
		writeError(w, err)
		return
	}
	rows, err := a.db.Query(`
		SELECT e.id, e.scan_id, e.repository_id, e.issue_id, e.source_type, e.source_url,
			e.title, e.content, e.author, e.engagement, e.extracted_problem,
			e.classification, e.confidence, e.created_at,
			COALESCE((SELECT rr.full_name FROM repositories rr WHERE rr.id = e.repository_id), ''),
			COALESCE((SELECT ii.number FROM issues ii WHERE ii.id = e.issue_id), 0)
		FROM opportunity_evidence oe
		JOIN evidence e ON e.id = oe.evidence_id
		WHERE oe.opportunity_id = ?
		ORDER BY e.id`, id)
	if err != nil {
		writeError(w, internalError("query evidence: %v", err))
		return
	}
	defer rows.Close()
	items, err := evidenceRows(rows)
	if err != nil {
		writeError(w, internalError("query evidence: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, items, nil)
}

func validOpportunityStatus(s string) bool {
	switch s {
	case "new", "investigating", "shortlisted", "rejected", "validated", "building":
		return true
	}
	return false
}

// opportunityRows decodes list rows (opportunity + evidence count + scan ids).
func opportunityRows(rows *sql.Rows) ([]models.Opportunity, error) {
	var out []models.Opportunity
	for rows.Next() {
		var o models.Opportunity
		var (
			targetUsers   string
			workarounds   string
			existing      string
			osFoundation  string
			evidenceIDs   string
			risks         string
			assumptions   string
			scanIDsCSV    string
			status        string
			evidenceCount int
		)
		err := rows.Scan(&o.ID, &o.Title, &o.Problem, &targetUsers, &o.Frequency,
			&workarounds, &existing, &o.Gap, &o.Product, &o.Differentiation,
			&osFoundation, &evidenceIDs, &risks, &assumptions,
			&o.Confidence, &o.ScoreTotal, &status, &o.Notes, &o.CreatedAt, &o.UpdatedAt,
			&evidenceCount, &scanIDsCSV)
		if err != nil {
			return nil, err
		}
		o.Status = models.OpportunityStatus(status)
		o.Band = models.OpportunityBand(o.ScoreTotal)
		o.EvidenceCount = evidenceCount
		unmarshalJSONInto(&targetUsers, &o.TargetUsers)
		unmarshalJSONInto(&workarounds, &o.Workarounds)
		unmarshalJSONInto(&existing, &o.Existing)
		unmarshalJSONInto(&osFoundation, &o.OSFoundation)
		unmarshalJSONInto(&evidenceIDs, &o.EvidenceIDs)
		unmarshalJSONInto(&risks, &o.Risks)
		unmarshalJSONInto(&assumptions, &o.Assumptions)
		if scanIDsCSV != "" {
			for _, p := range strings.Split(scanIDsCSV, ",") {
				var v int64
				if _, err := fmt.Sscanf(p, "%d", &v); err == nil {
					o.ScanIDs = append(o.ScanIDs, v)
				}
			}
		}
		if o.ScanIDs == nil {
			o.ScanIDs = []int64{}
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []models.Opportunity{}
	}
	return out, nil
}

// getOpportunities loads a single opportunity by ID.
func (a *API) getOpportunities(id int64) ([]models.Opportunity, error) {
	rows, err := a.db.Query(`
		SELECT o.id, o.title, o.problem_statement, o.target_users, o.problem_frequency,
			o.current_workarounds, o.existing_solutions, o.identified_gap, o.proposed_product,
			o.differentiation, o.open_source_foundation, o.evidence_ids, o.risks, o.assumptions,
			o.confidence, o.score_total, o.status, o.notes, o.created_at, o.updated_at,
			(SELECT COUNT(*) FROM opportunity_evidence oe WHERE oe.opportunity_id = o.id),
			(SELECT GROUP_CONCAT(os.scan_id) FROM opportunity_scan os WHERE os.opportunity_id = o.id)
		FROM opportunities o WHERE o.id = ?`, id)
	if err != nil {
		return nil, internalError("query opportunity: %v", err)
	}
	defer rows.Close()
	items, err := opportunityRows(rows)
	if err != nil {
		return nil, internalError("query opportunity: %v", err)
	}
	if len(items) == 0 {
		return nil, notFound("opportunity %d not found", id)
	}
	return items, nil
}

// fillOpportunityExtras loads per-dimension scores and evidence independence
// metrics for an opportunity.
func (a *API) fillOpportunityExtras(o *models.Opportunity) error {
	// Load per-dimension scores.
	rows, err := a.db.Query(`
		SELECT dimension, score, explanation, is_manual
		FROM opportunity_scores WHERE opportunity_id=?
		ORDER BY CASE dimension
			WHEN 'evidence_strength' THEN 1
			WHEN 'problem_severity' THEN 2
			WHEN 'frequency_recurrence' THEN 3
			WHEN 'differentiation' THEN 4
			WHEN 'feasibility' THEN 5
			ELSE 6 END`, o.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	o.Scores = []models.OpportunityScore{}
	for rows.Next() {
		var s models.OpportunityScore
		var dim string
		if err := rows.Scan(&dim, &s.Score, &s.Explanation, &s.IsManual); err != nil {
			return err
		}
		s.Dimension = models.ScoreDimension(dim)
		o.Scores = append(o.Scores, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	// Compute evidence independence metrics.
	if err := a.fillEvidenceIndependence(o); err != nil {
		return err
	}
	return nil
}

// fillEvidenceIndependence computes and populates the EvidenceIndependence
// metrics for an opportunity by aggregating over its linked evidence records.
func (a *API) fillEvidenceIndependence(o *models.Opportunity) error {
	// Count distinct issues, repositories, and authors.
	var issueCount, repoCount, authorCount int
	err := a.db.QueryRow(`
		SELECT
			COUNT(DISTINCT e.issue_id),
			COUNT(DISTINCT e.repository_id),
			COUNT(DISTINCT e.author)
		FROM opportunity_evidence oe
		JOIN evidence e ON e.id = oe.evidence_id
		WHERE oe.opportunity_id = ?`, o.ID).Scan(&issueCount, &repoCount, &authorCount)
	if err != nil {
		return err
	}

	// Get evidence date range.
	var latestAt, oldestAt string
	err = a.db.QueryRow(`
		SELECT
			COALESCE(MAX(e.source_created_at), ''),
			COALESCE(MIN(e.source_created_at), '')
		FROM opportunity_evidence oe
		JOIN evidence e ON e.id = oe.evidence_id
		WHERE oe.opportunity_id = ?`, o.ID).Scan(&latestAt, &oldestAt)
	if err != nil {
		return err
	}

	// Independent repository count: use distinct repository IDs.
	// Multiple issues from the same repo count as 1 independent repo.
	independentRepoCount := repoCount

	o.EvidenceIndependence = models.EvidenceIndependence{
		SupportingIssueCount:           issueCount,
		SupportingRepositoryCount:      repoCount,
		SupportingAuthorCount:          authorCount,
		IndependentRepositoryCount:     independentRepoCount,
		LatestEvidenceAt:               latestAt,
		OldestEvidenceAt:               oldestAt,
		SignalLabel: models.DetermineSignalLabel(repoCount, issueCount),
	}
	return nil
}

// unmarshalJSONInto decodes a JSON array column into the target slice.
func unmarshalJSONInto(src *string, dst any) {
	raw := *src
	if raw == "" {
		return
	}
	_ = json.Unmarshal([]byte(raw), dst)
}
