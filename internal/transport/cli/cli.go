package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type Client struct {
	Origin, Token string
	HTTP          *http.Client
}

func NewClient(origin, token string) (Client, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return Client{}, errors.New("use an HTTPS origin or loopback HTTP")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return Client{Origin: strings.TrimSuffix(origin, "/"), Token: token, HTTP: &http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c Client) Call(ctx context.Context, method, path string, body any, admin bool) (json.RawMessage, error) {
	if admin && c.Token == "" {
		return nil, errors.New("HELP_ACCESS_TOKEN is required for administrative operations")
	}
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, c.Origin+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		r.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.HTTP.Do(r)
	if err != nil {
		return nil, errors.New("Help API unavailable")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, (512<<10)+1))
	if err != nil || len(b) > 512<<10 {
		return nil, errors.New("invalid Help API response")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("Help API returned HTTP %d", res.StatusCode)
	}
	if !json.Valid(b) {
		return nil, errors.New("invalid Help API response")
	}
	return b, nil
}
func decodeFile(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if err != nil || len(b) > 2<<20 {
		return errors.New("invalid or oversized JSON file")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}
func write(out io.Writer, v any) error {
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

const usage = "ms-go-help-cli category|topic|article list|get|create|update|archive; catalog tree|status|validate|publish; release list|rollback; draft list|get|preview; capability registry|preview; audit list; search; resolve; locale list; seed validate|apply; health; version"

func Run(ctx context.Context, args []string, out, errOut io.Writer, getenv func(string) string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	group := args[0]
	action := ""
	rest := args[1:]
	switch group {
	case "search", "resolve", "health", "version":
	default:
		if len(rest) == 0 {
			return errors.New(usage)
		}
		action = rest[0]
		rest = rest[1:]
	}
	if group == "version" {
		return write(out, map[string]string{"version": "help-cli.v1"})
	}
	fs := flag.NewFlagSet(group+" "+action, flag.ContinueOnError)
	fs.SetOutput(errOut)
	locale := fs.String("locale", "ru", "catalog language")
	kind := fs.String("kind", "article", "draft entity kind")
	role := fs.String("role", "guest", "preview role")
	actor := fs.String("actor", "", "preview actor type")
	code := fs.String("code", "", "category/topic code")
	id := fs.String("id", "", "article/entity UUID")
	category := fs.String("category", "", "category filter")
	topic := fs.String("topic", "", "topic filter")
	query := fs.String("query", "", "search text")
	intent := fs.String("intent", "", "help intent")
	limit := fs.Int("limit", 10, "page size")
	offset := fs.Int("offset", 0, "release-pinned offset")
	file := fs.String("file", "", "JSON document")
	expectedRelease := fs.Int64("expected-release", -1, "expected release")
	expectedDraft := fs.Int64("expected-draft-version", -1, "expected draft")
	key := fs.String("idempotency-key", "", "mutation idempotency key")
	version := fs.Int64("version", 0, "target release")
	format := fs.String("format", "json", "output format: json")
	timeout := fs.Duration("timeout", 15*time.Second, "request deadline")
	dry := fs.Bool("dry-run", false, "validate seed/edit input without writes")
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 || *format != "json" || *timeout <= 0 || *timeout > time.Minute {
		return errors.New("invalid CLI flags")
	}
	if group == "seed" && (action == "validate" || action == "apply") {
		var seed domain.Seed
		if *file == "" {
			return errors.New("--file is required")
		}
		if err := decodeFile(*file, &seed); err != nil {
			return err
		}
		if err := seed.Validate(); err != nil {
			return err
		}
		if action == "validate" || *dry {
			return write(out, map[string]any{"valid": true, "profile": seed.Profile, "categories": len(seed.Categories), "topics": len(seed.Topics), "articles": len(seed.Articles)})
		}
		if *expectedDraft < 0 {
			return errors.New("--expected-draft-version is required")
		}
		c, e := client(getenv, *timeout)
		if e != nil {
			return e
		}
		return applySeed(ctx, c, seed, *expectedDraft, out)
	}
	if group == "category" || group == "topic" || group == "article" {
		if action == "create" || action == "update" || action == "archive" {
			var e domain.Edit
			if *file == "" {
				return errors.New("--file is required")
			}
			if err := decodeFile(*file, &e); err != nil {
				return err
			}
			if *expectedDraft >= 0 {
				e.ExpectedDraftVersion = *expectedDraft
			}
			if *key != "" {
				e.IdempotencyKey = *key
			}
			if e.Permission() != "help."+group+".manage" {
				return domain.ErrInvalid
			}
			if err := e.Validate(); err != nil {
				return err
			}
			if *dry {
				return write(out, map[string]bool{"valid": true})
			}
			method, path := "POST", "/admin/v1/"+plural(group)
			entityID, status := "", ""
			switch group {
			case "category":
				entityID, status = e.Category.ID, e.Category.Status
			case "topic":
				entityID, status = e.Topic.ID, e.Topic.Status
			case "article":
				entityID, status = e.Article.ID, e.Article.Status
			}
			if action == "create" && entityID != "" || action != "create" && entityID == "" || action == "archive" && status != "ARCHIVED" {
				return domain.ErrInvalid
			}
			if action != "create" {
				path += "/" + entityID
				if action == "archive" {
					path += "/archive"
				} else {
					method = "PATCH"
					if group == "article" {
						path += "/draft"
					}
				}
			}
			c, err := client(getenv, *timeout)
			if err != nil {
				return err
			}
			r, err := c.Call(ctx, method, path, e, true)
			if err != nil {
				return err
			}
			return write(out, r)
		}
	}
	c, err := client(getenv, *timeout)
	if err != nil {
		return err
	}
	q := url.Values{"locale": {*locale}, "limit": {strconv.Itoa(*limit)}, "offset": {strconv.Itoa(*offset)}}
	if *expectedRelease > 0 {
		q.Set("expected_release", strconv.FormatInt(*expectedRelease, 10))
	}
	if *category != "" {
		q.Set("category", *category)
	}
	if *topic != "" {
		q.Set("topic", *topic)
	}
	if *query != "" {
		q.Set("q", *query)
	}
	if *intent != "" {
		q.Set("intent", *intent)
	}
	method, path, admin := "GET", "", false
	var body any
	switch group + " " + action {
	case "category list":
		path = "/api/v1/categories"
	case "category tree", "catalog tree":
		path = "/api/v1/categories/tree"
	case "category get":
		if !domain.ValidCode(*code) {
			return domain.ErrInvalid
		}
		path = "/api/v1/categories/" + *code
	case "topic list":
		path = "/api/v1/topics"
	case "topic get":
		if !domain.ValidCode(*code) {
			return domain.ErrInvalid
		}
		path = "/api/v1/topics/" + *code
	case "article list":
		if !domain.ValidCode(*topic) {
			return domain.ErrInvalid
		}
		path = "/api/v1/topics/" + *topic + "/articles"
	case "article get":
		if !domain.ValidID(*id) {
			return domain.ErrInvalid
		}
		path = "/api/v1/articles/" + *id
	case "search ":
		path = "/api/v1/search"
		if *query == "" {
			return domain.ErrInvalid
		}
	case "resolve ":
		method = "POST"
		path = "/api/v1/resolve"
		body = domain.ReadRequest{Query: *query, TopicCode: *topic, Intent: *intent, Locale: *locale, Limit: *limit}
	case "locale list":
		path = "/api/v1/locales"
	case "draft list", "draft get":
		if *kind != "category" && *kind != "topic" && *kind != "article" {
			return domain.ErrInvalid
		}
		admin = true
		path = "/admin/v1/" + plural(*kind)
		if action == "get" {
			if !domain.ValidID(*id) {
				return domain.ErrInvalid
			}
			path += "/" + *id
			if *version > 0 {
				path += "/revisions/" + strconv.FormatInt(*version, 10)
			}
		}
	case "capability registry":
		admin = true
		path = "/admin/v1/capability-registry"
	case "capability preview":
		in := domain.CapabilityPreviewRequest{ExpectedDraftVersion: *expectedDraft, Locale: *locale}
		if !in.Valid() || *dry || *role != "guest" || *actor != "" {
			return domain.ErrInvalid
		}
		admin = true
		method = "POST"
		path = "/admin/v1/catalog/capability-preview"
		body = in
	case "draft preview":
		admin = true
		method = "POST"
		path = "/admin/v1/catalog/preview"
		body = domain.PreviewRequest{ArticleID: *id, ExpectedDraftVersion: *expectedDraft, Locale: *locale, Role: *role, ActorType: *actor}
	case "release list":
		admin = true
		path = "/admin/v1/releases"
	case "audit list":
		admin = true
		path = "/admin/v1/audit"
	case "catalog status":
		path = "/admin/v1/catalog/status"
		admin = true
	case "catalog validate":
		path = "/admin/v1/catalog/validate"
		admin = true
		method = "POST"
	case "catalog publish", "release rollback":
		if *expectedRelease < 0 || *expectedDraft < 0 || *key == "" || *dry {
			return domain.ErrInvalid
		}
		method = "POST"
		admin = true
		path = "/admin/v1/catalog/publish"
		p := domain.Publish{Metadata: domain.Metadata{ExpectedDraftVersion: *expectedDraft, IdempotencyKey: *key}, ExpectedRelease: *expectedRelease}
		if group == "release" {
			if *version < 1 {
				return domain.ErrInvalid
			}
			p.RollbackVersion = *version
			path = "/admin/v1/releases/" + strconv.FormatInt(*version, 10) + "/rollback"
		}
		body = p
	case "health ":
		path = "/readyz"
	default:
		return errors.New(usage)
	}
	if method == "GET" && path != "/admin/v1/capability-registry" && (strings.HasPrefix(path, "/api/v1/") || strings.HasPrefix(path, "/admin/v1/")) {
		path += "?" + q.Encode()
	}
	r, err := c.Call(ctx, method, path, body, admin)
	if err != nil {
		return err
	}
	return write(out, r)
}
func client(getenv func(string) string, timeout time.Duration) (Client, error) {
	origin := getenv("HELP_API_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:8080"
	}
	c, err := NewClient(origin, getenv("HELP_ACCESS_TOKEN"))
	if err == nil {
		c.HTTP.Timeout = timeout
	}
	return c, err
}
func plural(kind string) string {
	if kind == "category" {
		return "categories"
	}
	return kind + "s"
}
func applySeed(ctx context.Context, c Client, s domain.Seed, start int64, out io.Writer) error {
	data, _ := json.Marshal(s)
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	cats, topics := map[string]string{}, map[string]string{}
	version := start
	index := 0
	call := func(kind string, e domain.Edit) (domain.Receipt, error) {
		e.Metadata = domain.Metadata{ExpectedDraftVersion: version, IdempotencyKey: fmt.Sprintf("seed:%s:%d", digest, index), SeedProfile: s.Profile}
		index++
		r, err := c.Call(ctx, "POST", "/admin/v1/"+plural(kind), e, true)
		if err != nil {
			return domain.Receipt{}, err
		}
		var receipt domain.Receipt
		if json.Unmarshal(r, &receipt) != nil || !domain.ValidID(receipt.ID) || !domain.ValidID(receipt.RevisionID) || receipt.DraftVersion != version+1 {
			return domain.Receipt{}, errors.New("invalid seed receipt")
		}
		version = receipt.DraftVersion
		return receipt, nil
	}
	for _, v := range s.Categories {
		r, err := call("category", domain.Edit{Category: &domain.CategoryDraft{Code: v.Code, ParentID: cats[v.Parent], Status: "ACTIVE", Translations: v.Translations}})
		if err != nil {
			return err
		}
		cats[v.Code] = r.ID
	}
	for _, v := range s.Topics {
		r, err := call("topic", domain.Edit{Topic: &domain.TopicDraft{Code: v.Code, CategoryID: cats[v.Category], Status: "ACTIVE", Visibility: v.Visibility, Translations: v.Translations, Aliases: v.Aliases, Intents: v.Intents, SortOrder: v.SortOrder, Capabilities: v.Capabilities}})
		if err != nil {
			return err
		}
		topics[v.Code] = r.ID
	}
	for _, v := range s.Articles {
		if _, err := call("article", domain.Edit{Article: &domain.ArticleDraft{TopicID: topics[v.Topic], Variant: v.Variant, Status: "ACTIVE", Visibility: v.Visibility, ActorType: v.ActorType, AudienceRoles: v.AudienceRoles, Translations: v.Translations, Conditions: v.Conditions}}); err != nil {
			return err
		}
	}
	return write(out, map[string]any{"draft_version": version, "commands": index, "published": false})
}
