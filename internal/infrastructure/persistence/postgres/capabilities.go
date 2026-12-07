package postgres

import (
	"context"
	"encoding/json"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
)

// This projection exposes only explicitly public descriptive topic metadata
// from the CAP namespace. It never returns article bodies, audience conditions,
// role facts or student data. The ordinary article ACL (including required
// capability checks) remains unchanged.
const capabilityProjectionSQL = `
WITH RECURSIVE active_category AS (
 SELECT c.id, ARRAY[c.id] AS ancestry
 FROM help_catalog_state s
 JOIN help_release_category rc ON rc.release_id=s.active_release_id
 JOIN help_category_revision cr ON cr.id=rc.revision_id
 JOIN help_category c ON c.id=rc.category_id
 WHERE s.id AND cr.status='ACTIVE' AND cr.parent_id IS NULL
 UNION ALL
 SELECT c.id, ac.ancestry||c.id
 FROM active_category ac
 JOIN help_catalog_state s ON s.id
 JOIN help_release_category rc ON rc.release_id=s.active_release_id
 JOIN help_category_revision cr ON cr.id=rc.revision_id AND cr.parent_id=ac.id
 JOIN help_category c ON c.id=rc.category_id
 WHERE cr.status='ACTIVE' AND cardinality(ac.ancestry)<16 AND NOT c.id=ANY(ac.ancestry)
)
SELECT t.id::text, t.code, tr.id::text, tr.version, tr.sort_order,
       name.locale, name.title, name.description, links.bindings
FROM help_catalog_state s
JOIN help_release_topic rt ON rt.release_id=s.active_release_id
JOIN help_topic t ON t.id=rt.topic_id
JOIN help_topic_revision tr ON tr.id=rt.revision_id
JOIN active_category ac ON ac.id=tr.category_id
JOIN LATERAL (
 SELECT x.locale,x.title,x.description FROM help_topic_translation x
 WHERE x.revision_id=tr.id AND x.locale=ANY($2::text[])
 ORDER BY array_position($2::text[],x.locale) LIMIT 1
) name ON true
JOIN LATERAL (
 SELECT jsonb_agg(jsonb_build_object('actor_type', c.actor_type,
   'code', c.capability_code, 'required', c.required) ORDER BY c.capability_code) AS bindings
 FROM help_topic_capability c WHERE c.topic_revision_id=tr.id AND c.actor_type=$1
) links ON links.bindings IS NOT NULL
WHERE s.id AND tr.status='ACTIVE' AND tr.visibility='PUBLIC'
AND t.code LIKE 'actor.capabilities.%'
AND EXISTS (
 SELECT 1 FROM help_release_article ra JOIN help_article a ON a.id=ra.article_id
 JOIN help_article_revision ar ON ar.id=ra.revision_id
 WHERE ra.release_id=s.active_release_id AND a.topic_id=t.id AND ar.status='ACTIVE'
 AND ar.visibility='PUBLIC' AND ar.actor_type='' AND cardinality(ar.audience_roles)=0
 AND NOT EXISTS(SELECT 1 FROM help_article_condition c WHERE c.revision_id=ar.id)
)
ORDER BY tr.sort_order,t.code LIMIT $3
`

func (s Store) ProjectCapabilities(ctx context.Context, req domain.CapabilityLookup) (domain.CapabilityProjection, error) {
	var out domain.CapabilityProjection
	if !req.Valid() {
		return out, domain.ErrInvalid
	}
	if s.Pool == nil {
		return out, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var status domain.CatalogStatus
	if err = tx.QueryRow(ctx, stateSQL).Scan(&status.DraftVersion, &status.Release); err != nil {
		return out, err
	}
	if status.Release != req.ExpectedRelease {
		return out, domain.ErrConflict
	}
	out = domain.CapabilityProjection{SchemaVersion: domain.CapabilityProjectionVersion,
		Release: status.Release, ActorType: req.ActorType, RequestedLocale: req.Locale,
		Items: []domain.CapabilityTopicItem{}}
	rows, err := tx.Query(ctx, capabilityProjectionSQL, req.ActorType, domain.LocaleOrder(req.Locale), domain.CapabilityProjectionLimit+1)
	if err != nil {
		return domain.CapabilityProjection{}, err
	}
	for rows.Next() {
		if len(out.Items) == domain.CapabilityProjectionLimit {
			out.Truncated = true
			break
		}
		var item domain.CapabilityTopicItem
		var raw []byte
		if err = rows.Scan(&item.TopicID, &item.TopicCode, &item.RevisionID, &item.Revision,
			&item.SortOrder, &item.Locale, &item.Title, &item.Description, &raw); err != nil {
			rows.Close()
			return domain.CapabilityProjection{}, err
		}
		if err = json.Unmarshal(raw, &item.Bindings); err != nil {
			rows.Close()
			return domain.CapabilityProjection{}, err
		}
		item.Fallback = item.Locale != req.Locale
		out.Items = append(out.Items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.CapabilityProjection{}, err
	}
	if !out.ValidFor(req) {
		return domain.CapabilityProjection{}, domain.ErrUnavailable
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.CapabilityProjection{}, err
	}
	return out, nil
}
