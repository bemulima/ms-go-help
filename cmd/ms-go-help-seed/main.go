// Local operator command. Only the embedded CAP-77 bundle is accepted.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	seed "github.com/bemulima/ms-go-help/db/seeds/prod"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/infrastructure/http/authority"
	"github.com/bemulima/ms-go-help/internal/infrastructure/persistence/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"sort"
	"time"
)

// Distinct audit identity for this installation operation, never an admin login.
const operatorID = "d85ab07c-bc35-4fbc-a782-57118880c477"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Help seed stopped: %T\n", err)
		os.Exit(1)
	}
}

func canonical(data []byte) string {
	var obj map[string]any
	if json.Unmarshal(data, &obj) != nil {
		return ""
	}
	delete(obj, "id")
	delete(obj, "expected_revision")
	for _, key := range []string{"translations", "aliases", "intents", "relations", "capabilities", "conditions", "audience_roles"} {
		list, _ := obj[key].([]any)
		if len(list) == 0 {
			delete(obj, key)
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			a, _ := json.Marshal(list[i])
			b, _ := json.Marshal(list[j])
			return bytes.Compare(a, b) < 0
		})
	}
	for _, k := range []string{"parent_id", "actor_type"} {
		if obj[k] == "" {
			delete(obj, k)
		}
	}
	b, _ := json.Marshal(obj)
	return string(b)
}

func run(ctx context.Context) error {
	var bundle domain.Seed
	if json.Unmarshal([]byte(seed.Capabilities), &bundle) != nil || bundle.Validate() != nil || bundle.Profile != "prod" || len(bundle.Categories) != 1 || len(bundle.Topics) != 11 || len(bundle.Articles) != 11 {
		return domain.ErrInvalid
	}
	reg, err := authority.NewActorRegistry(os.Getenv("HELP_TEACHER_REGISTRY_ORIGIN"), os.Getenv("HELP_TEACHER_REGISTRY_TOKEN"))
	if err != nil {
		return err
	}
	snapshot, err := reg.ReadActorRegistry(ctx)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, e := range snapshot.Entries {
		known[e.Code] = e.Configured
	}
	for _, t := range bundle.Topics {
		if !domain.IsCapabilityTopic(t.Code) || len(t.Capabilities) != 1 {
			return domain.ErrInvalid
		}
		code := t.Capabilities[0].Code
		enabled, ok := known[code]
		if !ok {
			return domain.ErrInvalid
		}
		fmt.Printf("%s configured=%t\n", code, enabled)
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || cfg.ConnConfig.Database != "lw_help" {
		return domain.ErrInvalid
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := postgres.Store{Pool: pool, Registry: reg}
	actor := domain.Principal{ID: operatorID}
	st, err := store.Status(ctx)
	if err != nil {
		return err
	}
	if st.Release < 1 {
		fmt.Println("Install the starter catalog first")
		return domain.ErrInvalid
	}
	rows := map[string]domain.DraftRecord{}
	for _, kind := range []string{"category", "topic", "article"} {
		for offset := 0; ; {
			page, e := store.ReadDrafts(ctx, domain.DraftRequest{Kind: kind, Limit: 20, Offset: offset})
			if e != nil {
				return e
			}
			if page.CatalogStatus != st {
				return domain.ErrConflict
			}
			for _, row := range page.Items {
				var d map[string]any
				if err = json.Unmarshal(row.Draft, &d); err != nil {
					return err
				}
				key := fmt.Sprint(kind, ":", d["code"])
				if kind == "article" {
					key = fmt.Sprint(kind, ":", d["topic_id"], ":", d["variant"])
				}
				if _, ok := rows[key]; ok {
					return domain.ErrConflict
				}
				rows[key] = row
			}
			if !page.Truncated {
				break
			}
			if len(page.Items) == 0 {
				return domain.ErrInvalid
			}
			offset += len(page.Items)
		}
	}
	pending := false
	save := func(key string, value any, edit domain.Edit) (string, error) {
		if row, ok := rows[key]; ok {
			delete(rows, key)
			expected, _ := json.Marshal(value)
			if canonical(expected) != canonical(row.Draft) {
				fmt.Println("Conflicting draft", key)
				return "", domain.ErrConflict
			}
			pending = pending || !row.Active
			return row.ID, nil
		}
		edit.Metadata = domain.Metadata{SeedProfile: "prod", ExpectedDraftVersion: st.DraftVersion, IdempotencyKey: fmt.Sprintf("cap77-init:%d:%s", st.DraftVersion, key)}
		receipt, e := store.ApplyEdit(ctx, actor, edit)
		if e != nil {
			fmt.Println("Failed to create", key)
			return "", e
		}
		if receipt.DraftVersion != st.DraftVersion+1 || receipt.Release != st.Release {
			return "", domain.ErrConflict
		}
		st.DraftVersion++
		pending = true
		return receipt.ID, nil
	}
	c := bundle.Categories[0]
	cat := &domain.CategoryDraft{Code: c.Code, Status: "ACTIVE", Translations: c.Translations}
	id, err := save("category:"+c.Code, cat, domain.Edit{Category: cat})
	if err != nil {
		return err
	}
	topics := map[string]string{}
	for _, t := range bundle.Topics {
		d := &domain.TopicDraft{Code: t.Code, CategoryID: id, Status: "ACTIVE", Visibility: t.Visibility, Translations: t.Translations, Aliases: t.Aliases, Intents: t.Intents, SortOrder: t.SortOrder, Capabilities: t.Capabilities}
		topics[t.Code], err = save("topic:"+t.Code, d, domain.Edit{Topic: d})
		if err != nil {
			return err
		}
	}
	for _, a := range bundle.Articles {
		d := &domain.ArticleDraft{TopicID: topics[a.Topic], Variant: a.Variant, Status: "ACTIVE", Visibility: a.Visibility, ActorType: a.ActorType, AudienceRoles: a.AudienceRoles, Translations: a.Translations, Conditions: a.Conditions}
		if _, err = save("article:"+d.TopicID+":"+d.Variant, d, domain.Edit{Article: d}); err != nil {
			return err
		}
	}
	if !pending {
		fmt.Println("Already published", st.Release)
		return verify(ctx, store, reg, st.Release)
	}
	for k, row := range rows {
		if !row.Active {
			fmt.Println("Unrelated draft", k)
			return domain.ErrConflict
		}
	}
	checked, err := store.ValidateDraft(ctx)
	if err != nil {
		return err
	}
	if checked != st {
		return domain.ErrConflict
	}
	for _, locale := range domain.Locales() {
		in, e := store.ProjectCapabilityDraft(ctx, domain.CapabilityPreviewRequest{ExpectedDraftVersion: st.DraftVersion, Locale: locale})
		if e != nil {
			return e
		}
		if len(in.Items) != 11 {
			return domain.ErrInvalid
		}
		preview, e := reg.RenderCapabilityPreview(ctx, in)
		if e != nil {
			return e
		}
		if !preview.ValidFor(in) || preview.PolicyRelease != snapshot.PolicyRelease {
			return domain.ErrInvalid
		}
		if locale == "ru" {
			fmt.Println(preview.Body)
		}
	}
	receipt, err := store.PublishCatalog(ctx, actor, domain.Publish{ExpectedRelease: st.Release, Metadata: domain.Metadata{ExpectedDraftVersion: st.DraftVersion, SeedProfile: "prod", IdempotencyKey: fmt.Sprintf("cap77-release:%d:%d", st.Release, st.DraftVersion)}})
	if err != nil {
		return err
	}
	fmt.Println("Published", receipt.Release, "draft", receipt.DraftVersion)
	return verify(ctx, store, reg, receipt.Release)
}

func verify(ctx context.Context, store postgres.Store, reg *authority.ActorRegistryClient, release int64) error {
	p, err := store.ProjectCapabilities(ctx, domain.CapabilityLookup{ActorType: "teacher", Locale: "ru", ExpectedRelease: release})
	if err != nil {
		return err
	}
	if p.Truncated || len(p.Items) != 11 {
		return domain.ErrInvalid
	}
	in := domain.CapabilityPreviewInput{DraftVersion: release, Locale: "ru", Items: p.Items}
	out, err := reg.RenderCapabilityPreview(ctx, in)
	if err != nil {
		return err
	}
	if !out.ValidFor(in) {
		return domain.ErrInvalid
	}
	fmt.Println("Teacher (published catalog):", out.Body)
	return nil
}
