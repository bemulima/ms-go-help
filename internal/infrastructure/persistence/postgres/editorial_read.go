package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/jackc/pgx/v5"
	"slices"
)

const categoryDraftSQL = `SELECT c.id::text,r.id::text,r.version,EXISTS(SELECT 1 FROM help_release_category m JOIN help_catalog_state st ON st.active_release_id=m.release_id WHERE m.category_id=c.id AND m.revision_id=r.id),
 jsonb_build_object('id',c.id,'code',c.code,'parent_id',COALESCE(r.parent_id::text,''),'expected_revision',r.version,'status',r.status,'sort_order',r.sort_order,
 'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',v.locale,'title',v.title,'description',v.description) ORDER BY v.locale) FROM help_category_translation v WHERE v.revision_id=r.id),'[]'::jsonb))
 FROM help_category c JOIN help_category_revision r ON r.category_id=c.id
 WHERE ($1='' OR c.id::text=$1) AND (($2=0 AND r.id=c.draft_revision_id) OR ($2>0 AND r.version=$2))
 ORDER BY c.code,c.id LIMIT $3 OFFSET $4`
const topicDraftSQL = `SELECT t.id::text,r.id::text,r.version,EXISTS(SELECT 1 FROM help_release_topic m JOIN help_catalog_state st ON st.active_release_id=m.release_id WHERE m.topic_id=t.id AND m.revision_id=r.id),
 jsonb_build_object('id',t.id,'code',t.code,'category_id',r.category_id,'expected_revision',r.version,'status',r.status,'visibility',r.visibility,'sort_order',r.sort_order,
 'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',v.locale,'title',v.title,'description',v.description) ORDER BY v.locale) FROM help_topic_translation v WHERE v.revision_id=r.id),'[]'::jsonb),
 'aliases',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',v.locale,'value',v.alias) ORDER BY v.locale,v.normalized_alias) FROM help_topic_alias v WHERE v.topic_revision_id=r.id),'[]'::jsonb),
 'intents',COALESCE((SELECT jsonb_agg(v.intent_code ORDER BY v.intent_code) FROM help_topic_intent v WHERE v.topic_revision_id=r.id),'[]'::jsonb),
 'relations',COALESCE((SELECT jsonb_agg(jsonb_build_object('topic_id',v.related_topic_id,'type',v.relation_type,'sort_order',v.sort_order) ORDER BY v.sort_order,v.related_topic_id,v.relation_type) FROM help_topic_relation v WHERE v.topic_revision_id=r.id),'[]'::jsonb),
 'capabilities',COALESCE((SELECT jsonb_agg(jsonb_build_object('actor_type',v.actor_type,'code',v.capability_code,'required',v.required) ORDER BY v.actor_type,v.capability_code) FROM help_topic_capability v WHERE v.topic_revision_id=r.id),'[]'::jsonb))
 FROM help_topic t JOIN help_topic_revision r ON r.topic_id=t.id
 WHERE ($1='' OR t.id::text=$1) AND (($2=0 AND r.id=t.draft_revision_id) OR ($2>0 AND r.version=$2))
 ORDER BY t.code,t.id LIMIT $3 OFFSET $4`
const articleDraftSQL = `SELECT a.id::text,r.id::text,r.version,EXISTS(SELECT 1 FROM help_release_article m JOIN help_catalog_state st ON st.active_release_id=m.release_id WHERE m.article_id=a.id AND m.revision_id=r.id),
 jsonb_build_object('id',a.id,'topic_id',a.topic_id,'variant',a.variant_code,'expected_revision',r.version,'status',r.status,'visibility',r.visibility,'actor_type',r.actor_type,'audience_roles',r.audience_roles,'priority',r.priority,
 'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',v.locale,'title',v.title,'summary',v.summary,'content',v.content,'format',v.content_format,'steps',v.steps,'links',v.links) ORDER BY v.locale) FROM help_article_translation v WHERE v.revision_id=r.id),'[]'::jsonb),
 'conditions',COALESCE((SELECT jsonb_agg(jsonb_build_object('type',v.condition_type,'value',v.condition_value) ORDER BY v.condition_type,v.condition_value) FROM help_article_condition v WHERE v.revision_id=r.id),'[]'::jsonb))
 FROM help_article a JOIN help_article_revision r ON r.article_id=a.id
 WHERE ($1='' OR a.id::text=$1) AND (($2=0 AND r.id=a.draft_revision_id) OR ($2>0 AND r.version=$2))
 ORDER BY a.topic_id,a.variant_code,a.id LIMIT $3 OFFSET $4`

func (s Store) ReadDrafts(ctx context.Context, in domain.DraftRequest) (domain.DraftPage, error) {
	in, err := in.Normalized()
	if err != nil {
		return domain.DraftPage{}, err
	}
	if s.Pool == nil {
		return domain.DraftPage{}, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.DraftPage{}, err
	}
	defer tx.Rollback(ctx)
	out, err := draftPage(ctx, tx, in)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func draftPage(ctx context.Context, tx pgx.Tx, in domain.DraftRequest) (domain.DraftPage, error) {
	out := domain.DraftPage{Items: []domain.DraftRecord{}}
	if err := tx.QueryRow(ctx, stateSQL).Scan(&out.DraftVersion, &out.Release); err != nil {
		return out, err
	}
	var q string
	switch in.Kind {
	case "category":
		q = categoryDraftSQL
	case "topic":
		q = topicDraftSQL
	case "article":
		q = articleDraftSQL
	default:
		return out, domain.ErrInvalid
	}
	rows, e := tx.Query(ctx, q, in.ID, in.Version, in.Limit+1, in.Offset)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v domain.DraftRecord
		if e = rows.Scan(&v.ID, &v.RevisionID, &v.Revision, &v.Active, &v.Draft); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > in.Limit {
		out.Items = out.Items[:in.Limit]
		out.Truncated = true
	}
	if in.ID != "" && len(out.Items) == 0 {
		return out, domain.ErrNotFound
	}
	return out, nil
}
func (s Store) ReadReleases(ctx context.Context, limit, offset int) ([]domain.ReleaseRecord, error) {
	if s.Pool == nil {
		return nil, domain.ErrUnavailable
	}
	rows, e := s.Pool.Query(ctx, `SELECT r.version,r.id::text,COALESCE(r.previous_release_id::text,''),r.published_at,r.checksum,COALESCE(st.active_release_id=r.id,false),
 (SELECT count(*) FROM help_release_category WHERE release_id=r.id),(SELECT count(*) FROM help_release_topic WHERE release_id=r.id),(SELECT count(*) FROM help_release_article WHERE release_id=r.id)
 FROM help_catalog_release r CROSS JOIN help_catalog_state st ORDER BY r.version DESC LIMIT $1 OFFSET $2`, limit, offset)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.ReleaseRecord{}
	for rows.Next() {
		var v domain.ReleaseRecord
		if e = rows.Scan(&v.Version, &v.ID, &v.PreviousID, &v.PublishedAt, &v.Checksum, &v.Active, &v.Categories, &v.Topics, &v.Articles); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s Store) ReadAudit(ctx context.Context, limit, offset int) ([]domain.AuditRecord, error) {
	if s.Pool == nil {
		return nil, domain.ErrUnavailable
	}
	rows, e := s.Pool.Query(ctx, `SELECT operation,COALESCE(entity_id::text,''),COALESCE(revision_id::text,''),principal_id::text,created_at FROM help_audit_log ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.AuditRecord{}
	for rows.Next() {
		var v domain.AuditRecord
		if e = rows.Scan(&v.Operation, &v.EntityID, &v.RevisionID, &v.PrincipalID, &v.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s Store) PreviewDraft(ctx context.Context, in domain.PreviewRequest) (domain.PreviewResult, error) {
	out := domain.PreviewResult{Simulated: true, RequestedLocale: in.Locale, Status: "NOT_VISIBLE"}
	if s.Pool == nil {
		return out, domain.ErrUnavailable
	}
	if !in.Valid() {
		return out, domain.ErrInvalid
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	page, e := draftPage(ctx, tx, domain.DraftRequest{Kind: "article", ID: in.ArticleID, Limit: 1})
	if e != nil {
		return out, e
	}
	out.CatalogStatus = page.CatalogStatus
	if out.DraftVersion != in.ExpectedDraftVersion {
		return out, domain.ErrConflict
	}
	var d domain.ArticleDraft
	if e = json.Unmarshal(page.Items[0].Draft, &d); e != nil {
		return out, e
	}
	var topicStatus, topicVisibility string
	var ancestorsActive bool
	e = tx.QueryRow(ctx, `WITH RECURSIVE tree AS (
 SELECT c.id,r.status,ARRAY[c.id] AS ancestry FROM help_category c JOIN help_category_revision r ON r.id=c.draft_revision_id WHERE r.parent_id IS NULL AND r.status='ACTIVE'
 UNION ALL SELECT c.id,r.status,tree.ancestry||c.id FROM tree JOIN help_category_revision r ON r.parent_id=tree.id JOIN help_category c ON c.draft_revision_id=r.id WHERE r.status='ACTIVE' AND cardinality(tree.ancestry)<16 AND NOT c.id=ANY(tree.ancestry)
 ) SELECT r.status,r.visibility,EXISTS(SELECT 1 FROM tree WHERE id=r.category_id) FROM help_topic t JOIN help_topic_revision r ON r.id=t.draft_revision_id WHERE t.id=$1`, d.TopicID).Scan(&topicStatus, &topicVisibility, &ancestorsActive)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.ErrInvalid
	}
	if e != nil {
		return out, e
	}
	authenticated := in.Role != "" && in.Role != "guest"
	if d.Status != "ACTIVE" || topicStatus != "ACTIVE" || !ancestorsActive ||
		!authenticated && (topicVisibility != "PUBLIC" || d.Visibility != "PUBLIC") ||
		topicVisibility == "RESTRICTED" && len(d.AudienceRoles) == 0 ||
		len(d.AudienceRoles) != 0 && !slices.Contains(d.AudienceRoles, in.Role) ||
		d.ActorType != "" && d.ActorType != in.ActorType {
		return out, tx.Commit(ctx)
	}
	for _, c := range d.Conditions {
		switch c.Type {
		case "ROLE":
			if c.Value == in.Role {
				continue
			}
		case "ACTOR_TYPE":
			if c.Value == in.ActorType {
				continue
			}
		}
		out.MissingConditions = append(out.MissingConditions, c.Type)
	}
	var required bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM help_topic t JOIN help_topic_capability c ON c.topic_revision_id=t.draft_revision_id WHERE t.id=$1 AND c.required)`, d.TopicID).Scan(&required); e != nil {
		return out, e
	}
	if required {
		out.MissingConditions = append(out.MissingConditions, "CAPABILITY")
	}
	if len(out.MissingConditions) != 0 {
		out.Status = "CONDITIONS_UNVERIFIED"
		return out, tx.Commit(ctx)
	}
	for _, locale := range domain.LocaleOrder(in.Locale) {
		for _, tr := range d.Translations {
			if tr.Locale == locale {
				copy := tr
				out.Translation = &copy
				out.Fallback = locale != in.Locale
				out.Status = "VISIBLE"
				return out, tx.Commit(ctx)
			}
		}
	}
	out.Status = "TRANSLATION_MISSING"
	return out, tx.Commit(ctx)
}
