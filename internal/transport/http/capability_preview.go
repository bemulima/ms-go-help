package httptransport

import (
	"net/http"

	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/usecase/editorial"
)

func (a api) capabilityPreview(w http.ResponseWriter, r *http.Request) {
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
	var in domain.CapabilityPreviewRequest
	if err = decode(w, r, &in); err != nil {
		fail(w, err)
		return
	}
	renderer, ok := a.d.Registry.(domain.CapabilityPreviewRenderer)
	if !ok {
		fail(w, domain.ErrUnavailable)
		return
	}
	out, err := (editorial.Service{Store: a.d.Editor, Auth: session}).PreviewCapabilities(r.Context(), session.Principal, in, renderer)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}
