package domain

import "testing"

func TestEditRejectsPublicConditionsAndUnsafeLinks(t *testing.T) {
	e := Edit{Metadata: Metadata{IdempotencyKey: "x"}, Article: &ArticleDraft{TopicID: "00000000-0000-0000-0000-000000000001", Variant: "general", Status: "ACTIVE", Visibility: "PUBLIC", Translations: []ContentTranslation{{Locale: "ru", Title: "Help", Content: "Text", Format: "plain"}}}}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Article.Conditions = []Condition{{Type: "ROLE", Value: "student"}}
	if e.Validate() == nil {
		t.Fatal("public conditional article accepted")
	}
	e.Article.Conditions = nil
	e.Article.Translations[0].Links = []Link{{Label: "unsafe", Path: "//attacker.example"}}
	if e.Validate() == nil {
		t.Fatal("external link accepted")
	}
}
func TestAliasNormalization(t *testing.T) {
	if got := NormalizeAlias("  ЗАБЫЛ   Пароль "); got != "забыл пароль" {
		t.Fatal(got)
	}
}
