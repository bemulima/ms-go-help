package httptransport

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/usecase/resolution"
)

type cap77Reader struct {
	readerSpy
	count int
}

func (s *cap77Reader) ProjectCapabilities(_ context.Context, r domain.CapabilityLookup) (domain.CapabilityProjection, error) {
	s.count++
	return domain.CapabilityProjection{SchemaVersion: domain.CapabilityProjectionVersion,
		ActorType: r.ActorType, RequestedLocale: r.Locale, Release: r.ExpectedRelease,
		Items: []domain.CapabilityTopicItem{}}, nil
}

func TestCAP77PrivateCapabilityProjectionAdmission(t *testing.T) {
	s := &cap77Reader{}
	token := strings.Repeat("x", 40)
	h := NewRouter(Dependencies{Reader: resolution.Service{Store: s}, MCPToken: token})
	path := "/internal/help/v1/capabilities?actor_type=teacher&locale=ru&expected_release=1"
	for _, tc := range []struct {
		path, token, bearer string
		want                int
	}{
		{path, "", "", 403},
		{path, token, "Bearer forged", 403},
		{path + "&student_id=forged", token, "", 400},
		{path + "&actor_type=mentor", token, "", 400},
		{strings.Replace(path, "expected_release=1", "expected_release=0", 1), token, "", 400},
		{strings.Replace(path, "/internal/help/v1/", "/api/v1/", 1), token, "", 404},
		{path, token, "", 200},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("X-Internal-Token", tc.token)
		r.Header.Set("X-Service-Name", "ms-go-mcp")
		if tc.bearer != "" {
			r.Header.Set("Authorization", tc.bearer)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s: %d != %d", tc.path, w.Code, tc.want)
		}
	}
	if s.count != 1 {
		t.Fatalf("owner calls: %d", s.count)
	}
}
