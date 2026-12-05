package httptransport

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/usecase/resolution"
)

type readerSpy struct{ calls int }

func (s *readerSpy) SearchPublished(_ context.Context, scope domain.AccessScope, _ domain.ReadRequest) (domain.SearchResult, error) {
	s.calls++
	if scope.Subject != "" {
		panic("unverified subject")
	}
	return domain.SearchResult{SchemaVersion: "help.search.v1", Release: 1}, nil
}
func TestPrivateAndAdminDenyBeforeOwner(t *testing.T) {
	s := &readerSpy{}
	h := NewRouter(Dependencies{Reader: resolution.Service{Store: s}, TeacherToken: strings.Repeat("x", 40)})
	for _, tc := range []struct {
		path, token, service string
		want                 int
	}{{"/internal/help/v1/search?q=auth", "", "ms-go-teacher-agent", 403}, {"/internal/help/v1/search?q=auth", strings.Repeat("x", 40), "ms-go-teacher-agent", 200}, {"/api/v1/search?q=auth", "", "", 200}, {"/admin/v1/catalog/status", "", "", 403}} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.token != "" {
			r.Header.Set("X-Internal-Token", tc.token)
		}
		if tc.service != "" {
			r.Header.Set("X-Service-Name", tc.service)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s: %d != %d", tc.path, w.Code, tc.want)
		}
	}
	if s.calls != 2 {
		t.Fatalf("calls=%d", s.calls)
	}
}
