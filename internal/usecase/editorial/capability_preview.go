package editorial

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
)

func (s Service) PreviewCapabilities(ctx context.Context, p domain.Principal, in domain.CapabilityPreviewRequest, renderer domain.CapabilityPreviewRenderer) (domain.CapabilityPreviewResult, error) {
	var out domain.CapabilityPreviewResult
	if err := s.require(ctx, p, "help.catalog.preview"); err != nil {
		return out, err
	}
	if !in.Valid() {
		return out, domain.ErrInvalid
	}
	reader, ok := s.Store.(domain.CapabilityDraftReader)
	if !ok || renderer == nil {
		return out, domain.ErrUnavailable
	}
	draft, err := reader.ProjectCapabilityDraft(ctx, in)
	if err != nil {
		return out, err
	}
	if !draft.Valid() || draft.DraftVersion != in.ExpectedDraftVersion || draft.Locale != in.Locale {
		return out, domain.ErrUnavailable
	}
	out, err = renderer.RenderCapabilityPreview(ctx, draft)
	if err != nil || !out.ValidFor(draft) {
		return domain.CapabilityPreviewResult{}, domain.ErrUnavailable
	}
	return out, nil
}
