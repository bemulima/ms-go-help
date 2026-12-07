package domain

import "context"

const CapabilityProjectionVersion = "help.capabilities.v1"
const CapabilityProjectionLimit = 20

type CapabilityLookup struct {
	ActorType       string `json:"actor_type"`
	Locale          string `json:"locale"`
	ExpectedRelease int64  `json:"expected_release"`
}

func (r CapabilityLookup) Valid() bool {
	return simpleCode.MatchString(r.ActorType) && len(r.ActorType) <= 64 &&
		ValidLocale(r.Locale) && r.ExpectedRelease > 0
}

type CapabilityTopicItem struct {
	TopicID     string       `json:"topic_id"`
	TopicCode   string       `json:"topic_code"`
	RevisionID  string       `json:"revision_id"`
	Revision    int64        `json:"revision"`
	SortOrder   int          `json:"sort_order"`
	Locale      string       `json:"locale"`
	Fallback    bool         `json:"fallback"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Bindings    []Capability `json:"bindings"`
}

type CapabilityProjection struct {
	SchemaVersion   string                `json:"schema_version"`
	Release         int64                 `json:"release_version"`
	ActorType       string                `json:"actor_type"`
	RequestedLocale string                `json:"requested_locale"`
	Items           []CapabilityTopicItem `json:"items"`
	Truncated       bool                  `json:"truncated"`
}

func (p CapabilityProjection) ValidFor(r CapabilityLookup) bool {
	if !r.Valid() || p.SchemaVersion != CapabilityProjectionVersion ||
		p.Release != r.ExpectedRelease || p.ActorType != r.ActorType ||
		p.RequestedLocale != r.Locale || p.Items == nil || len(p.Items) > CapabilityProjectionLimit ||
		(p.Truncated && len(p.Items) != CapabilityProjectionLimit) {
		return false
	}
	seen := map[string]bool{}
	for i, item := range p.Items {
		if !ValidID(item.TopicID) || !ValidID(item.RevisionID) || item.Revision < 1 ||
			!IsCapabilityTopic(item.TopicCode) || seen[item.TopicCode] || seen[item.TopicID] ||
			!ValidLocale(item.Locale) || item.Fallback != (item.Locale != r.Locale) ||
			(item.Locale != r.Locale && item.Locale != "ru" && item.Locale != "en") ||
			!bounded(item.Title, 1, 120) || !bounded(item.Description, 0, 400) ||
			len(item.Bindings) == 0 || len(item.Bindings) > 50 {
			return false
		}
		if i > 0 {
			prev := p.Items[i-1]
			if prev.SortOrder > item.SortOrder || prev.SortOrder == item.SortOrder && prev.TopicCode >= item.TopicCode {
				return false
			}
		}
		seen[item.TopicCode], seen[item.TopicID] = true, true
		codes := map[string]bool{}
		for _, b := range item.Bindings {
			if b.ActorType != r.ActorType || !ValidCode(b.Code) || codes[b.Code] {
				return false
			}
			codes[b.Code] = true
		}
	}
	return true
}

// Descriptive topic labels only, not the normal article authorization path.
type CapabilityProjectionReader interface {
	ProjectCapabilities(context.Context, CapabilityLookup) (CapabilityProjection, error)
}
