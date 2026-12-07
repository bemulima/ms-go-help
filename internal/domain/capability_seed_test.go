package domain

import (
	"encoding/json"
	"os"
	"testing"
)

func TestCAP77ProductionCapabilitySeed(t *testing.T) {
	raw, err := os.ReadFile("../../db/seeds/prod/help-capabilities.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var seed Seed
	if err := json.Unmarshal(raw, &seed); err != nil {
		t.Fatal(err)
	}
	if err := seed.Validate(); err != nil {
		t.Fatal(err)
	}
	if seed.Profile != "prod" || len(seed.Topics) != 11 || len(seed.Articles) != 11 {
		t.Fatalf("unexpected CAP-77 bundle: %+v", seed)
	}
	codes := map[string]bool{}
	for i, topic := range seed.Topics {
		if !IsCapabilityTopic(topic.Code) || len(topic.Translations) != 7 ||
			len(topic.Capabilities) != 1 || topic.Capabilities[0].ActorType != "teacher" ||
			topic.Capabilities[0].Required || topic.SortOrder != (i+1)*10 {
			t.Fatalf("invalid capability topic: %+v", topic)
		}
		code := topic.Capabilities[0].Code
		if codes[code] {
			t.Fatalf("duplicate capability %s", code)
		}
		codes[code] = true
	}
	for _, article := range seed.Articles {
		if article.Visibility != "PUBLIC" || len(article.Translations) != 7 {
			t.Fatalf("invalid capability article: %+v", article)
		}
	}
}
