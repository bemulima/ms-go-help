package postgres

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool     *pgxpool.Pool
	Registry domain.ActorRegistryReader
}

func (s Store) GetPublicArticle(ctx context.Context, id, locale string) (domain.Article, error) {
	if !domain.ValidID(id) {
		return domain.Article{}, domain.ErrInvalid
	}
	result, err := s.SearchPublished(ctx, domain.AccessScope{}, domain.ReadRequest{ArticleID: id, Locale: locale, Limit: 1})
	if err != nil {
		return domain.Article{}, err
	}
	if len(result.Matches) != 1 {
		return domain.Article{}, domain.ErrNotFound
	}
	return result.Matches[0].Article, nil
}
