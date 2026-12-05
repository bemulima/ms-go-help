package domain

import (
	"context"
	"encoding/json"
	"time"
)

// Editorial reads are distinct from public projections. They do not grant
// access to a draft through a learner-facing endpoint.
type DraftRequest struct {
	Kind    string
	ID      string
	Version int64
	Limit   int
	Offset  int
}

func (r DraftRequest) Normalized() (DraftRequest, error) {
	switch r.Kind {
	case "category", "topic", "article":
	default:
		return r, ErrInvalid
	}
	if r.Limit == 0 {
		r.Limit = 10
	}
	if r.Limit < 1 || r.Limit > 20 || r.Offset < 0 || r.Offset > 10000 || r.Version < 0 ||
		r.ID != "" && !ValidID(r.ID) || r.Version > 0 && r.ID == "" {
		return r, ErrInvalid
	}
	return r, nil
}

type DraftRecord struct {
	ID         string          `json:"id"`
	RevisionID string          `json:"revision_id"`
	Revision   int64           `json:"revision"`
	Active     bool            `json:"published_revision"`
	Draft      json.RawMessage `json:"draft"`
}
type DraftPage struct {
	CatalogStatus
	Items     []DraftRecord `json:"items"`
	Truncated bool          `json:"truncated"`
}
type ReleaseRecord struct {
	Version     int64     `json:"version"`
	ID          string    `json:"id"`
	PreviousID  string    `json:"previous_id,omitempty"`
	PublishedAt time.Time `json:"published_at"`
	Checksum    string    `json:"checksum"`
	Active      bool      `json:"active"`
	Categories  int64     `json:"categories"`
	Topics      int64     `json:"topics"`
	Articles    int64     `json:"articles"`
}
type AuditRecord struct {
	Operation   string    `json:"operation"`
	EntityID    string    `json:"entity_id,omitempty"`
	RevisionID  string    `json:"revision_id,omitempty"`
	PrincipalID string    `json:"principal_id"`
	CreatedAt   time.Time `json:"created_at"`
}
type EditorialReader interface {
	ReadDrafts(context.Context, DraftRequest) (DraftPage, error)
	ReadReleases(context.Context, int, int) ([]ReleaseRecord, error)
	ReadAudit(context.Context, int, int) ([]AuditRecord, error)
	PreviewDraft(context.Context, PreviewRequest) (PreviewResult, error)
}
type PreviewRequest struct {
	ArticleID            string `json:"article_id"`
	ExpectedDraftVersion int64  `json:"expected_draft_version"`
	Locale               string `json:"locale"`
	Role                 string `json:"role,omitempty"`
	ActorType            string `json:"actor_type,omitempty"`
}

func (r PreviewRequest) Valid() bool {
	return ValidID(r.ArticleID) && r.ExpectedDraftVersion >= 0 && ValidLocale(r.Locale) && (r.Role == "" || role(r.Role)) && (r.ActorType == "" || simpleCode.MatchString(r.ActorType) && len(r.ActorType) <= 64)
}

type PreviewResult struct {
	CatalogStatus
	Status            string              `json:"status"`
	MissingConditions []string            `json:"missing_conditions,omitempty"`
	Translation       *ContentTranslation `json:"translation,omitempty"`
	RequestedLocale   string              `json:"requested_locale"`
	Fallback          bool                `json:"fallback"`
	// Preview can simulate a role but never issue an authorization grant.
	Simulated bool `json:"simulated"`
}
