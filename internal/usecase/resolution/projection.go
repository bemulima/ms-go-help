package resolution

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
)

func (s Service) Project(ctx context.Context, p ScopeProvider, in domain.ReadRequest, kind, code string) (domain.CatalogProjection, error) {
	in, err := in.Normalized()
	if err != nil {
		return domain.CatalogProjection{}, err
	}
	if (kind != "categories" && kind != "topics" && kind != "related") || code != "" && !domain.ValidCode(code) || kind == "related" && code == "" {
		return domain.CatalogProjection{}, domain.ErrInvalid
	}
	store, ok := s.Store.(domain.ProjectionReader)
	if !ok {
		return domain.CatalogProjection{}, domain.ErrUnavailable
	}
	scope := domain.AccessScope{}
	if p != nil {
		scope, err = p.CurrentScope(ctx)
		if err != nil {
			return domain.CatalogProjection{}, err
		}
		if scope.Subject == "" {
			return domain.CatalogProjection{}, domain.ErrForbidden
		}
	}
	if err = scope.Validate(); err != nil {
		return domain.CatalogProjection{}, err
	}
	return store.ProjectPublished(ctx, scope, in, kind, code)
}
