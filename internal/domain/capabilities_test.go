package domain

import "testing"

func TestCAP77CapabilityTopicEditorialValidation(t *testing.T) {
	translations := make([]NameTranslation, 0, len(Locales()))
	for _, locale := range Locales() {
		translations = append(translations, NameTranslation{Locale: locale, Title: "Study plan", Description: "Plan the next step"})
	}
	base := TopicDraft{Code: "actor.capabilities.learning_path", CategoryID: "00000000-0000-0000-0000-000000000001",
		Status: "ACTIVE", Visibility: "PUBLIC", Translations: translations,
		Capabilities: []Capability{{ActorType: "teacher", Code: "learning_path.create", Required: true}}}
	for _, tc := range []struct {
		name   string
		mutate func(*TopicDraft)
		ok     bool
	}{
		{"valid", func(*TopicDraft) {}, true},
		{"missing mapping", func(d *TopicDraft) { d.Capabilities = nil }, false},
		{"missing locale", func(d *TopicDraft) { d.Translations = d.Translations[:6] }, false},
		{"duplicate mapping", func(d *TopicDraft) { d.Capabilities = append(d.Capabilities, d.Capabilities[0]) }, false},
		{"invalid code", func(d *TopicDraft) { d.Capabilities = []Capability{{ActorType: "teacher", Code: "bad code"}} }, false},
		{"restricted", func(d *TopicDraft) { d.Visibility = "RESTRICTED" }, false},
		{"legacy topic", func(d *TopicDraft) {
			d.Code = "course.creation"
			d.Capabilities = nil
			d.Translations = d.Translations[:1]
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := base
			tc.mutate(&d)
			err := (Edit{Metadata: Metadata{IdempotencyKey: "cap77-test"}, Topic: &d}).Validate()
			if (err == nil) != tc.ok {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}
