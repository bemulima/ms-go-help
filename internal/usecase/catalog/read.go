package catalog

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
)

type Reader struct{ Store domain.PublicReader }

func (r Reader) GetArticle(ctx context.Context, id, locale string) (domain.Article, error) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil || parsed.String() != id || !domain.ValidLocale(locale) {
		return domain.Article{}, domain.ErrInvalid
	}
	if r.Store == nil {
		return domain.Article{}, domain.ErrUnavailable
	}
	return r.Store.GetPublicArticle(ctx, id, locale)
}
