package domain

import (
	"encoding/json"
	"os"
	"testing"
)

func TestProductionSeedCoverage(t *testing.T) {
	raw, err := os.ReadFile("../../db/seeds/prod/help-catalog.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var seed Seed
	if err = json.Unmarshal(raw, &seed); err != nil {
		t.Fatal(err)
	}
	if err = seed.Validate(); err != nil {
		t.Fatal(err)
	}
	if seed.Profile != "prod" {
		t.Fatal("wrong profile")
	}
	coverage := map[string]bool{}
	for _, topic := range seed.Topics {
		for _, intent := range topic.Intents {
			coverage[intent] = true
		}
	}
	for _, intent := range []string{"help.identity", "help.capabilities", "help.limitations", "help.learning_process", "help.platform", "help.feature_usage", "help.availability"} {
		if !coverage[intent] {
			t.Errorf("missing intent %s", intent)
		}
	}
	for _, article := range seed.Articles {
		langs := map[string]bool{}
		for _, tr := range article.Translations {
			langs[tr.Locale] = true
		}
		for _, locale := range Locales() {
			if !langs[locale] {
				t.Errorf("missing %s in %s", locale, article.Topic)
			}
		}
	}
}
