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
WITH RECURSIVE category_source AS (
 SELECT id AS category_id,draft_revision_id AS revision_id FROM help_category WHERE $4::boolean
 UNION ALL
 SELECT rc.category_id,rc.revision_id FROM help_catalog_state s
 JOIN help_release_category rc ON rc.release_id=s.active_release_id WHERE s.id AND NOT $4::boolean
), topic_source AS (
 SELECT id AS topic_id,draft_revision_id AS revision_id FROM help_topic WHERE $4::boolean
 UNION ALL
 SELECT rt.topic_id,rt.revision_id FROM help_catalog_state s
 JOIN help_release_topic rt ON rt.release_id=s.active_release_id WHERE s.id AND NOT $4::boolean
), article_source AS (
 SELECT id AS article_id,draft_revision_id AS revision_id FROM help_article WHERE $4::boolean
 UNION ALL
 SELECT ra.article_id,ra.revision_id FROM help_catalog_state s
 JOIN help_release_article ra ON ra.release_id=s.active_release_id WHERE s.id AND NOT $4::boolean
), active_category AS (
 SELECT c.id, ARRAY[c.id] AS ancestry
 FROM category_source rc
 JOIN help_category_revision cr ON cr.id=rc.revision_id
 JOIN help_category c ON c.id=rc.category_id
 WHERE cr.status='ACTIVE' AND cr.parent_id IS NULL
 UNION ALL
 SELECT c.id, ac.ancestry||c.id
 FROM active_category ac
 JOIN category_source rc ON true
 JOIN help_category_revision cr ON cr.id=rc.revision_id AND cr.parent_id=ac.id
 JOIN help_category c ON c.id=rc.category_id
 WHERE cr.status='ACTIVE' AND cardinality(ac.ancestry)<16 AND NOT c.id=ANY(ac.ancestry)
)
SELECT t.id::text, t.code, tr.id::text, tr.version, tr.sort_order,
       name.locale, name.title, name.description, links.bindings
FROM topic_source rt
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
WHERE tr.status='ACTIVE' AND tr.visibility='PUBLIC'
AND t.code LIKE 'actor.capabilities.%'
AND EXISTS (
 SELECT 1 FROM article_source ra JOIN help_article a ON a.id=ra.article_id
 JOIN help_article_revision ar ON ar.id=ra.revision_id
 WHERE a.topic_id=t.id AND ar.status='ACTIVE'
 AND ar.visibility='PUBLIC' AND ar.actor_type='' AND cardinality(ar.audience_roles)=0
 AND NOT EXISTS(SELECT 1 FROM help_article_condition c WHERE c.revision_id=ar.id)
)
ORDER BY tr.sort_order,t.code LIMIT $3
`

func (s Store) ProjectCapabilities(ctx context.Context, req domain.CapabilityLookup) (domain.CapabilityProjection, error) {
	return s.projectCapabilities(ctx, req, false)
}

func (s Store) ProjectCapabilityDraft(ctx context.Context, in domain.CapabilityPreviewRequest) (domain.CapabilityPreviewInput, error) {
	if !in.Valid() {
		return domain.CapabilityPreviewInput{}, domain.ErrInvalid
	}
	req := domain.CapabilityLookup{ActorType: "teacher", Locale: in.Locale, ExpectedRelease: in.ExpectedDraftVersion}
	out, err := s.projectCapabilities(ctx, req, true)
	if err != nil {
		return domain.CapabilityPreviewInput{}, err
	}
	if out.Truncated {
		return domain.CapabilityPreviewInput{}, domain.ErrInvalid
	}
	return domain.CapabilityPreviewInput{DraftVersion: in.ExpectedDraftVersion, Locale: in.Locale, Items: out.Items}, nil
}

// The coordinate in req is a draft version only for the private draft path.
// Never return that intermediate projection as a published-release DTO.
func (s Store) projectCapabilities(ctx context.Context, req domain.CapabilityLookup, draft bool) (domain.CapabilityProjection, error) {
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
	coordinate := status.Release
	if draft {
		coordinate = status.DraftVersion
	}
	if coordinate != req.ExpectedRelease {
		return out, domain.ErrConflict
	}
	if draft {
		if err = validateDraft(ctx, tx); err != nil {
			return out, err
		}
		if err = s.validateRegistryForRelease(ctx, tx, 0); err != nil {
			return out, err
		}
	}
	out = domain.CapabilityProjection{SchemaVersion: domain.CapabilityProjectionVersion,
		Release: coordinate, ActorType: req.ActorType, RequestedLocale: req.Locale,
		Items: []domain.CapabilityTopicItem{}}
	rows, err := tx.Query(ctx, capabilityProjectionSQL, req.ActorType, domain.LocaleOrder(req.Locale), domain.CapabilityProjectionLimit+1, draft)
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
