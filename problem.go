package evide

import (
	"fmt"
	"time"
)

// Problem is an error answer (RFC 9457, application/problem+json). Code is
// stable and machine-readable (e.g. SERIES_NOT_CONFIGURED,
// DOCUMENT_NOT_CREDITABLE; the list is open — treat an unknown code by its
// Status); Detail is for people. Type links the code's entry on the errors
// page; Instance and TraceID name the request (its X-Request-Id).
type Problem struct {
	Type   string            `json:"type,omitempty" format:"uri" example:"https://api.evide.cz/api/v1/docs/errors#SERIES_NOT_CONFIGURED"`
	Title  string            `json:"title" example:"Unprocessable Entity"`
	Status int               `json:"status" example:"422"`
	Detail string            `json:"detail,omitempty" example:"the brand has no active number series for this document type"`
	Code   string            `json:"code" example:"SERIES_NOT_CONFIGURED"`
	Fields map[string]string `json:"fields,omitempty"`
	// Violations repeats Fields as rule and parameter per field.
	Violations []ProblemViolation `json:"violations,omitempty"`
	TraceID    string             `json:"traceId,omitempty" example:"5af4da0c-acc5-46bd-8602-191aae684a36"`
	Instance   string             `json:"instance,omitempty" format:"uri" example:"urn:uuid:5af4da0c-acc5-46bd-8602-191aae684a36"`
	Timestamp  time.Time          `json:"timestamp,omitempty"`
	// RequestID is the answer's X-Request-Id header, set by the SDK's
	// client (not part of the body). It names the request that failed;
	// on an Idempotency-Key replay it is the retry's, while TraceID is
	// the first request's.
	RequestID string `json:"-"`
}

// ProblemViolation is one failed rule of a field: its JSON path, the rule (e.g.
// "required", "max") and its parameter.
type ProblemViolation struct {
	Field  string `json:"field" example:"lines[0].quantity"`
	Rule   string `json:"rule" example:"required"`
	Param  string `json:"param,omitempty" example:"200"`
	Detail string `json:"detail" example:"is required"`
}

func (p *Problem) Error() string {
	msg := fmt.Sprintf("evide: %d %s", p.Status, p.Code)
	if p.Detail != "" {
		msg += ": " + p.Detail
	}
	if p.RequestID != "" {
		msg += " (request " + p.RequestID + ")"
	}
	return msg
}
