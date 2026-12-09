package postgres

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Validate complete graph from the same transactional snapshot as publication.
func validateDraft(ctx context.Context, tx pgx.Tx) error {
	const query = `
WITH RECURSIVE tree AS (
 SELECT c.id, r.status, ARRAY[c.id] AS ancestry FROM help_category c JOIN help_category_revision r ON r.id=c.draft_revision_id WHERE r.parent_id IS NULL
 UNION ALL
 SELECT c.id,r.status,tree.ancestry||c.id FROM tree JOIN help_category_revision r ON r.parent_id=tree.id JOIN help_category c ON c.draft_revision_id=r.id
 WHERE cardinality(tree.ancestry)<16 AND NOT c.id=ANY(tree.ancestry)
),
active_tree AS (
 SELECT c.id,ARRAY[c.id] AS ancestry FROM help_category c JOIN help_category_revision r ON r.id=c.draft_revision_id WHERE r.parent_id IS NULL AND r.status='ACTIVE'
 UNION ALL
 SELECT c.id,active_tree.ancestry||c.id FROM active_tree JOIN help_category_revision r ON r.parent_id=active_tree.id JOIN help_category c ON c.draft_revision_id=r.id
 WHERE r.status='ACTIVE' AND cardinality(active_tree.ancestry)<16 AND NOT c.id=ANY(active_tree.ancestry)
)
SELECT
 EXISTS(SELECT 1 FROM help_category c WHERE NOT EXISTS(SELECT 1 FROM tree WHERE id=c.id))
 OR EXISTS(SELECT 1 FROM help_category c JOIN help_category_revision r ON r.id=c.draft_revision_id WHERE r.status='ACTIVE' AND (NOT EXISTS(SELECT 1 FROM active_tree WHERE id=c.id) OR NOT EXISTS(SELECT 1 FROM help_category_translation WHERE revision_id=r.id)))
 OR EXISTS(SELECT 1 FROM help_topic t LEFT JOIN help_topic_revision r ON r.id=t.draft_revision_id WHERE r.id IS NULL OR (r.status='ACTIVE' AND (NOT EXISTS(SELECT 1 FROM active_tree WHERE id=r.category_id) OR NOT EXISTS(SELECT 1 FROM help_topic_translation WHERE revision_id=r.id))))
 OR EXISTS(SELECT 1 FROM help_article a LEFT JOIN help_article_revision r ON r.id=a.draft_revision_id LEFT JOIN help_topic t ON t.id=a.topic_id LEFT JOIN help_topic_revision tr ON tr.id=t.draft_revision_id WHERE r.id IS NULL OR (r.status='ACTIVE' AND (tr.status IS DISTINCT FROM 'ACTIVE' OR NOT EXISTS(SELECT 1 FROM help_article_translation WHERE revision_id=r.id))))
 OR EXISTS(SELECT 1 FROM help_topic t JOIN help_topic_revision r ON r.id=t.draft_revision_id
 WHERE t.code LIKE 'actor.capabilities.%' AND r.status='ACTIVE' AND (
 r.visibility<>'PUBLIC'
 OR NOT EXISTS(SELECT 1 FROM help_topic_capability c WHERE c.topic_revision_id=r.id)
 OR (SELECT count(*) FROM help_topic_translation x WHERE x.revision_id=r.id AND length(btrim(x.title)) BETWEEN 1 AND 120 AND length(x.description)<=400)<>7
 OR NOT EXISTS(SELECT 1 FROM help_article a JOIN help_article_revision ar ON ar.id=a.draft_revision_id
 WHERE a.topic_id=t.id AND ar.status='ACTIVE' AND ar.visibility='PUBLIC' AND ar.actor_type=''
 AND cardinality(ar.audience_roles)=0 AND NOT EXISTS(SELECT 1 FROM help_article_condition c WHERE c.revision_id=ar.id))))
 OR EXISTS(SELECT 1 FROM help_topic t JOIN help_topic_revision r ON r.id=t.draft_revision_id JOIN help_topic_relation rel ON rel.topic_revision_id=r.id JOIN help_topic other ON other.id=rel.related_topic_id LEFT JOIN help_topic_revision o ON o.id=other.draft_revision_id WHERE r.status='ACTIVE' AND o.status IS DISTINCT FROM 'ACTIVE')
`
	var invalid bool
	if err := tx.QueryRow(ctx, query).Scan(&invalid); err != nil {
		return err
	}
	if invalid {
		return domain.ErrInvalid
	}
	return nil
}
func (s Store) PublishCatalog(ctx context.Context, p domain.Principal, in domain.Publish) (domain.Receipt, error) {
	if !in.Metadata.Valid() || in.ExpectedRelease < 0 || in.RollbackVersion < 0 {
		return domain.Receipt{}, domain.ErrInvalid
	}
	op := "help.catalog.publish"
	if in.RollbackVersion > 0 {
		op = "help.catalog.rollback"
	}
	return s.command(ctx, p, in.Metadata, op, in, func(tx pgx.Tx, st domain.CatalogStatus) (domain.Receipt, error) {
		var out domain.Receipt
		if st.Release != in.ExpectedRelease {
			return out, domain.ErrConflict
		}
		if in.RollbackVersion == 0 {
			if err := validateDraft(ctx, tx); err != nil {
				return out, err
			}
		} else {
			// Conservative rollback: do not resurrect entities or change the
			// currently published audience/capability restrictions.
			if in.RollbackVersion >= st.Release {
				return out, domain.ErrInvalid
			}
			if err := validateRollback(ctx, tx, in.RollbackVersion); err != nil {
				return out, err
			}
		}
		if err := s.validateRegistryForRelease(ctx, tx, in.RollbackVersion); err != nil {
			return out, err
		}
		// Hash the exact ordered typed manifest, not mutable draft contents.
		var manifest string
		var err error
		if in.RollbackVersion == 0 {
			err = tx.QueryRow(ctx, `SELECT jsonb_build_array(
			 COALESCE((SELECT jsonb_agg(jsonb_build_array(id,draft_revision_id) ORDER BY id) FROM help_category),'[]'::jsonb),
			 COALESCE((SELECT jsonb_agg(jsonb_build_array(id,draft_revision_id) ORDER BY id) FROM help_topic),'[]'::jsonb),
			 COALESCE((SELECT jsonb_agg(jsonb_build_array(id,draft_revision_id) ORDER BY id) FROM help_article),'[]'::jsonb))::text`).Scan(&manifest)
		} else {
			err = tx.QueryRow(ctx, "SELECT checksum FROM help_catalog_release WHERE version=$1", in.RollbackVersion).Scan(&manifest)
		}
		if err != nil {
			return out, err
		}
		checksum := hash(manifest)
		if in.RollbackVersion > 0 {
			checksum = manifest
		}
		id := uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO help_catalog_release(id,version,previous_release_id,published_by,checksum)
		SELECT $1,$2,active_release_id,$3,$4 FROM help_catalog_state WHERE id`, id, st.Release+1, p.ID, checksum); err != nil {
			return out, err
		}
		for _, pair := range [][2]string{{"category", "category_id"}, {"topic", "topic_id"}, {"article", "article_id"}} {
			// Names are compile-time constants, never client input.
			table, key := pair[0], pair[1]
			if in.RollbackVersion == 0 {
				_, err = tx.Exec(ctx, "INSERT INTO help_release_"+table+"(release_id,"+key+",revision_id) SELECT $1,id,draft_revision_id FROM help_"+table, id)
			} else {
				_, err = tx.Exec(ctx, "INSERT INTO help_release_"+table+"(release_id,"+key+",revision_id) SELECT $1,m."+key+",m.revision_id FROM help_release_"+table+" m JOIN help_catalog_release r ON r.id=m.release_id WHERE r.version=$2", id, in.RollbackVersion)
			}
			if err != nil {
				return out, err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE help_catalog_state SET active_release_id=$1,updated_at=now() WHERE id", id)
		return domain.Receipt{ID: id, DraftVersion: st.DraftVersion, Release: st.Release + 1}, err
	})
}

// For V1 content rollback may change text only where the current release has
// exactly the same access conditions, hierarchy, visibility and status.
// A policy-changing rollback requires a new reviewed draft and publication.
func validateRollback(ctx context.Context, tx pgx.Tx, version int64) error {
	const q = `
WITH old_release AS (SELECT id FROM help_catalog_release WHERE version=$1),
current_release AS (SELECT active_release_id AS id FROM help_catalog_state WHERE id),
old_c AS (SELECT c.category_id,r.parent_id,r.status FROM old_release o JOIN help_release_category c ON c.release_id=o.id JOIN help_category_revision r ON r.id=c.revision_id),
new_c AS (SELECT c.category_id,r.parent_id,r.status FROM current_release o JOIN help_release_category c ON c.release_id=o.id JOIN help_category_revision r ON r.id=c.revision_id),
old_t AS (SELECT t.topic_id,r.category_id,r.status,r.visibility,COALESCE((SELECT jsonb_agg(jsonb_build_array(actor_type,capability_code,required) ORDER BY actor_type,capability_code) FROM help_topic_capability WHERE topic_revision_id=r.id),'[]') AS caps FROM old_release o JOIN help_release_topic t ON t.release_id=o.id JOIN help_topic_revision r ON r.id=t.revision_id),
new_t AS (SELECT t.topic_id,r.category_id,r.status,r.visibility,COALESCE((SELECT jsonb_agg(jsonb_build_array(actor_type,capability_code,required) ORDER BY actor_type,capability_code) FROM help_topic_capability WHERE topic_revision_id=r.id),'[]') AS caps FROM current_release o JOIN help_release_topic t ON t.release_id=o.id JOIN help_topic_revision r ON r.id=t.revision_id),
old_a AS (SELECT a.article_id,r.status,r.visibility,r.actor_type,r.audience_roles,COALESCE((SELECT jsonb_agg(jsonb_build_array(condition_type,condition_value) ORDER BY condition_type,condition_value) FROM help_article_condition WHERE revision_id=r.id),'[]') AS cond FROM old_release o JOIN help_release_article a ON a.release_id=o.id JOIN help_article_revision r ON r.id=a.revision_id),
new_a AS (SELECT a.article_id,r.status,r.visibility,r.actor_type,r.audience_roles,COALESCE((SELECT jsonb_agg(jsonb_build_array(condition_type,condition_value) ORDER BY condition_type,condition_value) FROM help_article_condition WHERE revision_id=r.id),'[]') AS cond FROM current_release o JOIN help_release_article a ON a.release_id=o.id JOIN help_article_revision r ON r.id=a.revision_id)
SELECT NOT EXISTS(SELECT 1 FROM old_release)
 OR EXISTS(SELECT * FROM old_c EXCEPT SELECT * FROM new_c)
 OR EXISTS(SELECT * FROM old_t EXCEPT SELECT * FROM new_t)
 OR EXISTS(SELECT * FROM old_a EXCEPT SELECT * FROM new_a)
`
	var invalid bool
	if err := tx.QueryRow(ctx, q, version).Scan(&invalid); err != nil {
		return err
	}
	if invalid {
		return domain.ErrConflict
	}
	return nil
}
