package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// parseURLID extracts and validates the numeric {id} path parameter.
func parseURLID(r *http.Request) (int64, error) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return int64(id), nil
}

// Meta is pagination metadata.
type Meta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// ErrorBody is the standard error payload.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Envelope is the standard response wrapper.
type Envelope struct {
	Data  any        `json:"data"`
	Meta  *Meta      `json:"meta"`
	Error *ErrorBody `json:"error"`
}

// APIError is a structured API error with an HTTP status and stable code.
type APIError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *APIError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

const (
	CodeValidation  = "VALIDATION_ERROR"
	CodeNotFound    = "NOT_FOUND"
	CodeInternal    = "INTERNAL_ERROR"
	CodeUnavailable = "SERVICE_UNAVAILABLE"
	CodeConflict    = "CONFLICT"
)

func validationError(format string, args ...any) *APIError {
	return &APIError{HTTPStatus: http.StatusBadRequest, Code: CodeValidation, Message: fmt.Sprintf(format, args...)}
}

func notFound(format string, args ...any) *APIError {
	return &APIError{HTTPStatus: http.StatusNotFound, Code: CodeNotFound, Message: fmt.Sprintf(format, args...)}
}

func internalError(format string, args ...any) *APIError {
	return &APIError{HTTPStatus: http.StatusInternalServerError, Code: CodeInternal, Message: fmt.Sprintf(format, args...)}
}

func conflictError(format string, args ...any) *APIError {
	return &APIError{HTTPStatus: http.StatusConflict, Code: CodeConflict, Message: fmt.Sprintf(format, args...)}
}

func writeJSON(w http.ResponseWriter, status int, data any, meta *Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{Data: data, Meta: meta})
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(apiErr.HTTPStatus)
		_ = json.NewEncoder(w).Encode(Envelope{Error: &ErrorBody{Code: apiErr.Code, Message: apiErr.Message}})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(Envelope{Error: &ErrorBody{Code: CodeInternal, Message: "internal server error"}})
}

// decodeBody reads a JSON body with a strict size limit.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any, limit int) error {
	r.Body = http.MaxBytesReader(w, r.Body, int64(limit))
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return validationError("request body exceeds %d bytes", limit)
		}
		return validationError("invalid JSON body: %s", err)
	}
	return nil
}

// pageParams parses page/limit query parameters with sane bounds.
func pageParams(r *http.Request) (page, limit int) {
	page, limit = 1, 20
	if v := r.URL.Query().Get("page"); v != "" {
		if n, ok := parsePositive(v, 1); ok {
			page = n
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, ok := parsePositive(v, limit); ok && n <= 200 {
			limit = n
		}
	}
	return page, limit
}

func parsePositive(s string, fallback int) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n <= 0 {
		return fallback, false
	}
	return n, true
}

func offset(page, limit int) int { return (page - 1) * limit }
