package postgres

import (
	"context"
	"errors"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct { Pool *pgxpool.Pool }

// A single SQL statement pins the active manifest and localization snapshot.
// No draft pointer or historical unverified content is read by this path.
const publicArticleSQL = `
WITH RECURSIVE visible_category AS (
    SELECT cr.category_id, ARRAY[cr.category_id] AS ancestry
    FROM help_catalog_state s
    JOIN help_release_category rc ON rc.release_id=s.active_release_id
    JOIN help_category_revision cr ON cr.id=rc.revision_id
    WHERE s.id AND cr.status='ACTIVE' AND cr.parent_id IS NULL
    UNION ALL
    SELECT cr.category_id, vc.ancestry||cr.category_id
    FROM visible_category vc
    JOIN help_catalog_state s ON s.id
    JOIN help_release_category rc ON rc.release_id=s.active_release_id
    JOIN help_category_revision cr ON cr.id=rc.revision_id AND cr.parent_id=vc.category_id
    WHERE cr.status='ACTIVE' AND NOT cr.category_id=ANY(vc.ancestry) AND cardinality(vc.ancestry)<16
)
SELECT a.id::text, ar.id::text, ar.version, rel.version, t.code, a.variant_code,
       tr.locale, tr.title, tr.summary, tr.content, tr.content_format, tr.steps, tr.links
FROM help_catalog_state s
JOIN help_catalog_release rel ON rel.id=s.active_release_id
JOIN help_release_article ra ON ra.release_id=rel.id
JOIN help_article a ON a.id=ra.article_id
JOIN help_article_revision ar ON ar.id=ra.revision_id
JOIN help_topic t ON t.id=a.topic_id
JOIN help_release_topic rt ON rt.release_id=rel.id AND rt.topic_id=t.id
JOIN help_topic_revision tp ON tp.id=rt.revision_id
JOIN visible_category vc ON vc.category_id=tp.category_id
JOIN LATERAL (
    SELECT * FROM help_article_translation x
    WHERE x.revision_id=ar.id AND x.locale=ANY($2::text[])
    ORDER BY array_position($2::text[],x.locale) LIMIT 1
) tr ON true
WHERE s.id AND a.id=$1::uuid
AND ar.status='ACTIVE' AND ar.visibility='PUBLIC' AND ar.actor_type='' AND cardinality(ar.audience_roles)=0
AND tp.status='ACTIVE' AND tp.visibility='PUBLIC'
AND NOT EXISTS(SELECT 1 FROM help_article_condition c WHERE c.revision_id=ar.id)
AND NOT EXISTS(SELECT 1 FROM help_topic_capability c WHERE c.topic_revision_id=tp.id AND c.required)
`

func (s Store) GetPublicArticle(ctx context.Context, id, locale string) (domain.Article, error) {
	if s.Pool == nil { return domain.Article{}, domain.ErrUnavailable }
	if !domain.ValidLocale(locale) { return domain.Article{}, domain.ErrInvalid }
	a := domain.Article{RequestedLocale: locale}
	err := s.Pool.QueryRow(ctx, publicArticleSQL, id, domain.LocaleOrder(locale)).Scan(
		&a.ID,&a.RevisionID,&a.Version,&a.Release,&a.TopicCode,&a.Variant,
		&a.Locale,&a.Title,&a.Summary,&a.Content,&a.Format,&a.Steps,&a.Links,
	)
	if errors.Is(err, pgx.ErrNoRows) { return domain.Article{}, domain.ErrNotFound }
	if err != nil { return domain.Article{}, err }
	a.Fallback = a.Locale != locale
	return a,nil
}
