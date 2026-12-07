package domain

import "context"

const CapabilityPreviewVersion = "teacher.capability-preview.v1"

type CapabilityPreviewRequest struct {
	ExpectedDraftVersion int64  `json:"expected_draft_version"`
	Locale               string `json:"locale"`
}

func (r CapabilityPreviewRequest) Valid() bool {
	return r.ExpectedDraftVersion > 0 && ValidLocale(r.Locale)
}

type CapabilityPreviewInput struct {
	DraftVersion int64                 `json:"draft_version"`
	Locale       string                `json:"locale"`
	Items        []CapabilityTopicItem `json:"items"`
}

func (in CapabilityPreviewInput) Valid() bool {
	p := CapabilityProjection{SchemaVersion: CapabilityProjectionVersion, Release: in.DraftVersion,
		ActorType: "teacher", RequestedLocale: in.Locale, Items: in.Items}
	return p.ValidFor(CapabilityLookup{ActorType: "teacher", Locale: in.Locale, ExpectedRelease: in.DraftVersion})
}

type CapabilityPreviewResult struct {
	SchemaVersion   string `json:"schema_version"`
	DraftVersion    int64  `json:"draft_version"`
	Locale          string `json:"locale"`
	RegistryVersion string `json:"registry_version"`
	PolicyRelease   int64  `json:"policy_release"`
	Simulated       bool   `json:"simulated"`
	Body            string `json:"body"`
}

func (r CapabilityPreviewResult) ValidFor(in CapabilityPreviewInput) bool {
	return r.SchemaVersion == CapabilityPreviewVersion && r.DraftVersion == in.DraftVersion &&
		r.Locale == in.Locale && r.RegistryVersion == "teacher.capabilities.v2" &&
		r.PolicyRelease >= 0 && r.Simulated && bounded(r.Body, 1, 1800)
}

type CapabilityDraftReader interface {
	ProjectCapabilityDraft(context.Context, CapabilityPreviewRequest) (CapabilityPreviewInput, error)
}

type CapabilityPreviewRenderer interface {
	RenderCapabilityPreview(context.Context, CapabilityPreviewInput) (CapabilityPreviewResult, error)
}
