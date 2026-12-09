package httptransport

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bemulima/ms-go-help/internal/config"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/usecase/editorial"
	"github.com/bemulima/ms-go-help/internal/usecase/resolution"
)

type Identity interface {
	Verify(context.Context, string) (domain.Session, error)
}
type Dependencies struct {
	Reader       resolution.Service
	Editor       domain.EditorialStore
	Registry     domain.ActorRegistryReader
	Usage        domain.UsageRecorder
	Analytics    domain.AnalyticsReader
	Identity     Identity
	TeacherToken string
	MCPToken     string
	Ready        func(context.Context) error
}
type scopeProvider struct{ scope domain.AccessScope }

func (p scopeProvider) CurrentScope(context.Context) (domain.AccessScope, error) { return p.scope, nil }

type api struct{ d Dependencies }

func NewRouter(d Dependencies) http.Handler {
	a := api{d: d}
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { write(w, 200, map[string]string{"status": "ok"}) })
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if d.Ready == nil {
			fail(w, domain.ErrUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if d.Ready(ctx) != nil {
			fail(w, domain.ErrUnavailable)
			return
		}
		write(w, 200, map[string]string{"status": "ready"})
	})
	public := http.NewServeMux()
	a.readRoutes(public, false)
	root.Handle("/api/v1/", http.StripPrefix("/api/v1", public))
	admin := http.NewServeMux()
	a.adminRoutes(admin)
	root.Handle("/admin/v1/", http.StripPrefix("/admin/v1", admin))
	private := http.NewServeMux()
	a.readRoutes(private, true)
	root.Handle("/internal/help/v1/", http.StripPrefix("/internal/help/v1", private))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		root.ServeHTTP(w, r)
	})
}
func (a api) session(r *http.Request, required bool) (domain.Session, error) {
	values := r.Header.Values("Authorization")
	if len(values) == 0 && !required {
		return domain.Session{}, nil
	}
	if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") || len(values[0]) <= 7 {
		return domain.Session{}, domain.ErrForbidden
	}
	if a.d.Identity == nil {
		return domain.Session{}, domain.ErrUnavailable
	}
	return a.d.Identity.Verify(r.Context(), strings.TrimPrefix(values[0], "Bearer "))
}
func (a api) readScope(r *http.Request, private bool, permission string) (resolution.ScopeProvider, error) {
	if private {
		tokens, names := r.Header.Values("X-Internal-Token"), r.Header.Values("X-Service-Name")
		if len(tokens) != 1 || len(names) != 1 || len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Cookie")) != 0 {
			return nil, domain.ErrForbidden
		}
		var expected string
		switch names[0] {
		case "ms-go-teacher-agent":
			expected = a.d.TeacherToken
		case "ms-go-mcp":
			expected = a.d.MCPToken
		default:
			return nil, domain.ErrForbidden
		}
		if !config.ValidServiceToken(expected) || subtle.ConstantTimeCompare([]byte(expected), []byte(tokens[0])) != 1 {
			return nil, domain.ErrForbidden
		}
		// Dedicated service credentials give access to public projections only.
		// A future delegated identity proof is a distinct, typed admission path.
		return nil, nil
	}
	s, err := a.session(r, false)
	if err != nil {
		return nil, err
	}
	scope := s.Scope(permission)
	if scope.Subject == "" {
		return nil, nil
	}
	return scopeProvider{scope: scope}, nil
}
func write(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil || len(b) > 512<<10 {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
func fail(w http.ResponseWriter, err error) {
	status, code := 503, "dependency_unavailable"
	switch {
	case errors.Is(err, domain.ErrInvalid):
		status, code = 400, "invalid_request"
	case errors.Is(err, domain.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, domain.ErrNotFound):
		status, code = 404, "not_found"
	case errors.Is(err, domain.ErrConflict):
		status, code = 409, "version_conflict"
	}
	write(w, status, map[string]string{"error": code})
}
func decode(w http.ResponseWriter, r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return domain.ErrInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return domain.ErrInvalid
	}
	return nil
}
func query(r *http.Request) (domain.ReadRequest, error) {
	q := r.URL.Query()
	out := domain.ReadRequest{Locale: q.Get("locale"), Query: q.Get("q"), TopicCode: q.Get("topic"), CategoryCode: q.Get("category"), Intent: q.Get("intent")}
	if out.Locale == "" {
		out.Locale = "ru"
	}
	for _, p := range []struct {
		name string
		dest *int
	}{{"limit", &out.Limit}, {"offset", &out.Offset}} {
		if s := q.Get(p.name); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil {
				return out, domain.ErrInvalid
			}
			*p.dest = n
		}
	}
	if s := q.Get("expected_release"); s != "" {
		n, e := strconv.ParseInt(s, 10, 64)
		if e != nil {
			return out, domain.ErrInvalid
		}
		out.ExpectedRelease = n
	}
	return out.Normalized()
}
func (a api) readRoutes(mux *http.ServeMux, private bool) {
	mux.HandleFunc("GET /locales", func(w http.ResponseWriter, r *http.Request) {
		if _, e := a.readScope(r, private, "help.catalog.read"); e != nil {
			fail(w, e)
			return
		}
		write(w, 200, map[string]any{"locales": domain.Locales()})
	})
	project := func(kind, pathKey string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			permission := "help.catalog.read"
			if kind != "categories" {
				permission = "help.topic.read"
			}
			p, err := a.readScope(r, private, permission)
			if err != nil {
				fail(w, err)
				return
			}
			in, err := query(r)
			if err != nil {
				fail(w, err)
				return
			}
			code := ""
			if pathKey != "" {
				code = r.PathValue(pathKey)
			}
			out, err := a.d.Reader.Project(r.Context(), p, in, kind, code)
			if err != nil {
				fail(w, err)
				return
			}
			if kind != "related" && code != "" && len(out.Categories)+len(out.Topics) == 0 {
				fail(w, domain.ErrNotFound)
				return
			}
			write(w, 200, out)
		}
	}
	mux.HandleFunc("GET /categories", project("categories", ""))
	mux.HandleFunc("GET /categories/tree", project("categories", ""))
	mux.HandleFunc("GET /categories/{code}", project("categories", "code"))
	mux.HandleFunc("GET /topics", project("topics", ""))
	mux.HandleFunc("GET /topics/{code}", project("topics", "code"))
	mux.HandleFunc("GET /topics/{code}/related", project("related", "code"))
	search := func(w http.ResponseWriter, r *http.Request, permission string, in domain.ReadRequest, one bool) {
		p, err := a.readScope(r, private, permission)
		if err != nil {
			fail(w, err)
			return
		}
		out, err := a.d.Reader.Search(r.Context(), p, in)
		topic, outcome := "", "NOT_FOUND"
		if len(out.Matches) > 0 {
			topic = out.Matches[0].TopicCode
			outcome = "ANSWERED"
			if out.Matches[0].Fallback {
				outcome = "TRANSLATION_FALLBACK"
			}
		}
		a.observe(r, private, in, topic, outcome, err)
		if err != nil {
			fail(w, err)
			return
		}
		if one {
			if len(out.Matches) != 1 {
				fail(w, domain.ErrNotFound)
				return
			}
			write(w, 200, out.Matches[0])
			return
		}
		write(w, 200, out)
	}
	mux.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		in, e := query(r)
		if e != nil {
			fail(w, e)
			return
		}
		in.ArticleID = r.PathValue("id")
		in.Limit = 1
		search(w, r, "help.article.read", in, true)
	})
	mux.HandleFunc("GET /topics/{code}/articles", func(w http.ResponseWriter, r *http.Request) {
		in, e := query(r)
		if e != nil {
			fail(w, e)
			return
		}
		in.TopicCode = r.PathValue("code")
		search(w, r, "help.article.read", in, false)
	})
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		in, e := query(r)
		if e != nil {
			fail(w, e)
			return
		}
		if in.Query == "" {
			fail(w, domain.ErrInvalid)
			return
		}
		search(w, r, "help.search.read", in, false)
	})
	if private {
		mux.HandleFunc("POST /search", func(w http.ResponseWriter, r *http.Request) {
			var in domain.ReadRequest
			if e := decode(w, r, &in); e != nil {
				fail(w, e)
				return
			}
			search(w, r, "help.search.read", in, false)
		})
	}
	mux.HandleFunc("POST /resolve", func(w http.ResponseWriter, r *http.Request) {
		p, e := a.readScope(r, private, "help.search.read")
		if e != nil {
			fail(w, e)
			return
		}
		var in domain.ReadRequest
		if e = decode(w, r, &in); e != nil {
			fail(w, e)
			return
		}
		out, e := a.d.Reader.Resolve(r.Context(), p, in)
		topic, outcome := "", out.Status
		if out.Match != nil {
			topic = out.Match.TopicCode
			if out.Match.Fallback {
				outcome = "TRANSLATION_FALLBACK"
			}
		}
		a.observe(r, private, in, topic, outcome, e)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, out)
	})
	if private {
		mux.HandleFunc("GET /capabilities", a.capabilities)
		mux.HandleFunc("GET /catalog/version", func(w http.ResponseWriter, r *http.Request) {
			if _, e := a.readScope(r, true, "help.catalog.read"); e != nil {
				fail(w, e)
				return
			}
			out, e := a.d.Reader.Search(r.Context(), nil, domain.ReadRequest{Locale: "ru", Limit: 1})
			if e != nil {
				fail(w, e)
				return
			}
			write(w, 200, map[string]int64{"release_version": out.Release})
		})
	}
}
func (a api) adminRoutes(mux *http.ServeMux) {
	a.editorialReads(mux)
	mux.HandleFunc("GET /capability-registry", a.actorRegistry)
	mux.HandleFunc("POST /catalog/capability-preview", a.capabilityPreview)
	mux.HandleFunc("GET /analytics", a.usageReport)
	edit := func(kind string, create, archive bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s, e := a.session(r, true)
			if e != nil {
				fail(w, e)
				return
			}
			var in domain.Edit
			if e = decode(w, r, &in); e != nil {
				fail(w, e)
				return
			}
			if in.Permission() != "help."+kind+".manage" {
				fail(w, domain.ErrInvalid)
				return
			}
			var id, status string
			switch kind {
			case "category":
				id, status = in.Category.ID, in.Category.Status
			case "topic":
				id, status = in.Topic.ID, in.Topic.Status
			case "article":
				id, status = in.Article.ID, in.Article.Status
			}
			if create && id != "" || !create && (id == "" || id != r.PathValue("id")) || archive && status != "ARCHIVED" {
				fail(w, domain.ErrInvalid)
				return
			}
			out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Edit(r.Context(), s.Principal, in)
			if e != nil {
				fail(w, e)
				return
			}
			write(w, 200, out)
		}
	}
	for _, kind := range []string{"category", "topic", "article"} {
		path := "/" + kind + "s"
		if kind == "category" {
			path = "/categories"
		}
		mux.HandleFunc("POST "+path, edit(kind, true, false))
		update := path + "/{id}"
		if kind == "article" {
			update += "/draft"
		}
		mux.HandleFunc("PATCH "+update, edit(kind, false, false))
		mux.HandleFunc("POST "+path+"/{id}/archive", edit(kind, false, true))
	}
	mux.HandleFunc("GET /catalog/status", func(w http.ResponseWriter, r *http.Request) {
		s, e := a.session(r, true)
		if e != nil {
			fail(w, e)
			return
		}
		out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Status(r.Context(), s.Principal)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, out)
	})
	mux.HandleFunc("POST /catalog/validate", func(w http.ResponseWriter, r *http.Request) {
		s, e := a.session(r, true)
		if e != nil {
			fail(w, e)
			return
		}
		out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Validate(r.Context(), s.Principal)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, out)
	})
	publish := func(rollback bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s, e := a.session(r, true)
			if e != nil {
				fail(w, e)
				return
			}
			var in domain.Publish
			if e = decode(w, r, &in); e != nil {
				fail(w, e)
				return
			}
			if rollback {
				n, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
				if err != nil || n < 1 || in.RollbackVersion != n {
					fail(w, domain.ErrInvalid)
					return
				}
			} else if in.RollbackVersion != 0 {
				fail(w, domain.ErrInvalid)
				return
			}
			out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Publish(r.Context(), s.Principal, in)
			if e != nil {
				fail(w, e)
				return
			}
			write(w, 200, out)
		}
	}
	mux.HandleFunc("POST /catalog/publish", publish(false))
	mux.HandleFunc("POST /releases/{version}/rollback", publish(true))
}
