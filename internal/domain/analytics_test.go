package domain

import (
	"testing"
	"time"
)

func TestUsageDimensionsAndBounds(t *testing.T) {
	v := UsageEvent{TopicCode: "actor.identity", Intent: "help.identity", Locale: "ru", Channel: "TEACHER", Outcome: "ANSWERED"}
	if !v.Valid() {
		t.Fatal("valid event rejected")
	}
	for _, bad := range []UsageEvent{{Locale: "raw question", Channel: "TEACHER", Outcome: "ANSWERED"}, {TopicCode: "raw question", Locale: "ru", Channel: "TEACHER", Outcome: "ANSWERED"}, {Locale: "ru", Channel: "UNTRUSTED", Outcome: "ANSWERED"}} {
		if bad.Valid() {
			t.Fatal("unbounded dimension admitted")
		}
	}
	now := time.Now().UTC()
	if !(UsageQuery{From: now.AddDate(0, 0, -89), To: now, Limit: 100}).Valid() {
		t.Fatal("bounded date range rejected")
	}
	if (UsageQuery{From: now.AddDate(0, 0, -90), To: now, Limit: 100}).Valid() {
		t.Fatal("unbounded range admitted")
	}
}
