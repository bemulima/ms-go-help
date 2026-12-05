package postgres

import (
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
)

func TestSearchScopeAliasAndReleasePin(t *testing.T) {
	pool, ctx := testPool(t)
	s := Store{Pool: pool}
	p := domain.Principal{ID: uuid.NewString()}
	meta := func(v int64, k string) domain.Metadata {
		return domain.Metadata{ExpectedDraftVersion: v, IdempotencyKey: k}
	}
	c, err := s.ApplyEdit(ctx, p, domain.Edit{Metadata: meta(0, "c"), Category: &domain.CategoryDraft{Code: "auth", Status: "ACTIVE", Translations: []domain.NameTranslation{{Locale: "ru", Title: "Auth"}}}})
	if err != nil {
		t.Fatal(err)
	}
	tp, err := s.ApplyEdit(ctx, p, domain.Edit{Metadata: meta(1, "t"), Topic: &domain.TopicDraft{Code: "auth.password_reset", CategoryID: c.ID, Status: "ACTIVE", Visibility: "PUBLIC", Translations: []domain.NameTranslation{{Locale: "ru", Title: "Пароль"}}, Aliases: []domain.Alias{{Locale: "ru", Value: "Забыл пароль"}}, Intents: []string{"help.feature_usage"}}})
	if err != nil {
		t.Fatal(err)
	}
	for i, visibility := range []string{"PUBLIC", "RESTRICTED"} {
		d := domain.ArticleDraft{TopicID: tp.ID, Variant: "general", Status: "ACTIVE", Visibility: visibility, Translations: []domain.ContentTranslation{{Locale: "ru", Title: "Пароль", Content: "Public", Format: "plain"}}}
		if i == 1 {
			d.Variant = "admin"
			d.AudienceRoles = []string{"admin"}
			d.Translations[0].Content = "Restricted"
		}
		if _, err = s.ApplyEdit(ctx, p, domain.Edit{Metadata: meta(int64(2+i), d.Variant), Article: &d}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.PublishCatalog(ctx, p, domain.Publish{Metadata: meta(4, "pub")}); err != nil {
		t.Fatal(err)
	}
	req := domain.ReadRequest{Locale: "ru", Query: "ЗАБЫЛ пароль", Intent: "help.feature_usage"}
	r, err := s.SearchPublished(ctx, domain.AccessScope{}, req)
	if err != nil || len(r.Matches) != 1 || r.Matches[0].Content != "Public" || r.Matches[0].Score != 900 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = s.SearchPublished(ctx, domain.AccessScope{Subject: p.ID, Roles: []string{"admin"}}, req)
	if err != nil || len(r.Matches) != 2 || r.Matches[0].Content != "Restricted" {
		t.Fatalf("%+v %v", r, err)
	}
	req.ExpectedRelease = 2
	if _, err = s.SearchPublished(ctx, domain.AccessScope{}, req); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("release mismatch=%v", err)
	}
}
