package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCLIUsesPublicOwnerAndRequiresTokenForPublish(t *testing.T) {
	calls := 0
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/search" || r.URL.Query().Get("q") != "password" {
			t.Error("wrong route")
		}
		_, _ = w.Write([]byte("{\"release_version\":1}"))
	}))
	defer h.Close()
	env := func(k string) string {
		if k == "HELP_API_ORIGIN" {
			return h.URL
		}
		return ""
	}
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"search", "--query", "password"}, &out, io.Discard, env); err != nil || !strings.Contains(out.String(), "release_version") {
		t.Fatalf("%s %v", out.String(), err)
	}
	if err := Run(context.Background(), []string{"catalog", "publish", "--expected-release", "0", "--expected-draft-version", "1", "--idempotency-key", "test"}, &out, io.Discard, env); err == nil {
		t.Fatal("publish without token")
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}
