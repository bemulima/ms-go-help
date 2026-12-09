package domain

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

type Metadata struct {
	ExpectedDraftVersion int64  `json:"expected_draft_version"`
	IdempotencyKey       string `json:"idempotency_key"`
	SeedProfile          string `json:"seed_profile,omitempty"`
}

type Principal struct{ ID string }

type Authorizer interface {
	Require(context.Context, Principal, string) error
}

type NameTranslation struct {
	Locale      string `json:"locale"`
	Title       string `json:"title"`
	Description string `json:"description"`
}
type Link struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}
type ContentTranslation struct {
	Locale  string   `json:"locale"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Content string   `json:"content"`
	Format  string   `json:"format"`
	Steps   []string `json:"steps"`
	Links   []Link   `json:"links"`
}
type Alias struct {
	Locale string `json:"locale"`
	Value  string `json:"value"`
}
type Relation struct {
	TopicID   string `json:"topic_id"`
	Type      string `json:"type"`
	SortOrder int    `json:"sort_order"`
}
type Capability struct {
	ActorType string `json:"actor_type"`
	Code      string `json:"code"`
	Required  bool   `json:"required"`
}
type Condition struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type CategoryDraft struct {
	ID               string            `json:"id,omitempty"`
	Code             string            `json:"code"`
	ParentID         string            `json:"parent_id,omitempty"`
	ExpectedRevision int64             `json:"expected_revision"`
	Status           string            `json:"status"`
	SortOrder        int               `json:"sort_order"`
	Translations     []NameTranslation `json:"translations"`
}
type TopicDraft struct {
	ID               string            `json:"id,omitempty"`
	Code             string            `json:"code"`
	CategoryID       string            `json:"category_id"`
	ExpectedRevision int64             `json:"expected_revision"`
	Status           string            `json:"status"`
	Visibility       string            `json:"visibility"`
	SortOrder        int               `json:"sort_order"`
	Translations     []NameTranslation `json:"translations"`
	Aliases          []Alias           `json:"aliases"`
	Intents          []string          `json:"intents"`
	Relations        []Relation        `json:"relations"`
	Capabilities     []Capability      `json:"capabilities"`
}
type ArticleDraft struct {
	ID               string               `json:"id,omitempty"`
	TopicID          string               `json:"topic_id"`
	Variant          string               `json:"variant"`
	ExpectedRevision int64                `json:"expected_revision"`
	Status           string               `json:"status"`
	Visibility       string               `json:"visibility"`
	ActorType        string               `json:"actor_type"`
	AudienceRoles    []string             `json:"audience_roles"`
	Priority         int                  `json:"priority"`
	Translations     []ContentTranslation `json:"translations"`
	Conditions       []Condition          `json:"conditions"`
}
type Edit struct {
	Metadata
	Category *CategoryDraft `json:"category,omitempty"`
	Topic    *TopicDraft    `json:"topic,omitempty"`
	Article  *ArticleDraft  `json:"article,omitempty"`
}
type Publish struct {
	Metadata
	ExpectedRelease int64 `json:"expected_release"`
	RollbackVersion int64 `json:"rollback_version,omitempty"`
}
type Receipt struct {
	ID           string `json:"id,omitempty"`
	RevisionID   string `json:"revision_id,omitempty"`
	Revision     int64  `json:"revision,omitempty"`
	DraftVersion int64  `json:"draft_version"`
	Release      int64  `json:"release_version"`
}
type CatalogStatus struct {
	DraftVersion int64 `json:"draft_version"`
	Release      int64 `json:"release_version"`
}

type EditorialStore interface {
	ApplyEdit(context.Context, Principal, Edit) (Receipt, error)
	PublishCatalog(context.Context, Principal, Publish) (Receipt, error)
	Status(context.Context) (CatalogStatus, error)
	ValidateDraft(context.Context) (CatalogStatus, error)
}

func ValidID(s string) bool {
	x, e := uuid.Parse(s)
	return e == nil && x != uuid.Nil && x.String() == s
}
func ValidIntent(s string) bool {
	switch s {
	case "help.identity", "help.capabilities", "help.limitations", "help.learning_process", "help.platform", "help.feature_usage", "help.availability":
		return true
	}
	return false
}
func (m Metadata) Valid() bool {
	return (m.SeedProfile == "" || m.SeedProfile == "prod" || m.SeedProfile == "test") && m.ExpectedDraftVersion >= 0 && bounded(m.IdempotencyKey, 1, 128) && strings.TrimSpace(m.IdempotencyKey) == m.IdempotencyKey
}
func bounded(s string, min, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && utf8.RuneCountInString(strings.TrimSpace(s)) >= min && !strings.ContainsRune(s, 0)
}
func status(s string) bool     { return s == "ACTIVE" || s == "ARCHIVED" }
func visibility(s string) bool { return s == "PUBLIC" || s == "AUTHENTICATED" || s == "RESTRICTED" }
func identity(id string, expected int64) bool {
	return id == "" && expected == 0 || ValidID(id) && expected > 0
}
func NormalizeAlias(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFKC.String(s)), " "))
}
func names(v []NameTranslation) bool {
	if len(v) == 0 || len(v) > 7 {
		return false
	}
	seen := map[string]bool{}
	for _, x := range v {
		if !ValidLocale(x.Locale) || seen[x.Locale] || !bounded(x.Title, 1, 256) || !bounded(x.Description, 0, 4096) {
			return false
		}
		seen[x.Locale] = true
	}
	return true
}

var simpleCode = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var safePath = regexp.MustCompile(`^/[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$`)

func ValidLink(l Link) bool {
	return bounded(l.Label, 1, 256) && len(l.Path) <= 512 && safePath.MatchString(l.Path)
}
func contents(v []ContentTranslation) bool {
	if len(v) == 0 || len(v) > 7 {
		return false
	}
	seen := map[string]bool{}
	for _, x := range v {
		if !ValidLocale(x.Locale) || seen[x.Locale] || !bounded(x.Title, 1, 256) || !bounded(x.Summary, 0, 4096) || !bounded(x.Content, 1, 16000) || (x.Format != "plain" && x.Format != "markdown") || len(x.Steps) > 20 || len(x.Links) > 10 {
			return false
		}
		seen[x.Locale] = true
		for _, s := range x.Steps {
			if !bounded(s, 1, 400) {
				return false
			}
		}
		for _, l := range x.Links {
			if !ValidLink(l) {
				return false
			}
		}
	}
	return true
}
func role(s string) bool {
	switch s {
	case "admin", "moderator", "teacher", "student", "student_pro", "user", "guest", "mentor":
		return true
	}
	return false
}
func (e Edit) Permission() string {
	if e.Category != nil && e.Topic == nil && e.Article == nil {
		return "help.category.manage"
	}
	if e.Category == nil && e.Topic != nil && e.Article == nil {
		return "help.topic.manage"
	}
	if e.Category == nil && e.Topic == nil && e.Article != nil {
		return "help.article.manage"
	}
	return ""
}
func (e Edit) Validate() error {
	if !e.Metadata.Valid() {
		return ErrInvalid
	}
	switch e.Permission() {
	case "help.category.manage":
		c := e.Category
		if !identity(c.ID, c.ExpectedRevision) || !ValidCode(c.Code) || !status(c.Status) || (c.ParentID != "" && (!ValidID(c.ParentID) || c.ParentID == c.ID)) || !names(c.Translations) {
			return ErrInvalid
		}
	case "help.topic.manage":
		t := e.Topic
		if !identity(t.ID, t.ExpectedRevision) || !ValidCode(t.Code) || !ValidID(t.CategoryID) || !status(t.Status) || !visibility(t.Visibility) || !names(t.Translations) || len(t.Aliases) > 100 || len(t.Intents) > 7 || len(t.Relations) > 50 || len(t.Capabilities) > 50 {
			return ErrInvalid
		}
		seen := map[string]bool{}
		for _, a := range t.Aliases {
			n := NormalizeAlias(a.Value)
			key := a.Locale + "|" + n
			if !ValidLocale(a.Locale) || !bounded(a.Value, 1, 256) || !bounded(n, 1, 256) || seen[key] {
				return ErrInvalid
			}
			seen[key] = true
		}
		for _, i := range t.Intents {
			if !ValidIntent(i) || seen["i|"+i] {
				return ErrInvalid
			}
			seen["i|"+i] = true
		}
		for _, r := range t.Relations {
			key := "r|" + r.TopicID + "|" + r.Type
			if !ValidID(r.TopicID) || r.TopicID == t.ID || (r.Type != "RELATED" && r.Type != "NEXT" && r.Type != "PREREQUISITE") || seen[key] {
				return ErrInvalid
			}
			seen[key] = true
		}
		for _, c := range t.Capabilities {
			key := "c|" + c.ActorType + "|" + c.Code
			if !simpleCode.MatchString(c.ActorType) || len(c.ActorType) > 64 || !ValidCode(c.Code) || seen[key] {
				return ErrInvalid
			}
			seen[key] = true
		}
		if err := ValidateCapabilityTopic(*t); err != nil {
			return err
		}
	case "help.article.manage":
		a := e.Article
		if !identity(a.ID, a.ExpectedRevision) || !ValidID(a.TopicID) || !simpleCode.MatchString(a.Variant) || len(a.Variant) > 64 || !status(a.Status) || !visibility(a.Visibility) || !contents(a.Translations) || len(a.Conditions) > 20 || (a.ActorType != "" && (!simpleCode.MatchString(a.ActorType) || len(a.ActorType) > 64)) {
			return ErrInvalid
		}
		if a.Visibility == "PUBLIC" && (len(a.AudienceRoles) > 0 || len(a.Conditions) > 0 || a.ActorType != "") || a.Visibility == "RESTRICTED" && len(a.AudienceRoles) == 0 {
			return ErrInvalid
		}
		seen := map[string]bool{}
		for _, r := range a.AudienceRoles {
			if !role(r) || seen[r] {
				return ErrInvalid
			}
			seen[r] = true
		}
		for _, c := range a.Conditions {
			key := c.Type + "|" + c.Value
			if seen[key] || !ValidCode(c.Value) {
				return ErrInvalid
			}
			seen[key] = true
			switch c.Type {
			case "ROLE":
				if !role(c.Value) {
					return ErrInvalid
				}
			case "ACTOR_TYPE", "FEATURE_FLAG", "PERMISSION", "SUBSCRIPTION", "CONTEXT", "CAPABILITY":
			default:
				return ErrInvalid
			}
		}
	default:
		return ErrInvalid
	}
	return nil
}
