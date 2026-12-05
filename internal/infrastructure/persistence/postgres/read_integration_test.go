package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bemulima/ms-go-help/db/migrations"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("HELP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HELP_TEST_DATABASE_URL is required for disposable PostgreSQL integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test DSN")
	}
	if !strings.HasPrefix(cfg.ConnConfig.Database, "lw_help_test_") {
		t.Fatal("refusing non-disposable database")
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "help_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, migration := range []string{migrations.CatalogUp, migrations.SealUp, migrations.SearchUp} {
		if _, err = pool.Exec(ctx, migration); err != nil {
			t.Fatal(err)
		}
	}
	return pool, ctx
}

func TestPublishedReadAndSealedTranslation(t *testing.T) {
	pool, ctx := testPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := tx.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	c, cr, tp, tr, a, ar, release, author := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec("INSERT INTO help_category(id,code) VALUES($1,'auth')", c)
	exec("INSERT INTO help_category_revision(id,category_id,version,status,created_by) VALUES($1,$2,1,'ACTIVE',$3)", cr, c, author)
	exec("INSERT INTO help_topic(id,code) VALUES($1,'auth.password_reset')", tp)
	exec("INSERT INTO help_topic_revision(id,topic_id,category_id,version,visibility,status,created_by) VALUES($1,$2,$3,1,'PUBLIC','ACTIVE',$4)", tr, tp, c, author)
	exec("INSERT INTO help_article(id,topic_id,variant_code) VALUES($1,$2,'general')", a, tp)
	exec("INSERT INTO help_article_revision(id,article_id,version,visibility,status,created_by) VALUES($1,$2,1,'PUBLIC','ACTIVE',$3)", ar, a, author)
	exec("INSERT INTO help_article_translation(revision_id,locale,title,content) VALUES($1,'ru','Пароль','Справочный материал')", ar)
	exec("INSERT INTO help_catalog_release(id,version,published_by,checksum) VALUES($1,1,$2,$3)", release, author, strings.Repeat("a", 64))
	exec("INSERT INTO help_release_category VALUES($1,$2,$3)", release, c, cr)
	exec("INSERT INTO help_release_topic VALUES($1,$2,$3)", release, tp, tr)
	exec("INSERT INTO help_release_article VALUES($1,$2,$3)", release, a, ar)
	exec("UPDATE help_catalog_state SET active_release_id=$1 WHERE id", release)
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s := Store{Pool: pool}
	got, err := s.GetPublicArticle(ctx, a, "ky")
	if err != nil || got.Release != 1 || got.RevisionID != ar || got.Locale != "ru" || !got.Fallback {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if _, err = s.GetPublicArticle(ctx, uuid.NewString(), "ru"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("not found: %v", err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO help_article_translation(revision_id,locale,title,content) VALUES($1,'ky','Сырсөз','Текст')", ar); err == nil {
		t.Fatal("published translation was mutable")
	}
}
