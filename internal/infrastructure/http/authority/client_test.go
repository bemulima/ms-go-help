package authority

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVerifyUsesAuthFrontendSessionContract(t *testing.T) {
	const principal = "11111111-1111-4111-8111-111111111111"
	const session = "22222222-2222-4222-8222-222222222222"
	token := strings.Repeat("r", 48)
	for _, test := range []struct {
		name, claims string
		accepted     bool
	}{
		{"frontend access", fmt.Sprintf(`{"sid":%q,"role":"admin","exp":4102444800}`, session), true},
		{"refresh", fmt.Sprintf(`{"sid":%q,"typ":"refresh"}`, session), false},
		{"typed assertion", fmt.Sprintf(`{"sid":%q,"typ":null}`, session), false},
		{"missing session", `{"role":"admin"}`, false},
		{"different subject", fmt.Sprintf(`{"sid":%q,"sub":%q}`, session, session), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/auth/verify" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"user_id":%q,"claims":%s}`, principal, test.claims)
			}))
			defer auth.Close()
			var reads atomic.Int32
			rbac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reads.Add(1)
				if r.URL.Path != "/private/help/v1/principals/"+principal+"/access" ||
					r.Header.Get("X-Internal-Token") != token || r.Header.Get("X-Service-Name") != "ms-go-help" {
					http.Error(w, "unexpected access request", http.StatusForbidden)
					return
				}
				fmt.Fprintf(w, `{"schema_version":"rbac.help-access.v1","subject":%q,"role":"student","permissions":["help.article.read"]}`, principal)
			}))
			defer rbac.Close()
			client, err := New(auth.URL, rbac.URL, token)
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.Verify(context.Background(), "frontend-bearer")
			if !test.accepted {
				if err == nil || reads.Load() != 0 {
					t.Fatalf("invalid Auth response reached RBAC: reads=%d err=%v", reads.Load(), err)
				}
				return
			}
			if err != nil || reads.Load() != 1 || result.Principal.ID != principal || result.Role != "student" {
				t.Fatalf("verified owner session did not resolve: reads=%d result=%+v err=%v", reads.Load(), result, err)
			}
		})
	}
}
