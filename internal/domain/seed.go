package domain

// Seed is a topologically ordered, versioned authoring bundle. References are
// resolved from immutable owner receipts, never from another service's DB.
type Seed struct {
	SchemaVersion string         `json:"schema_version"`
	Profile       string         `json:"profile"`
	Categories    []SeedCategory `json:"categories"`
	Topics        []SeedTopic    `json:"topics"`
	Articles      []SeedArticle  `json:"articles"`
}
type SeedCategory struct {
	Code         string            `json:"code"`
	Parent       string            `json:"parent,omitempty"`
	Translations []NameTranslation `json:"translations"`
}
type SeedTopic struct {
	Code         string            `json:"code"`
	Category     string            `json:"category"`
	Visibility   string            `json:"visibility"`
	Translations []NameTranslation `json:"translations"`
	Aliases      []Alias           `json:"aliases"`
	Intents      []string          `json:"intents"`
	SortOrder    int               `json:"sort_order,omitempty"`
	Capabilities []Capability      `json:"capabilities,omitempty"`
}
type SeedArticle struct {
	Topic         string               `json:"topic"`
	Variant       string               `json:"variant"`
	Visibility    string               `json:"visibility"`
	ActorType     string               `json:"actor_type,omitempty"`
	AudienceRoles []string             `json:"audience_roles,omitempty"`
	Translations  []ContentTranslation `json:"translations"`
	Conditions    []Condition          `json:"conditions,omitempty"`
}

func (s Seed) Validate() error {
	if s.SchemaVersion != "help.seed.v1" || (s.Profile != "prod" && s.Profile != "test") || len(s.Categories) == 0 || len(s.Topics) == 0 || len(s.Articles) == 0 || len(s.Categories)+len(s.Topics)+len(s.Articles) > 500 {
		return ErrInvalid
	}
	const dummy = "00000000-0000-0000-0000-000000000001"
	m := Metadata{IdempotencyKey: "validate", SeedProfile: s.Profile}
	cats, topics, articles := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range s.Categories {
		if cats[c.Code] || c.Parent != "" && !cats[c.Parent] {
			return ErrInvalid
		}
		d := CategoryDraft{Code: c.Code, Status: "ACTIVE", Translations: c.Translations}
		if c.Parent != "" {
			d.ParentID = dummy
		}
		if err := (Edit{Metadata: m, Category: &d}).Validate(); err != nil {
			return err
		}
		cats[c.Code] = true
	}
	for _, t := range s.Topics {
		if !cats[t.Category] || topics[t.Code] {
			return ErrInvalid
		}
		d := TopicDraft{Code: t.Code, CategoryID: dummy, Visibility: t.Visibility, Status: "ACTIVE", Translations: t.Translations, Aliases: t.Aliases, Intents: t.Intents, SortOrder: t.SortOrder, Capabilities: t.Capabilities}
		if err := (Edit{Metadata: m, Topic: &d}).Validate(); err != nil {
			return err
		}
		topics[t.Code] = true
	}
	for _, a := range s.Articles {
		key := a.Topic + "|" + a.Variant
		if !topics[a.Topic] || articles[key] {
			return ErrInvalid
		}
		d := ArticleDraft{TopicID: dummy, Variant: a.Variant, Status: "ACTIVE", Visibility: a.Visibility, ActorType: a.ActorType, AudienceRoles: a.AudienceRoles, Translations: a.Translations, Conditions: a.Conditions}
		if err := (Edit{Metadata: m, Article: &d}).Validate(); err != nil {
			return err
		}
		articles[key] = true
	}
	return nil
}
