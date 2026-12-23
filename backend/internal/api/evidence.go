package api

import (
	"fmt"
	"net/http"
	"strings"

	"signalfoundry/backend/internal/models"
)

// handleListEvidence returns evidence with filters and pagination.
//
// Supported query params: scan_id, repository (substring of full_name),
// classification, date_from, date_to, min_engagement, min_confidence.
func (a *API) handleListEvidence(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	where := []string{"1=1"}
	var args []any
	if v := strings.TrimSpace(q.Get("scan_id")); v != "" {
		if id, ok := parsePositive(v, 0); ok {
			where = append(where, "e.scan_id = ?")
			args = append(args, id)
		} else {
			writeError(w, validationError("scan_id must be a positive integer"))
			return
		}
	}
	if v := strings.TrimSpace(q.Get("repository")); v != "" {
		where = append(where, `EXISTS (SELECT 1 FROM repositories rr WHERE rr.id = e.repository_id AND rr.full_name LIKE ?)`)
		args = append(args, "%"+v+"%")
	}
	if v := strings.TrimSpace(q.Get("classification")); v != "" {
		valid := false
		for _, c := range models.AllClassifications() {
			if c == v {
				valid = true
				break
			}
		}
		if !valid {
			writeError(w, validationError("invalid classification %q", v))
			return
		}
		where = append(where, "e.classification = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("date_from")); v != "" {
		where = append(where, "date(e.source_created_at) >= date(?)")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("date_to")); v != "" {
		where = append(where, "date(e.source_created_at) <= date(?)")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Get("min_engagement")); v != "" {
		if n, ok := parsePositive(v, -1); ok {
			where = append(where, "e.engagement >= ?")
			args = append(args, n)
		} else {
			writeError(w, validationError("min_engagement must be a positive integer"))
			return
		}
	}
	if v := strings.TrimSpace(q.Get("min_confidence")); v != "" {
		var f float64
		if _, err := fmt.Sscanf(v, "%f", &f); err != nil || f < 0 || f > 1 {
			writeError(w, validationError("min_confidence must be between 0 and 1"))
			return
		}
		where = append(where, "e.confidence >= ?")
		args = append(args, f)
	}
	whereSQL := strings.Join(where, " AND ")

	page, limit := pageParams(r)
	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM evidence e WHERE "+whereSQL, args...).Scan(&total); err != nil {
		writeError(w, internalError("count evidence: %v", err))
		return
	}

	rows, err := a.db.Query(`
		SELECT e.id, e.scan_id, e.repository_id, e.issue_id, e.source_type, e.source_url,
			e.title, e.content, e.author, e.engagement, e.extracted_problem,
			e.classification, e.confidence, e.created_at,
			COALESCE((SELECT rr.full_name FROM repositories rr WHERE rr.id = e.repository_id), ''),
			COALESCE((SELECT ii.number FROM issues ii WHERE ii.id = e.issue_id), 0)
		FROM evidence e
		WHERE `+whereSQL+`
		ORDER BY e.id DESC
		LIMIT ? OFFSET ?`,
		append(args, limit, offset(page, limit))...)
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
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, &Meta{Page: page, Limit: limit, Total: total})
}

// handleGetEvidence fetches one evidence record.
func (a *API) handleGetEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := parseURLID(r)
	if err != nil {
		writeError(w, validationError("invalid evidence id"))
		return
	}
	rows, err := a.db.Query(`
		SELECT e.id, e.scan_id, e.repository_id, e.issue_id, e.source_type, e.source_url,
			e.title, e.content, e.author, e.engagement, e.extracted_problem,
			e.classification, e.confidence, e.created_at,
			COALESCE((SELECT rr.full_name FROM repositories rr WHERE rr.id = e.repository_id), ''),
			COALESCE((SELECT ii.number FROM issues ii WHERE ii.id = e.issue_id), 0)
		FROM evidence e WHERE e.id = ?`, id)
	if err != nil {
		writeError(w, internalError("query evidence: %v", err))
		return
	}
	defer rows.Close()
	items, err := evidenceRows(rows)
	if err != nil || len(items) == 0 {
		writeError(w, notFound("evidence %d not found", id))
		return
	}
	writeJSON(w, http.StatusOK, items[0], nil)
}

type evidenceItem struct {
	models.Evidence
	RepositoryFullName string `json:"repository"`
	IssueNumber        int    `json:"issue_number"`
}

func evidenceRows(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]evidenceItem, error) {
	var out []evidenceItem
	for rows.Next() {
		var it evidenceItem
		var repoID, issueID *int64
		if err := rows.Scan(&it.ID, &it.ScanID, &repoID, &issueID,
			&it.SourceType, &it.SourceURL, &it.Title, &it.Content, &it.Author,
			&it.Engagement, &it.Problem, &it.Classification, &it.Confidence,
			&it.CreatedAt, &it.RepositoryFullName, &it.IssueNumber); err != nil {
			return nil, err
		}
		it.RepositoryID = repoID
		it.IssueID = issueID
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []evidenceItem{}
	}
	return out, nil
}

var _ = http.StatusOK
