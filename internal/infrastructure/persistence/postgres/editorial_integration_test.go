package postgres

import (
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
)

func TestEditPublishReplayAndSnapshot(t *testing.T) {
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
	tp, err := s.ApplyEdit(ctx, p, domain.Edit{Metadata: meta(1, "t"), Topic: &domain.TopicDraft{Code: "auth.password_reset", CategoryID: c.ID, Status: "ACTIVE", Visibility: "PUBLIC", Translations: []domain.NameTranslation{{Locale: "ru", Title: "Password"}}}})
	if err != nil {
		t.Fatal(err)
	}
	d := domain.ArticleDraft{TopicID: tp.ID, Variant: "general", Status: "ACTIVE", Visibility: "PUBLIC", Translations: []domain.ContentTranslation{{Locale: "ru", Title: "Password", Content: "Old", Format: "plain"}}}
	e := domain.Edit{Metadata: meta(2, "a"), Article: &d}
	a, err := s.ApplyEdit(ctx, p, e)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.ApplyEdit(ctx, p, e)
	if err != nil || replay != a {
		t.Fatalf("replay=%+v err=%v", replay, err)
	}
	if _, err = s.GetPublicArticle(ctx, a.ID, "ru"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("draft leaked: %v", err)
	}
	pub := domain.Publish{Metadata: meta(3, "p1")}
	r, err := s.PublishCatalog(ctx, p, pub)
	if err != nil || r.Release != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	d.ID = a.ID
	d.ExpectedRevision = 1
	d.Translations[0].Content = "New"
	if _, err = s.ApplyEdit(ctx, p, domain.Edit{Metadata: meta(3, "a2"), Article: &d}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPublicArticle(ctx, a.ID, "ru")
	if err != nil || got.Content != "Old" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = s.PublishCatalog(ctx, p, domain.Publish{Metadata: meta(4, "stale"), ExpectedRelease: 0}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale=%v", err)
	}
	if _, err = s.PublishCatalog(ctx, p, domain.Publish{Metadata: meta(4, "p2"), ExpectedRelease: 1}); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetPublicArticle(ctx, a.ID, "ru")
	if err != nil || got.Content != "New" || got.Release != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = s.PublishCatalog(ctx, p, domain.Publish{Metadata: meta(4, "rollback"), ExpectedRelease: 2, RollbackVersion: 1}); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetPublicArticle(ctx, a.ID, "ru")
	if err != nil || got.Content != "Old" || got.Release != 3 {
		t.Fatalf("%+v %v", got, err)
	}
}
