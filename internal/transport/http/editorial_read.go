package httptransport

import (
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/usecase/editorial"
	"net/http"
	"strconv"
)

func pageParams(r *http.Request, max int) (int, int, error) {
	limit, offset := 10, 0
	for _, p := range []struct {
		name  string
		value *int
	}{{"limit", &limit}, {"offset", &offset}} {
		if raw := r.URL.Query().Get(p.name); raw != "" {
			v, e := strconv.Atoi(raw)
			if e != nil {
				return 0, 0, domain.ErrInvalid
			}
			*p.value = v
		}
	}
	if limit < 1 || limit > max || offset < 0 || offset > 10000 {
		return 0, 0, domain.ErrInvalid
	}
	return limit, offset, nil
}
func (a api) editorialReads(mux *http.ServeMux) {
	for _, kind := range []string{"category", "topic", "article"} {
		path := "/" + kind + "s"
		if kind == "category" {
			path = "/categories"
		}
		handler := func(w http.ResponseWriter, r *http.Request) {
			s, e := a.session(r, true)
			if e != nil {
				fail(w, e)
				return
			}
			limit, offset, e := pageParams(r, 20)
			if e != nil {
				fail(w, e)
				return
			}
			var version int64
			if raw := r.PathValue("version"); raw != "" {
				version, e = strconv.ParseInt(raw, 10, 64)
				if e != nil || version < 1 {
					fail(w, domain.ErrInvalid)
					return
				}
			}
			out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Drafts(r.Context(), s.Principal, domain.DraftRequest{Kind: kind, ID: r.PathValue("id"), Version: version, Limit: limit, Offset: offset})
			if e != nil {
				fail(w, e)
				return
			}
			write(w, 200, out)
		}
		mux.HandleFunc("GET "+path, handler)
		mux.HandleFunc("GET "+path+"/{id}", handler)
		mux.HandleFunc("GET "+path+"/{id}/revisions/{version}", handler)
	}
	mux.HandleFunc("POST /catalog/preview", func(w http.ResponseWriter, r *http.Request) {
		s, e := a.session(r, true)
		if e != nil {
			fail(w, e)
			return
		}
		var in domain.PreviewRequest
		if e = decode(w, r, &in); e != nil {
			fail(w, e)
			return
		}
		out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Preview(r.Context(), s.Principal, in)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, out)
	})
	mux.HandleFunc("GET /releases", func(w http.ResponseWriter, r *http.Request) {
		s, e := a.session(r, true)
		if e != nil {
			fail(w, e)
			return
		}
		l, o, e := pageParams(r, 100)
		if e != nil {
			fail(w, e)
			return
		}
		out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Releases(r.Context(), s.Principal, l, o)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, map[string]any{"items": out})
	})
	mux.HandleFunc("GET /audit", func(w http.ResponseWriter, r *http.Request) {
		s, e := a.session(r, true)
		if e != nil {
			fail(w, e)
			return
		}
		l, o, e := pageParams(r, 100)
		if e != nil {
			fail(w, e)
			return
		}
		out, e := (editorial.Service{Store: a.d.Editor, Auth: s}).Audit(r.Context(), s.Principal, l, o)
		if e != nil {
			fail(w, e)
			return
		}
		write(w, 200, map[string]any{"items": out})
	})
}
