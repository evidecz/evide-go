package evide

import (
	"encoding/json"
	"time"
)

// AuditRecord is one row of the organization's audit trail (GET
// /org/audit, scope audit:read): who did what, when, from where. The
// server answers its own type with the same JSON (a test pins it); the
// trail is shared with the app.
type AuditRecord struct {
	ID    string `json:"id"`
	OrgID string `json:"orgId,omitempty"`
	// ActorType: user, api, system or portal (open: more may come).
	ActorType  string                     `json:"actorType"`
	ActorID    string                     `json:"actorId,omitempty"`
	Action     string                     `json:"action"`
	TargetType string                     `json:"targetType,omitempty"`
	TargetID   string                     `json:"targetId,omitempty"`
	Metadata   map[string]json.RawMessage `json:"metadata"`
	IP         string                     `json:"ip,omitempty"`
	UserAgent  string                     `json:"userAgent,omitempty"`
	CreatedAt  time.Time                  `json:"createdAt"`
}

// AuditRecordList is one page of the audit trail, newest first. Its
// array is "list": older than the style guide, kept in v1.
type AuditRecordList struct {
	List       []AuditRecord `json:"list"`
	NextCursor string        `json:"nextCursor,omitempty"`
}
