package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
)

func TestCAP77PublishedCapabilityProjectionAndRollback(t *testing.T) {
	pool, ctx := testPool(t)
	store := Store{Pool: pool, Registry: cap77RegistryFixture{}}
	principal := domain.Principal{ID: uuid.NewString()}
	var version int64
	edit := func(e domain.Edit) domain.Receipt {
		t.Helper()
		e.Metadata = domain.Metadata{ExpectedDraftVersion: version, IdempotencyKey: uuid.NewString()}
		r, err := store.ApplyEdit(ctx, principal, e)
		if err != nil {
			t.Fatal(err)
		}
		version = r.DraftVersion
		return r
	}
	publish := func(expected, rollback int64) domain.Receipt {
		t.Helper()
		r, err := store.PublishCatalog(ctx, principal, domain.Publish{Metadata: domain.Metadata{
			ExpectedDraftVersion: version, IdempotencyKey: uuid.NewString()},
			ExpectedRelease: expected, RollbackVersion: rollback})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	names := func(title string) []domain.NameTranslation {
		out := []domain.NameTranslation{}
		for _, locale := range domain.Locales() {
			out = append(out, domain.NameTranslation{Locale: locale, Title: title})
		}
		return out
	}
	c := edit(domain.Edit{Category: &domain.CategoryDraft{Code: "actor_capabilities", Status: "ACTIVE", Translations: names("Capabilities")}})
	topic := domain.TopicDraft{Code: "actor.capabilities.learning_path", CategoryID: c.ID,
		Status: "ACTIVE", Visibility: "PUBLIC", Translations: names("Learning path"),
		Capabilities: []domain.Capability{{ActorType: "teacher", Code: "learning_path.create", Required: true}}}
	r := edit(domain.Edit{Topic: &topic})
	topic.ID, topic.ExpectedRevision = r.ID, r.Revision
	edit(domain.Edit{Article: &domain.ArticleDraft{TopicID: topic.ID, Variant: "default",
		Visibility: "PUBLIC", Status: "ACTIVE", Translations: []domain.ContentTranslation{
			{Locale: "ru", Title: "Path", Content: "Description", Format: "plain"}}}})
	first := publish(0, 0)
	req := domain.CapabilityLookup{ActorType: "teacher", Locale: "ky", ExpectedRelease: first.Release}
	project := func(title string, rev int64) {
		t.Helper()
		got, err := store.ProjectCapabilities(ctx, req)
		if err != nil || !got.ValidFor(req) || len(got.Items) != 1 ||
			got.Items[0].Title != title || got.Items[0].Revision != rev || got.Items[0].Fallback {
			t.Fatalf("projection: %+v, %v", got, err)
		}
	}
	project("Learning path", 1)
	guest, err := store.SearchPublished(ctx, domain.AccessScope{}, domain.ReadRequest{Locale: "ru", TopicCode: topic.Code})
	if err != nil || len(guest.Matches) != 0 {
		t.Fatal("ordinary required-capability ACL was bypassed")
	}
	topic.Translations = names("New plan")
	topic.Translations[0].Description = "Saved draft description"
	topic.SortOrder = 20
	edit(domain.Edit{Topic: &topic})
	project("Learning path", 1)
	draft, err := store.ProjectCapabilityDraft(ctx, domain.CapabilityPreviewRequest{ExpectedDraftVersion: version, Locale: "ru"})
	if err != nil || !draft.Valid() || len(draft.Items) != 1 || draft.Items[0].Title != "New plan" ||
		draft.Items[0].SortOrder != 20 || draft.Items[0].Description != "Saved draft description" {
		t.Fatalf("draft preview projection: %+v %v", draft, err)
	}
	if _, err := store.ProjectCapabilityDraft(ctx, domain.CapabilityPreviewRequest{ExpectedDraftVersion: version - 1, Locale: "ru"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale draft: %v", err)
	}
	project("Learning path", 1)
	second := publish(first.Release, 0)
	if _, err = store.ProjectCapabilities(ctx, req); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale release: %v", err)
	}
	req.ExpectedRelease = second.Release
	project("New plan", 2)
	rollback := publish(second.Release, first.Release)
	req.ExpectedRelease = rollback.Release
	project("Learning path", 1)
	// Both topics are independently valid, but their actor/code binding
	// cannot be published twice. Editing must not alter the current release.
	duplicate := topic
	duplicate.ID, duplicate.ExpectedRevision = "", 0
	duplicate.Code = "actor.capabilities.duplicate_path"
	duplicate.Translations = names("Duplicate path")
	dup := edit(domain.Edit{Topic: &duplicate})
	edit(domain.Edit{Article: &domain.ArticleDraft{TopicID: dup.ID, Variant: "default",
		Visibility: "PUBLIC", Status: "ACTIVE", Translations: []domain.ContentTranslation{
			{Locale: "ru", Title: "Path", Content: "Description", Format: "plain"}}}})
	if _, err := store.ValidateDraft(ctx); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("duplicate capability validation: %v", err)
	}
	if _, err := store.PublishCatalog(ctx, principal, domain.Publish{
		Metadata:        domain.Metadata{ExpectedDraftVersion: version, IdempotencyKey: uuid.NewString()},
		ExpectedRelease: rollback.Release,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("duplicate capability publication: %v", err)
	}
	project("Learning path", 1)
	req.ActorType = "mentor"
	got, err := store.ProjectCapabilities(ctx, req)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("wrong actor: %+v %v", got, err)
	}
}

type cap77RegistryFixture struct{}

func (cap77RegistryFixture) ReadActorRegistry(context.Context) (domain.ActorRegistry, error) {
	return domain.ActorRegistry{RegistryVersion: "teacher.capabilities.v2", ActorType: "teacher", PolicyRelease: 1,
		Entries: []domain.RegistryEntry{{Code: "learning_path.create", Owner: "LearningPlanner", Mode: "CONFIRM", Configured: true}}}, nil
}
