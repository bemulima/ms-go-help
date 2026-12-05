package resolution

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type Service struct{ Store domain.CatalogReader }

// ScopeProvider is implemented by transport admission adapters only after
// independent current identity and owner authorization checks. Public calls
// deliberately use the empty scope; a failed credential never downgrades.
type ScopeProvider interface {
	CurrentScope(context.Context) (domain.AccessScope, error)
}

func (s Service) Search(ctx context.Context, provider ScopeProvider, in domain.ReadRequest) (domain.SearchResult, error) {
	in, err := in.Normalized()
	if err != nil {
		return domain.SearchResult{}, err
	}
	if s.Store == nil {
		return domain.SearchResult{}, domain.ErrUnavailable
	}
	scope := domain.AccessScope{}
	if provider != nil {
		scope, err = provider.CurrentScope(ctx)
		if err != nil {
			return domain.SearchResult{}, err
		}
		if scope.Subject == "" {
			return domain.SearchResult{}, domain.ErrForbidden
		}
	}
	if err = scope.Validate(); err != nil {
		return domain.SearchResult{}, err
	}
	return s.Store.SearchPublished(ctx, scope, in)
}
func (s Service) Resolve(ctx context.Context, p ScopeProvider, in domain.ReadRequest) (domain.Resolution, error) {
	if in.Intent == "" || in.ArticleID == "" && in.TopicCode == "" && in.Query == "" {
		return domain.Resolution{}, domain.ErrInvalid
	}
	// Caller-selected small limits cannot hide equally ranked topics.
	in.Limit = 20
	in.Offset = 0
	r, err := s.Search(ctx, p, in)
	if err != nil {
		return domain.Resolution{}, err
	}
	return domain.ResolveResult(r, in.Intent), nil
}
