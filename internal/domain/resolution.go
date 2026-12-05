package domain

import (
	"context"
	"strings"
)

// AccessScope is an owner-verified projection, never a request DTO. A caller
// cannot grant a role, feature, context, subscription or permission by naming it.
type AccessScope struct {
	Subject   string
	ActorType string
	Roles     []string
	Facts     []Condition
}

func (s AccessScope) Validate() error {
	if s.Subject == "" {
		if s.ActorType != "" || len(s.Roles) > 0 || len(s.Facts) > 0 {
			return ErrForbidden
		}
		return nil
	}
	if !ValidID(s.Subject) || len(s.Roles) > 16 || len(s.Facts) > 128 || s.ActorType != "" && (!simpleCode.MatchString(s.ActorType) || len(s.ActorType) > 64) {
		return ErrForbidden
	}
	seen := map[string]bool{}
	for _, r := range s.Roles {
		if !role(r) || r == "guest" || seen[r] {
			return ErrForbidden
		}
		seen[r] = true
	}
	for _, f := range s.Facts {
		switch f.Type {
		case "FEATURE_FLAG", "PERMISSION", "SUBSCRIPTION", "CONTEXT", "CAPABILITY":
		default:
			return ErrForbidden
		}
		if !ValidCode(f.Value) {
			return ErrForbidden
		}
	}
	return nil
}
func (s AccessScope) ConditionKeys() []string {
	out := []string{}
	for _, r := range s.Roles {
		out = append(out, "ROLE:"+r)
	}
	if s.ActorType != "" {
		out = append(out, "ACTOR_TYPE:"+s.ActorType)
	}
	for _, f := range s.Facts {
		out = append(out, f.Type+":"+f.Value)
	}
	return out
}

type ReadRequest struct {
	ArticleID       string `json:"article_id,omitempty"`
	TopicCode       string `json:"topic_code,omitempty"`
	CategoryCode    string `json:"category_code,omitempty"`
	Query           string `json:"query,omitempty"`
	Intent          string `json:"intent,omitempty"`
	Locale          string `json:"locale"`
	Limit           int    `json:"limit,omitempty"`
	ExpectedRelease int64  `json:"expected_release,omitempty"`
	Offset          int    `json:"offset,omitempty"`
}

func (r ReadRequest) Normalized() (ReadRequest, error) {
	r.Query = strings.TrimSpace(r.Query)
	if r.Limit == 0 {
		r.Limit = 10
	}
	if !ValidLocale(r.Locale) || r.ExpectedRelease < 0 || r.Offset < 0 || r.Offset > 10000 || r.Offset > 0 && r.ExpectedRelease == 0 || r.Limit < 1 || r.Limit > 20 || !bounded(r.Query, 0, 256) ||
		r.ArticleID != "" && !ValidID(r.ArticleID) || r.TopicCode != "" && !ValidCode(r.TopicCode) || r.CategoryCode != "" && !ValidCode(r.CategoryCode) || r.Intent != "" && !ValidIntent(r.Intent) {
		return ReadRequest{}, ErrInvalid
	}
	return r, nil
}

type Match struct {
	Article
	CategoryCode string `json:"category_code"`
	Score        int    `json:"score"`
}
type SearchResult struct {
	SchemaVersion string  `json:"schema_version"`
	Release       int64   `json:"release_version"`
	Matches       []Match `json:"matches"`
	Truncated     bool    `json:"truncated"`
}
type Resolution struct {
	SchemaVersion string   `json:"schema_version"`
	Status        string   `json:"status"`
	Release       int64    `json:"release_version"`
	Match         *Match   `json:"match,omitempty"`
	Topics        []string `json:"candidate_topics,omitempty"`
	Availability  string   `json:"availability,omitempty"`
}
type CatalogReader interface {
	SearchPublished(context.Context, AccessScope, ReadRequest) (SearchResult, error)
}

func ResolveResult(result SearchResult, intent string) Resolution {
	out := Resolution{SchemaVersion: "help.resolution.v1", Release: result.Release, Status: "NOT_FOUND"}
	if len(result.Matches) == 0 {
		return out
	}
	top := result.Matches[0]
	seen := map[string]bool{}
	for _, m := range result.Matches {
		if m.Score != top.Score {
			break
		}
		if !seen[m.TopicCode] {
			out.Topics = append(out.Topics, m.TopicCode)
			seen[m.TopicCode] = true
		}
	}
	if len(out.Topics) > 1 || result.Truncated && result.Matches[len(result.Matches)-1].Score == top.Score {
		out.Status = "CLARIFICATION_REQUIRED"
		return out
	}
	out.Status = "ANSWERED"
	out.Match = &top
	out.Topics = nil
	// A catalog match is descriptive evidence, not live authorization.
	if intent == "help.availability" {
		out.Availability = "UNKNOWN"
	}
	return out
}
