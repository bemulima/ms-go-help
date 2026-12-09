package editorial

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type cap77PreviewStore struct {
	domain.EditorialStore
	calls int
}

func (s *cap77PreviewStore) ProjectCapabilityDraft(_ context.Context, in domain.CapabilityPreviewRequest) (domain.CapabilityPreviewInput, error) {
	s.calls++
	return domain.CapabilityPreviewInput{DraftVersion: in.ExpectedDraftVersion, Locale: in.Locale, Items: []domain.CapabilityTopicItem{}}, nil
}

type cap77PreviewRenderer struct{ calls int }

func (r *cap77PreviewRenderer) RenderCapabilityPreview(_ context.Context, in domain.CapabilityPreviewInput) (domain.CapabilityPreviewResult, error) {
	r.calls++
	return domain.CapabilityPreviewResult{SchemaVersion: domain.CapabilityPreviewVersion, DraftVersion: in.DraftVersion,
		Locale: in.Locale, RegistryVersion: "teacher.capabilities.v2", PolicyRelease: 1, Simulated: true, Body: "Preview"}, nil
}
func TestCAP77PreviewPermissionAndPin(t *testing.T) {
	store := &cap77PreviewStore{}
	renderer := &cap77PreviewRenderer{}
	id := "00000000-0000-0000-0000-000000000001"
	in := domain.CapabilityPreviewRequest{ExpectedDraftVersion: 4, Locale: "ru"}
	p := domain.Principal{ID: id}
	session, err := domain.NewVerifiedSession(id, "student", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (Service{Store: store, Auth: session}).PreviewCapabilities(context.Background(), p, in, renderer); !errors.Is(err, domain.ErrForbidden) || store.calls != 0 || renderer.calls != 0 {
		t.Fatal("unauthorized preview reached owners")
	}
	session, err = domain.NewVerifiedSession(id, "admin", []string{"help.catalog.preview"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Service{Store: store, Auth: session}).PreviewCapabilities(context.Background(), p, in, renderer)
	if err != nil || !got.Simulated || got.DraftVersion != 4 || store.calls != 1 || renderer.calls != 1 {
		t.Fatalf("preview = %+v %v", got, err)
	}
}
