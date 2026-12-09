package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const stateSQL = "SELECT s.draft_version,COALESCE(r.version,0) FROM help_catalog_state s LEFT JOIN help_catalog_release r ON r.id=s.active_release_id WHERE s.id"

func (s Store) Status(ctx context.Context) (domain.CatalogStatus, error) {
	var st domain.CatalogStatus
	if s.Pool == nil {
		return st, domain.ErrUnavailable
	}
	err := s.Pool.QueryRow(ctx, stateSQL).Scan(&st.DraftVersion, &st.Release)
	return st, err
}
func (s Store) ValidateDraft(ctx context.Context) (domain.CatalogStatus, error) {
	var st domain.CatalogStatus
	if s.Pool == nil {
		return st, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return st, err
	}
	defer tx.Rollback(ctx)
	if err = tx.QueryRow(ctx, stateSQL).Scan(&st.DraftVersion, &st.Release); err != nil {
		return st, err
	}
	if err = validateDraft(ctx, tx); err != nil {
		return st, err
	}
	if err = s.validateRegistryForRelease(ctx, tx, 0); err != nil {
		return st, err
	}
	return st, tx.Commit(ctx)
}
func jsonBytes(v any) []byte { b, _ := json.Marshal(v); return b }
func hash(v any) string      { b := sha256.Sum256(jsonBytes(v)); return hex.EncodeToString(b[:]) }
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func array[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
func storageError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505", "40001", "40P01":
			return domain.ErrConflict
		case "23503", "23514", "22P02":
			return domain.ErrInvalid
		}
	}
	return err
}

type commandFn func(pgx.Tx, domain.CatalogStatus) (domain.Receipt, error)

func (s Store) command(ctx context.Context, p domain.Principal, m domain.Metadata, op string, input any, fn commandFn) (domain.Receipt, error) {
	var out domain.Receipt
	if s.Pool == nil {
		return out, domain.ErrUnavailable
	}
	if !domain.ValidID(p.ID) || !m.Valid() {
		return out, domain.ErrInvalid
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if m.SeedProfile == "test" {
		var name string
		if err = tx.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
			return out, err
		}
		if !strings.HasPrefix(name, "lw_help_test_") {
			return out, domain.ErrForbidden
		}
	}
	var st domain.CatalogStatus
	if err = tx.QueryRow(ctx, stateSQL+" FOR UPDATE OF s").Scan(&st.DraftVersion, &st.Release); err != nil {
		return out, err
	}
	digest := hash(input)
	var priorHash string
	var prior []byte
	err = tx.QueryRow(ctx, "SELECT request_hash,result_ref FROM help_command_receipt WHERE principal_id=$1 AND operation=$2 AND idempotency_key=$3", p.ID, op, m.IdempotencyKey).Scan(&priorHash, &prior)
	if err == nil {
		if priorHash != digest {
			return out, domain.ErrConflict
		}
		if err = json.Unmarshal(prior, &out); err != nil {
			return domain.Receipt{}, err
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if st.DraftVersion != m.ExpectedDraftVersion {
		return out, domain.ErrConflict
	}
	out, err = fn(tx, st)
	if err != nil {
		return domain.Receipt{}, storageError(err)
	}
	_, err = tx.Exec(ctx, "INSERT INTO help_audit_log(principal_id,operation,entity_id,revision_id,request_id) VALUES($1,$2,$3,$4,$5)", p.ID, op, nullable(out.ID), nullable(out.RevisionID), m.IdempotencyKey)
	if err != nil {
		return domain.Receipt{}, storageError(err)
	}
	_, err = tx.Exec(ctx, "INSERT INTO help_command_receipt(principal_id,operation,idempotency_key,request_hash,result_ref,expires_at) VALUES($1,$2,$3,$4,$5,now()+interval '30 days')", p.ID, op, m.IdempotencyKey, digest, jsonBytes(out))
	if err != nil {
		return domain.Receipt{}, storageError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Receipt{}, storageError(err)
	}
	return out, nil
}
func (s Store) ApplyEdit(ctx context.Context, p domain.Principal, e domain.Edit) (domain.Receipt, error) {
	if err := e.Validate(); err != nil {
		return domain.Receipt{}, err
	}
	return s.command(ctx, p, e.Metadata, e.Permission(), e, func(tx pgx.Tx, st domain.CatalogStatus) (domain.Receipt, error) {
		var out domain.Receipt
		var err error
		switch {
		case e.Category != nil:
			out, err = editCategory(ctx, tx, p.ID, *e.Category)
		case e.Topic != nil:
			if domain.IsCapabilityTopic(e.Topic.Code) && e.Topic.Status == "ACTIVE" {
				if err = domain.ValidateRegistryBindings(ctx, s.Registry, e.Topic.Capabilities); err != nil {
					return out, err
				}
			}
			out, err = editTopic(ctx, tx, p.ID, *e.Topic)
		case e.Article != nil:
			out, err = editArticle(ctx, tx, p.ID, *e.Article)
		default:
			return out, domain.ErrInvalid
		}
		if err != nil {
			return out, err
		}
		if _, err = tx.Exec(ctx, "UPDATE help_catalog_state SET draft_version=draft_version+1,updated_at=now() WHERE id"); err != nil {
			return out, err
		}
		out.DraftVersion = st.DraftVersion + 1
		out.Release = st.Release
		return out, nil
	})
}
func editCategory(ctx context.Context, tx pgx.Tx, author string, d domain.CategoryDraft) (domain.Receipt, error) {
	id, rev := d.ID, uuid.NewString()
	if id == "" {
		id = uuid.NewString()
		if _, err := tx.Exec(ctx, "INSERT INTO help_category(id,code) VALUES($1,$2)", id, d.Code); err != nil {
			return domain.Receipt{}, err
		}
	} else {
		var code string
		var v int64
		err := tx.QueryRow(ctx, "SELECT c.code,r.version FROM help_category c JOIN help_category_revision r ON r.id=c.draft_revision_id WHERE c.id=$1", id).Scan(&code, &v)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Receipt{}, domain.ErrNotFound
		}
		if err != nil {
			return domain.Receipt{}, err
		}
		if code != d.Code || v != d.ExpectedRevision {
			return domain.Receipt{}, domain.ErrConflict
		}
	}
	version := d.ExpectedRevision + 1
	if _, err := tx.Exec(ctx, "INSERT INTO help_category_revision(id,category_id,parent_id,version,status,sort_order,created_by) VALUES($1,$2,$3,$4,$5,$6,$7)", rev, id, nullable(d.ParentID), version, d.Status, d.SortOrder, author); err != nil {
		return domain.Receipt{}, err
	}
	for _, v := range d.Translations {
		if _, err := tx.Exec(ctx, "INSERT INTO help_category_translation VALUES($1,$2,$3,$4)", rev, v.Locale, v.Title, v.Description); err != nil {
			return domain.Receipt{}, err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE help_category SET draft_revision_id=$1 WHERE id=$2", rev, id)
	return domain.Receipt{ID: id, RevisionID: rev, Revision: version}, err
}
func editTopic(ctx context.Context, tx pgx.Tx, author string, d domain.TopicDraft) (domain.Receipt, error) {
	id, rev := d.ID, uuid.NewString()
	if id == "" {
		id = uuid.NewString()
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic(id,code) VALUES($1,$2)", id, d.Code); err != nil {
			return domain.Receipt{}, err
		}
	} else {
		var code string
		var v int64
		err := tx.QueryRow(ctx, "SELECT t.code,r.version FROM help_topic t JOIN help_topic_revision r ON r.id=t.draft_revision_id WHERE t.id=$1", id).Scan(&code, &v)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Receipt{}, domain.ErrNotFound
		}
		if err != nil {
			return domain.Receipt{}, err
		}
		if code != d.Code || v != d.ExpectedRevision {
			return domain.Receipt{}, domain.ErrConflict
		}
	}
	version := d.ExpectedRevision + 1
	if _, err := tx.Exec(ctx, "INSERT INTO help_topic_revision(id,topic_id,category_id,version,visibility,status,sort_order,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", rev, id, d.CategoryID, version, d.Visibility, d.Status, d.SortOrder, author); err != nil {
		return domain.Receipt{}, err
	}
	for _, v := range d.Translations {
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic_translation VALUES($1,$2,$3,$4)", rev, v.Locale, v.Title, v.Description); err != nil {
			return domain.Receipt{}, err
		}
	}
	for _, v := range d.Aliases {
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic_alias(topic_revision_id,locale,alias,normalized_alias) VALUES($1,$2,$3,$4)", rev, v.Locale, v.Value, domain.NormalizeAlias(v.Value)); err != nil {
			return domain.Receipt{}, err
		}
	}
	for _, v := range d.Intents {
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic_intent VALUES($1,$2)", rev, v); err != nil {
			return domain.Receipt{}, err
		}
	}
	for _, v := range d.Relations {
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic_relation VALUES($1,$2,$3,$4)", rev, v.TopicID, v.Type, v.SortOrder); err != nil {
			return domain.Receipt{}, err
		}
	}
	for _, v := range d.Capabilities {
		if _, err := tx.Exec(ctx, "INSERT INTO help_topic_capability VALUES($1,$2,$3,$4)", rev, v.ActorType, v.Code, v.Required); err != nil {
			return domain.Receipt{}, err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE help_topic SET draft_revision_id=$1 WHERE id=$2", rev, id)
	return domain.Receipt{ID: id, RevisionID: rev, Revision: version}, err
}
func editArticle(ctx context.Context, tx pgx.Tx, author string, d domain.ArticleDraft) (domain.Receipt, error) {
	id, rev := d.ID, uuid.NewString()
	if id == "" {
		id = uuid.NewString()
		if _, err := tx.Exec(ctx, "INSERT INTO help_article(id,topic_id,variant_code) VALUES($1,$2,$3)", id, d.TopicID, d.Variant); err != nil {
			return domain.Receipt{}, err
		}
	} else {
		var topic, variant string
		var v int64
		err := tx.QueryRow(ctx, "SELECT a.topic_id::text,a.variant_code,r.version FROM help_article a JOIN help_article_revision r ON r.id=a.draft_revision_id WHERE a.id=$1", id).Scan(&topic, &variant, &v)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Receipt{}, domain.ErrNotFound
		}
		if err != nil {
			return domain.Receipt{}, err
		}
		if topic != d.TopicID || variant != d.Variant || v != d.ExpectedRevision {
			return domain.Receipt{}, domain.ErrConflict
		}
	}
	version := d.ExpectedRevision + 1
	if _, err := tx.Exec(ctx, "INSERT INTO help_article_revision(id,article_id,version,visibility,status,actor_type,audience_roles,priority,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", rev, id, version, d.Visibility, d.Status, d.ActorType, array(d.AudienceRoles), d.Priority, author); err != nil {
		return domain.Receipt{}, err
	}
	for _, v := range d.Translations {
		if _, err := tx.Exec(ctx, "INSERT INTO help_article_translation(revision_id,locale,title,summary,content,content_format,steps,links) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", rev, v.Locale, v.Title, v.Summary, v.Content, v.Format, jsonBytes(array(v.Steps)), jsonBytes(array(v.Links))); err != nil {
			return domain.Receipt{}, err
		}
	}
	for _, v := range d.Conditions {
		if _, err := tx.Exec(ctx, "INSERT INTO help_article_condition(revision_id,condition_type,condition_value) VALUES($1,$2,$3)", rev, v.Type, jsonBytes(v.Value)); err != nil {
			return domain.Receipt{}, err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE help_article SET draft_revision_id=$1 WHERE id=$2", rev, id)
	return domain.Receipt{ID: id, RevisionID: rev, Revision: version}, err
}
