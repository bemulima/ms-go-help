package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCAP77CapabilityCommandsUseExactOwnerRoutes(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer synthetic-editor" || r.URL.RawQuery != "" {
			t.Error("authorization or unexpected query")
		}
		switch calls {
		case 1:
			if r.Method != "GET" || r.URL.Path != "/admin/v1/capability-registry" {
				t.Error("registry route")
			}
		case 2:
			if r.Method != "POST" || r.URL.Path != "/admin/v1/catalog/capability-preview" {
				t.Error("preview route")
			}
			var in map[string]any
			if json.NewDecoder(r.Body).Decode(&in) != nil || len(in) != 2 || in["expected_draft_version"] != float64(42) || in["locale"] != "ky" {
				t.Error("preview must carry exact draft and locale only")
			}
		default:
			t.Error("unexpected owner call")
		}
		_, _ = w.Write([]byte("{\"simulated\":true}"))
	}))
	defer server.Close()
	env := func(k string) string {
		switch k {
		case "HELP_API_ORIGIN":
			return server.URL
		case "HELP_ACCESS_TOKEN":
			return "synthetic-editor"
		}
		return ""
	}
	for _, args := range [][]string{{"capability", "registry"}, {"capability", "preview", "--expected-draft-version", "42", "--locale", "ky"}} {
		var out bytes.Buffer
		if err := Run(context.Background(), args, &out, io.Discard, env); err != nil || !strings.Contains(out.String(), "simulated") {
			t.Fatalf("command failed: %v", err)
		}
	}
	for _, args := range [][]string{
		{"capability", "preview"},
		{"capability", "preview", "--expected-draft-version", "42", "--locale", "invalid"},
		{"capability", "preview", "--expected-draft-version", "42", "--role", "admin"},
		{"capability", "preview", "--expected-draft-version", "42", "--actor", "mentor"},
	} {
		if Run(context.Background(), args, io.Discard, io.Discard, env) == nil {
			t.Fatal("invalid preview admitted")
		}
	}
	if calls != 2 {
		t.Fatalf("invalid input reached owner: %d", calls)
	}
}

func TestCAP77CapabilityCommandsDoNotBypassOwnerDenial(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	env := func(k string) string {
		if k == "HELP_API_ORIGIN" {
			return server.URL
		}
		return "synthetic-student"
	}
	for _, args := range [][]string{{"capability", "registry"}, {"capability", "preview", "--expected-draft-version", "42"}} {
		err := Run(context.Background(), args, io.Discard, io.Discard, env)
		if err == nil || !strings.Contains(err.Error(), "HTTP 403") {
			t.Fatalf("owner denial lost: %v", err)
		}
	}
	if calls != 2 {
		t.Fatal("unexpected owner call count")
	}
}
