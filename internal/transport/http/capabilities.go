package httptransport

import (
	"net/http"
	"strconv"

	"github.com/bemulima/ms-go-help/internal/domain"
)

func (a api) capabilities(w http.ResponseWriter, r *http.Request) {
	if _, err := a.readScope(r, true, "help.catalog.read"); err != nil {
		fail(w, err)
		return
	}
	q := r.URL.Query()
	if len(q) != 3 || len(q["actor_type"]) != 1 || len(q["locale"]) != 1 || len(q["expected_release"]) != 1 {
		fail(w, domain.ErrInvalid)
		return
	}
	release, err := strconv.ParseInt(q.Get("expected_release"), 10, 64)
	if err != nil {
		fail(w, domain.ErrInvalid)
		return
	}
	out, err := a.d.Reader.Capabilities(r.Context(), domain.CapabilityLookup{
		ActorType: q.Get("actor_type"), Locale: q.Get("locale"), ExpectedRelease: release,
	})
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}
