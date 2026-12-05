package domain

import "testing"

func TestResolveAmbiguousAndAvailability(t *testing.T) {
	r := SearchResult{Release: 2, Matches: []Match{{Article: Article{TopicCode: "auth.login"}, Score: 900}, {Article: Article{TopicCode: "auth.password_reset"}, Score: 900}}}
	if got := ResolveResult(r, "help.feature_usage"); got.Status != "CLARIFICATION_REQUIRED" || got.Match != nil {
		t.Fatalf("%+v", got)
	}
	r.Matches = r.Matches[:1]
	if got := ResolveResult(r, "help.availability"); got.Status != "ANSWERED" || got.Availability != "UNKNOWN" {
		t.Fatalf("%+v", got)
	}
}
func TestGuestCannotAssertScope(t *testing.T) {
	if err := (AccessScope{Roles: []string{"admin"}}).Validate(); err == nil {
		t.Fatal("unverified role admitted")
	}
}
