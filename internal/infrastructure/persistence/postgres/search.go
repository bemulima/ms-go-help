package postgres

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
)

// Authorization precedes ranking, pagination and metadata projection. No
// restricted article or topic can be inferred from result counts or aliases.
const allowedSQL = `
WITH RECURSIVE visible_category AS (
 SELECT c.id,c.code,ARRAY[c.id] AS ancestry,ARRAY[c.code] AS codes
 FROM help_catalog_state s JOIN help_release_category rc ON rc.release_id=s.active_release_id
 JOIN help_category_revision cr ON cr.id=rc.revision_id JOIN help_category c ON c.id=rc.category_id
 WHERE s.id AND cr.status='ACTIVE' AND cr.parent_id IS NULL
 UNION ALL
 SELECT c.id,c.code,vc.ancestry||c.id,vc.codes||c.code FROM visible_category vc
 JOIN help_catalog_state s ON s.id JOIN help_release_category rc ON rc.release_id=s.active_release_id
 JOIN help_category_revision cr ON cr.id=rc.revision_id AND cr.parent_id=vc.id
 JOIN help_category c ON c.id=rc.category_id
 WHERE cr.status='ACTIVE' AND cardinality(vc.ancestry)<16 AND NOT c.id=ANY(vc.ancestry)
),
allowed AS (
 SELECT a.id,ar.id AS revision_id,ar.version,rel.version AS release,t.code AS topic_code,a.variant_code,
 vc.code AS category_code, tr.locale,tr.title,tr.summary,tr.content,tr.content_format,tr.steps,tr.links,
 ar.priority,ar.visibility,ar.actor_type,tp.id AS topic_revision_id,
 CASE WHEN $4<>'' AND t.code=$4 THEN 1000
 WHEN $7='' THEN 100
 WHEN t.code=$8 THEN 1000
 WHEN EXISTS(SELECT 1 FROM help_topic_alias x WHERE x.topic_revision_id=tp.id AND x.locale=ANY($6::text[]) AND x.normalized_alias=$8) THEN 900
 WHEN lower(tr.title)=$8 THEN 800
 WHEN to_tsvector('simple'::regconfig,tr.title||' '||tr.summary||' '||tr.content) @@ plainto_tsquery('simple'::regconfig,$7) THEN 500
 WHEN EXISTS(SELECT 1 FROM help_topic_translation x WHERE x.revision_id=tp.id AND x.locale=ANY($6::text[]) AND to_tsvector('simple'::regconfig,x.title||' '||x.description) @@ plainto_tsquery('simple'::regconfig,$7)) THEN 450
 WHEN strpos(lower(tr.title||' '||tr.summary),$8)>0 OR strpos(t.code,$8)>0 THEN 300
 ELSE 0 END AS score
 FROM help_catalog_state s JOIN help_catalog_release rel ON rel.id=s.active_release_id
 JOIN help_release_article ra ON ra.release_id=rel.id JOIN help_article a ON a.id=ra.article_id
 JOIN help_article_revision ar ON ar.id=ra.revision_id JOIN help_topic t ON t.id=a.topic_id
 JOIN help_release_topic rt ON rt.release_id=rel.id AND rt.topic_id=t.id JOIN help_topic_revision tp ON tp.id=rt.revision_id
 JOIN visible_category vc ON vc.id=tp.category_id
 JOIN LATERAL (
 SELECT * FROM help_article_translation x WHERE x.revision_id=ar.id AND x.locale=ANY($6::text[])
 ORDER BY array_position($6::text[],x.locale) LIMIT 1
 ) tr ON true
 WHERE s.id AND ar.status='ACTIVE' AND tp.status='ACTIVE'
 AND ($1 OR tp.visibility='PUBLIC')
 AND (tp.visibility<>'RESTRICTED' OR ar.visibility='RESTRICTED')
 AND (ar.visibility='PUBLIC' OR $1)
 AND (ar.actor_type='' OR ar.actor_type=$2)
 AND (cardinality(ar.audience_roles)=0 OR ar.audience_roles && $3::text[])
 AND (ar.visibility<>'RESTRICTED' OR ar.audience_roles && $3::text[])
 AND ($4='' OR t.code=$4)
 AND ($5='' OR a.id=NULLIF($5,'')::uuid)
 AND ($9='' OR $9=ANY(vc.codes))
 AND ($10='' OR EXISTS(SELECT 1 FROM help_topic_intent i WHERE i.topic_revision_id=tp.id AND i.intent_code=$10))
 AND NOT EXISTS(SELECT 1 FROM help_article_condition c WHERE c.revision_id=ar.id AND NOT ((c.condition_type||':'||(c.condition_value #>> '{}'))=ANY($11::text[])))
 AND NOT EXISTS(SELECT 1 FROM help_topic_capability c WHERE c.topic_revision_id=tp.id AND c.required AND (c.actor_type<>$2 OR NOT (('CAPABILITY:'||c.capability_code)=ANY($11::text[]))))
)
`
const searchSQL = allowedSQL + `
SELECT id::text,revision_id::text,version,release,topic_code,variant_code,locale,title,summary,content,content_format,steps,links,category_code,score
FROM allowed WHERE score>0
ORDER BY score DESC,topic_code, (actor_type<>'') DESC,(visibility='RESTRICTED') DESC,priority DESC,variant_code,id
LIMIT $12 OFFSET $13
`

func (s Store) SearchPublished(ctx context.Context, scope domain.AccessScope, in domain.ReadRequest) (domain.SearchResult, error) {
	var out domain.SearchResult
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
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	out.SchemaVersion = "help.search.v1"
	out.Matches = []domain.Match{}
	var st domain.CatalogStatus
	if err = tx.QueryRow(ctx, stateSQL).Scan(&st.DraftVersion, &st.Release); err != nil {
		return domain.SearchResult{}, err
	}
	out.Release = st.Release
	if in.ExpectedRelease > 0 && in.ExpectedRelease != st.Release {
		return domain.SearchResult{}, domain.ErrConflict
	}
	rows, err := tx.Query(ctx, searchSQL, scope.Subject != "", scope.ActorType, array(scope.Roles), in.TopicCode, in.ArticleID, domain.LocaleOrder(in.Locale), in.Query, domain.NormalizeAlias(in.Query), in.CategoryCode, in.Intent, scope.ConditionKeys(), in.Limit+1, in.Offset)
	if err != nil {
		return domain.SearchResult{}, err
	}
	for rows.Next() {
		m := domain.Match{Article: domain.Article{RequestedLocale: in.Locale}}
		if err = rows.Scan(&m.ID, &m.RevisionID, &m.Version, &m.Release, &m.TopicCode, &m.Variant, &m.Locale, &m.Title, &m.Summary, &m.Content, &m.Format, &m.Steps, &m.Links, &m.CategoryCode, &m.Score); err != nil {
			rows.Close()
			return domain.SearchResult{}, err
		}
		m.Fallback = m.Locale != in.Locale
		if len(out.Matches) == in.Limit {
			out.Truncated = true
			break
		}
		out.Matches = append(out.Matches, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.SearchResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.SearchResult{}, err
	}
	return out, nil
}
