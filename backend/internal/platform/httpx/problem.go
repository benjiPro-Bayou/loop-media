// Package httpx holds the HTTP conventions every Loop service shares:
// RFC 9457 problem responses, request IDs, JSON-only bodies, cursor
// pagination and Idempotency-Key handling.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// ProblemTypeBase prefixes every problem type URI.
const ProblemTypeBase = "https://loop.example/problems/"

// FieldError names one invalid field in a validation problem.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Problem is an RFC 9457 problem document. It is also an error, so domain
// services return it and the HTTP layer renders it unchanged.
type Problem struct {
	Type     string       `json:"type"`
	Title    string       `json:"title"`
	Status   int          `json:"status"`
	Detail   string       `json:"detail,omitempty"`
	Instance string       `json:"instance,omitempty"`
	Errors   []FieldError `json:"errors,omitempty"`
}

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Title + ": " + p.Detail
	}
	return p.Title
}

func newProblem(status int, slug, title, detail string) *Problem {
	return &Problem{Type: ProblemTypeBase + slug, Title: title, Status: status, Detail: detail}
}

// Validation returns a 400 problem listing the invalid fields.
func Validation(detail string, fields ...FieldError) *Problem {
	p := newProblem(http.StatusBadRequest, "validation", "Request validation failed", detail)
	p.Errors = fields
	return p
}

// Unauthorized returns a 401 problem.
func Unauthorized(detail string) *Problem {
	return newProblem(http.StatusUnauthorized, "unauthorized", "Authentication required", detail)
}

// Forbidden returns a 403 problem.
func Forbidden(detail string) *Problem {
	return newProblem(http.StatusForbidden, "forbidden", "Forbidden", detail)
}

// NotFound returns a 404 problem.
func NotFound(detail string) *Problem {
	return newProblem(http.StatusNotFound, "not-found", "Not found", detail)
}

// Conflict returns a 409 problem.
func Conflict(detail string) *Problem {
	return newProblem(http.StatusConflict, "conflict", "Conflict", detail)
}

// UnsupportedMediaType returns a 415 problem.
func UnsupportedMediaType(detail string) *Problem {
	return newProblem(http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", detail)
}

// Unavailable is a 503: a dependency the request needs is not configured
// or not reachable.
func Unavailable(slug, title, detail string) *Problem {
	return newProblem(http.StatusServiceUnavailable, slug, title, detail)
}

// Unprocessable returns a 422 problem with a specific type slug.
func Unprocessable(slug, title, detail string) *Problem {
	return newProblem(http.StatusUnprocessableEntity, slug, title, detail)
}

// RequestTooLarge returns a 413 problem.
func RequestTooLarge(detail string) *Problem {
	return newProblem(http.StatusRequestEntityTooLarge, "request-too-large", "Request body too large", detail)
}

// WriteProblem renders err as application/problem+json. A *Problem is
// written as is; any other error becomes a generic 500 and is logged, so
// internal details never reach the client.
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	var p *Problem
	if !errors.As(err, &p) {
		slog.ErrorContext(r.Context(), "unhandled error", "err", err, "request_id", RequestID(r.Context()))
		p = &Problem{Type: "about:blank", Title: http.StatusText(http.StatusInternalServerError), Status: http.StatusInternalServerError}
	}
	out := *p
	out.Instance = RequestID(r.Context())
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(out.Status)
	_ = json.NewEncoder(w).Encode(out)
}

// IsStatus reports whether err is a Problem with the given HTTP status.
func IsStatus(err error, status int) bool {
	var p *Problem
	return errors.As(err, &p) && p.Status == status
}

// AccountClosed returns the 403 problem for an account its owner closed
// (ADR 0066).
func AccountClosed() *Problem {
	return newProblem(http.StatusForbidden, "account-closed", "Account closed", "You closed this account. Open Loop to bring it back.")
}

// AccountStanding returns the 403 problem for an account under a
// moderator's restriction, suspension or ban (ADR 0022).
func AccountStanding(title, detail string) *Problem {
	return newProblem(http.StatusForbidden, "account-standing", title, detail)
}
