package domain

import "strings"

// Capability topics are public descriptive metadata. Bindings are references
// to actor-owned codes, never execution grants. The actor runtime validates
// the actual known/configured codes before any claim.
const CapabilityTopicPrefix = "actor.capabilities."

func IsCapabilityTopic(code string) bool {
	return strings.HasPrefix(code, CapabilityTopicPrefix) && ValidCode(code)
}

// The existing topic capability ACL is unchanged. For the new descriptive
// namespace require explicit mappings and complete, bounded translations.
func ValidateCapabilityTopic(t TopicDraft) error {
	if !IsCapabilityTopic(t.Code) || t.Status != "ACTIVE" {
		return nil
	}
	if t.Visibility != "PUBLIC" || len(t.Capabilities) == 0 || len(t.Translations) != len(Locales()) {
		return ErrInvalid
	}
	for _, tr := range t.Translations {
		if !bounded(tr.Title, 1, 120) || !bounded(tr.Description, 0, 400) {
			return ErrInvalid
		}
	}
	return nil
}
