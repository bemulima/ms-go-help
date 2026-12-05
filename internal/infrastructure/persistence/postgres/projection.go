package postgres

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
)

const categoriesSQL = allowedSQL + `
, available_category AS (
 SELECT DISTINCT vc.id FROM visible_category vc
 JOIN visible_category leaf ON vc.id=ANY(leaf.ancestry)
 JOIN allowed a ON a.category_code=leaf.code WHERE a.score>0
)
SELECT c.id::text,c.code,COALESCE(p.code,''),tr.title,tr.description,tr.locale,cr.sort_order
FROM available_category a JOIN help_category c ON c.id=a.id
JOIN help_catalog_state s ON s.id JOIN help_release_category rc ON rc.release_id=s.active_release_id AND rc.category_id=c.id
JOIN help_category_revision cr ON cr.id=rc.revision_id
LEFT JOIN help_category p ON p.id=cr.parent_id
JOIN LATERAL(SELECT * FROM help_category_translation x WHERE x.revision_id=cr.id AND x.locale=ANY($6::text[]) ORDER BY array_position($6::text[],x.locale) LIMIT 1) tr ON true
WHERE ($14='' OR c.code=$14)
ORDER BY cr.sort_order,c.code LIMIT $12 OFFSET $13
`
const topicsSQL = allowedSQL + `
, available_topic AS (
 SELECT DISTINCT topic_code,category_code,topic_revision_id FROM allowed WHERE score>0
)
SELECT t.id::text,t.code,a.category_code,tr.title,tr.description,tr.locale,tp.sort_order
FROM available_topic a JOIN help_topic t ON t.code=a.topic_code JOIN help_topic_revision tp ON tp.id=a.topic_revision_id
JOIN LATERAL(SELECT * FROM help_topic_translation x WHERE x.revision_id=tp.id AND x.locale=ANY($6::text[]) ORDER BY array_position($6::text[],x.locale) LIMIT 1) tr ON true
WHERE ($14='' OR t.code=$14)
ORDER BY tp.sort_order,t.code LIMIT $12 OFFSET $13
`
const relatedSQL = allowedSQL + `
, available_topic AS (
 SELECT DISTINCT topic_code,category_code,topic_revision_id FROM allowed WHERE score>0
)
SELECT t.id::text,t.code,a.category_code,tr.title,tr.description,tr.locale,tp.sort_order
FROM available_topic source JOIN help_topic_relation rel ON rel.topic_revision_id=source.topic_revision_id
JOIN help_topic t ON t.id=rel.related_topic_id JOIN available_topic a ON a.topic_code=t.code JOIN help_topic_revision tp ON tp.id=a.topic_revision_id
JOIN LATERAL(SELECT * FROM help_topic_translation x WHERE x.revision_id=tp.id AND x.locale=ANY($6::text[]) ORDER BY array_position($6::text[],x.locale) LIMIT 1) tr ON true
WHERE source.topic_code=$14
GROUP BY t.id,t.code,a.category_code,tr.title,tr.description,tr.locale,tp.sort_order
ORDER BY tp.sort_order,t.code LIMIT $12 OFFSET $13
`

func (s Store) ProjectPublished(ctx context.Context, scope domain.AccessScope, in domain.ReadRequest, kind, code string) (domain.CatalogProjection, error) {
	var out domain.CatalogProjection
	if s.Pool == nil {
		return out, domain.ErrUnavailable
	}
	if err := scope.Validate(); err != nil {
		return out, err
	}
	in, err := in.Normalized()
	if err != nil {
		return out, err
	}
	query := categoriesSQL
	switch kind {
	case "categories":
	case "topics":
		query = topicsSQL
	case "related":
		query = relatedSQL
	default:
		return out, domain.ErrInvalid
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	out.SchemaVersion = "help.catalog-projection.v1"
	var st domain.CatalogStatus
	if err = tx.QueryRow(ctx, stateSQL).Scan(&st.DraftVersion, &st.Release); err != nil {
		return domain.CatalogProjection{}, err
	}
	out.Release = st.Release
	if in.ExpectedRelease > 0 && in.ExpectedRelease != st.Release {
		return domain.CatalogProjection{}, domain.ErrConflict
	}
	rows, err := tx.Query(ctx, query, scope.Subject != "", scope.ActorType, array(scope.Roles), in.TopicCode, in.ArticleID, domain.LocaleOrder(in.Locale), in.Query, domain.NormalizeAlias(in.Query), in.CategoryCode, in.Intent, scope.ConditionKeys(), in.Limit+1, in.Offset, code)
	if err != nil {
		return domain.CatalogProjection{}, err
	}
	if kind == "categories" {
		out.Categories = []domain.CategoryItem{}
		for rows.Next() {
			var v domain.CategoryItem
			if err = rows.Scan(&v.ID, &v.Code, &v.ParentCode, &v.Title, &v.Description, &v.Locale, &v.SortOrder); err != nil {
				rows.Close()
				return domain.CatalogProjection{}, err
			}
			if len(out.Categories) == in.Limit {
				out.Truncated = true
				break
			}
			out.Categories = append(out.Categories, v)
		}
	} else {
		out.Topics = []domain.TopicItem{}
		for rows.Next() {
			var v domain.TopicItem
			if err = rows.Scan(&v.ID, &v.Code, &v.CategoryCode, &v.Title, &v.Description, &v.Locale, &v.SortOrder); err != nil {
				rows.Close()
				return domain.CatalogProjection{}, err
			}
			if len(out.Topics) == in.Limit {
				out.Truncated = true
				break
			}
			out.Topics = append(out.Topics, v)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.CatalogProjection{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.CatalogProjection{}, err
	}
	return out, nil
}
