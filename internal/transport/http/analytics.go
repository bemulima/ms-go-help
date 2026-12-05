package httptransport

import (
	"context"
	"errors"
	"github.com/bemulima/ms-go-help/internal/domain"
	"net/http"
	"time"
)

func (a api) observe(r *http.Request, private bool, in domain.ReadRequest, topic, outcome string, err error) {
	if a.d.Usage == nil {
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrConflict):
			outcome = "STALE_REFERENCE"
		case errors.Is(err, domain.ErrNotFound):
			outcome = "NOT_FOUND"
		case errors.Is(err, domain.ErrInvalid), errors.Is(err, domain.ErrForbidden):
			return
		default:
			outcome = "DEPENDENCY_UNAVAILABLE"
		}
		topic = ""
	}
	channel := "GUEST"
	if r.Header.Get("Authorization") != "" {
		channel = "WEB"
	}
	// Invoked only after readScope has admitted the exact credential.
	if private {
		switch r.Header.Get("X-Service-Name") {
		case "ms-go-teacher-agent":
			channel = "TEACHER"
		case "ms-go-mcp":
			channel = "MCP"
		default:
			return
		}
	}
	event := domain.UsageEvent{TopicCode: topic, Intent: in.Intent, Locale: in.Locale, Channel: channel, Outcome: outcome}
	if !event.Valid() {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
	defer cancel()
	// Analytics failure cannot change an admitted read response.
	_ = a.d.Usage.RecordUsage(ctx, event)
}

func (a api) usageReport(w http.ResponseWriter, r *http.Request) {
	s, e := a.session(r, true)
	if e != nil {
		fail(w, e)
		return
	}
	if e = s.Require(r.Context(), s.Principal, "help.analytics.read"); e != nil {
		fail(w, e)
		return
	}
	if a.d.Analytics == nil {
		fail(w, domain.ErrUnavailable)
		return
	}
	l, o, e := pageParams(r, 100)
	if e != nil {
		fail(w, e)
		return
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	from, to := today.AddDate(0, 0, -6), today
	if v := r.URL.Query().Get("from"); v != "" {
		from, e = time.Parse("2006-01-02", v)
		if e != nil {
			fail(w, domain.ErrInvalid)
			return
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		to, e = time.Parse("2006-01-02", v)
		if e != nil {
			fail(w, domain.ErrInvalid)
			return
		}
	}
	q := domain.UsageQuery{From: from, To: to, Limit: l, Offset: o}
	if !q.Valid() {
		fail(w, domain.ErrInvalid)
		return
	}
	out, e := a.d.Analytics.ReadUsage(r.Context(), q)
	if e != nil {
		fail(w, e)
		return
	}
	write(w, 200, out)
}
