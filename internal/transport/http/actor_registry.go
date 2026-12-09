package httptransport

import (
	"github.com/bemulima/ms-go-help/internal/domain"
	"net/http"
)

func (a api) actorRegistry(w http.ResponseWriter, r *http.Request) {
	session, err := a.session(r, true)
	if err != nil {
		fail(w, err)
		return
	}
	if err = session.Require(r.Context(), session.Principal, "help.catalog.preview"); err != nil {
		fail(w, err)
		return
	}
	if r.URL.RawQuery != "" {
		fail(w, domain.ErrInvalid)
		return
	}
	if a.d.Registry == nil {
		fail(w, domain.ErrUnavailable)
		return
	}
	snapshot, err := a.d.Registry.ReadActorRegistry(r.Context())
	if err != nil || !snapshot.Valid() {
		fail(w, domain.ErrUnavailable)
		return
	}
	write(w, http.StatusOK, snapshot)
}
