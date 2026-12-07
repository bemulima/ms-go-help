package resolution

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
)

func (s Service) Capabilities(ctx context.Context, req domain.CapabilityLookup) (domain.CapabilityProjection, error) {
	if !req.Valid() {
		return domain.CapabilityProjection{}, domain.ErrInvalid
	}
	store, ok := s.Store.(domain.CapabilityProjectionReader)
	if !ok {
		return domain.CapabilityProjection{}, domain.ErrUnavailable
	}
	out, err := store.ProjectCapabilities(ctx, req)
	if err != nil {
		return domain.CapabilityProjection{}, err
	}
	if !out.ValidFor(req) {
		return domain.CapabilityProjection{}, domain.ErrUnavailable
	}
	return out, nil
}
