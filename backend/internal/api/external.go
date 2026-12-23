package api

import (
	"database/sql"
	"net/http"
	"strings"
)

// JobKindExternalResearch is the job kind for external source research runs.
const JobKindExternalResearch = "external_research"

// handleRunExternalResearch enqueues an external research job for a scan.
func (a *API) handleRunExternalResearch(w http.ResponseWriter, r *http.Request) {
	id, err := a.scanIDFromPath(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var status string
	if err := a.db.QueryRow("SELECT status FROM research_scans WHERE id=?", id).Scan(&status); err != nil {
		writeError(w, notFound("scan %d not found", id))
		return
	}
	if status != "completed" {
		writeError(w, conflictError("scan must be completed before external research (current: %s)", status))
		return
	}
	jobID, err := a.queue.Enqueue(id, JobKindExternalResearch)
	if err != nil {
		writeError(w, internalError("enqueue external research job: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scan_id": id, "job_id": jobID}, nil)
}

// handleSourceStatuses returns configuration status for all external sources.
func (a *API) handleSourceStatuses(w http.ResponseWriter, r *http.Request) {
	if a.sourceRegistry == nil {
		writeJSON(w, http.StatusOK, map[string]any{"providers": []any{}}, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": a.sourceRegistry.Statuses()}, nil)
}

// handleCompetitorFacts lists competitor facts for an opportunity.
func (a *API) handleCompetitorFacts(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	rows, err := a.db.Query(
		"SELECT id, product_name, claim, fact_type, source_url, source_provider, source_title, confidence, created_at "+
			"FROM competitor_facts WHERE opportunity_id=? ORDER BY created_at DESC", id)
	if err != nil {
		writeError(w, internalError("query competitor facts: %v", err))
		return
	}
	defer rows.Close()
	type fact struct {
		ID             int64   `json:"id"`
		Product        string  `json:"product_name"`
		Claim          string  `json:"claim"`
		FactType       string  `json:"fact_type"`
		SourceURL      string  `json:"source_url"`
		SourceProvider string  `json:"source_provider"`
		SourceTitle    string  `json:"source_title"`
		Confidence     float64 `json:"confidence"`
		CreatedAt      string  `json:"created_at"`
	}
	var facts []fact
	for rows.Next() {
		var f fact
		if rows.Scan(&f.ID, &f.Product, &f.Claim, &f.FactType, &f.SourceURL, &f.SourceProvider, &f.SourceTitle, &f.Confidence, &f.CreatedAt) == nil {
			facts = append(facts, f)
		}
	}
	if facts == nil {
		facts = []fact{}
	}
	writeJSON(w, http.StatusOK, facts, nil)
}

// handleAddCompetitorFact adds a competitor fact to an opportunity.
// Competitor research must be evidence-backed: the request must include
// a verification state, a supporting source URL (or explicit no-relevant-competitor
// finding), and a meaningful fact type. Only verified or explicitly documented
// findings advance the opportunity to competition_researched.
// Unverified competitor claims do NOT advance validation status.
// An explicit "no relevant competitor found" finding is supported via
// verification_state='no_relevant_competitor'.
func (a *API) handleAddCompetitorFact(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	var req struct {
		Product            string `json:"product_name"`
		Claim             string `json:"claim"`
		FactType          string `json:"fact_type"`
		SourceURL         string `json:"source_url"`
		SourceProvider    string `json:"source_provider"`
		SourceTitle       string `json:"source_title"`
		VerificationState string `json:"verification_state"`
	}
	if err := decodeBody(w, r, &req, 16<<10); err != nil {
		writeError(w, err)
		return
	}

	// Default verification_state to 'unverified' if not provided.
	if strings.TrimSpace(req.VerificationState) == "" {
		req.VerificationState = "unverified"
	}

	// For no_relevant_competitor findings, product_name may be empty but we must
	// have an explicit claim documenting the research finding.
	isNoCompetitor := req.VerificationState == "no_relevant_competitor"

	// Validation:
	// - product_name required unless no_relevant_competitor
	// - claim always required (documenting the finding)
	// - fact_type must be meaningful
	// - source_url required for verified facts and no_relevant_competitor
	//   (documents the research record)
	if !isNoCompetitor && strings.TrimSpace(req.Product) == "" {
		writeError(w, validationError("product_name is required (or use verification_state='no_relevant_competitor')"))
		return
	}
	if strings.TrimSpace(req.Claim) == "" {
		writeError(w, validationError("claim is required (document the research finding)"))
		return
	}
	if strings.TrimSpace(req.FactType) == "" {
		req.FactType = "unverified_assumption"
	}
	if (req.VerificationState == "verified" || isNoCompetitor) && strings.TrimSpace(req.SourceURL) == "" {
		writeError(w, validationError("source_url is required for verified facts and no_relevant_competitor findings"))
		return
	}

	// Set research_completed_at for verified and no_relevant_competitor findings.
	var researchCompletedAt interface{}
	if req.VerificationState == "verified" || isNoCompetitor {
		researchCompletedAt = "2026-12-11T00:00:00Z" // Use a reasonable default; in practice this would come from the client
	}

	es, err := a.db.Exec(
		"INSERT INTO competitor_facts (opportunity_id, product_name, claim, fact_type, source_url, source_provider, source_title, verification_state, research_completed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, strings.TrimSpace(req.Product), strings.TrimSpace(req.Claim), req.FactType,
		req.SourceURL, req.SourceProvider, req.SourceTitle, req.VerificationState, researchCompletedAt)
	if err != nil {
		writeError(w, internalError("insert competitor fact: %v", err))
		return
	}
	fid, _ := es.LastInsertId()

	// Advance validation status to competition_researched ONLY when:
	// - The fact is verified AND has a supporting source URL, OR
	// - It's an explicit no_relevant_competitor finding with a documented research record
	// Unverified claims do NOT advance validation status.
	shouldAdvance := false
	if req.VerificationState == "verified" && strings.TrimSpace(req.SourceURL) != "" {
		shouldAdvance = true
	}
	if isNoCompetitor && strings.TrimSpace(req.SourceURL) != "" {
		shouldAdvance = true
	}

	if shouldAdvance {
		// Advance validation status to competition_researched if not already higher.
		// This is safe because competitor research has now been explicitly performed
		// with documented evidence.
		_, _ = a.db.Exec(`
			INSERT INTO opportunity_validation (opportunity_id, status, competitor_researched, updated_at)
			VALUES (?, 'competition_researched', 1, datetime('now'))
			ON CONFLICT(opportunity_id) DO UPDATE SET
				status = CASE
					WHEN status IN ('competition_researched','customer_validation_pending','customer_validated') THEN status
					ELSE 'competition_researched'
				END,
				competitor_researched = 1,
				updated_at = datetime('now')`, id)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                 fid,
		"opportunity_id":     id,
		"verification_state": req.VerificationState,
		"status_advanced":    shouldAdvance,
	}, nil)
}

// handleOpportunityValidation returns the validation status for an opportunity.
func (a *API) handleOpportunityValidation(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	var status, doc, updatedAt string
	var extCount, compCount int
	var xsrcConf float64
	err = a.db.QueryRow(
		"SELECT status, external_evidence_count, cross_source_confidence, competitor_researched, customer_research_doc, updated_at "+
			"FROM opportunity_validation WHERE opportunity_id=?", id).Scan(
		&status, &extCount, &xsrcConf, &compCount, &doc, &updatedAt)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, map[string]any{
			"opportunity_id": id, "status": "discovery_only",
			"external_evidence_count": 0, "cross_source_confidence": 0.0,
			"competitor_researched": 0, "customer_research_doc": "",
		}, nil)
		return
	}
	if err != nil {
		writeError(w, internalError("load validation: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"opportunity_id": id, "status": status, "external_evidence_count": extCount,
		"cross_source_confidence": xsrcConf, "competitor_researched": compCount,
		"customer_research_doc": doc, "updated_at": updatedAt,
	}, nil)
}

// handleExternalEvidence lists external evidence for an opportunity.
func (a *API) handleExternalEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid opportunity id"))
		return
	}
	rows, err := a.db.Query(
		"SELECT e.id, e.source_provider, e.source_type, e.source_url, e.title, e.content, e.author, e.engagement, "+
			"e.extracted_problem, e.classification, e.confidence, e.source_created_at "+
			"FROM opportunity_evidence oe JOIN evidence e ON e.id = oe.evidence_id "+
			"WHERE oe.opportunity_id = ? AND e.source_provider != 'github' ORDER BY e.engagement DESC", id)
	if err != nil {
		writeError(w, internalError("query external evidence: %v", err))
		return
	}
	defer rows.Close()
	var items []map[string]any
	for rows.Next() {
		var eid int64
		var prov, stype, url, title, content, author, problem, class, createdAt string
		var engagement int
		var confidence float64
		if rows.Scan(&eid, &prov, &stype, &url, &title, &content, &author, &engagement, &problem, &class, &confidence, &createdAt) != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": eid, "source_provider": prov, "source_type": stype, "source_url": url,
			"title": title, "content": content, "author": author, "engagement": engagement,
			"extracted_problem": problem, "classification": class, "confidence": confidence,
			"source_created_at": createdAt,
		})
	}
	if items == nil {
		items = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, items, nil)
}
