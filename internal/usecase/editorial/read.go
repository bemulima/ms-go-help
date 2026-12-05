package editorial

import (
	"context"
	"github.com/bemulima/ms-go-help/internal/domain"
)

func (s Service) reader(ctx context.Context, p domain.Principal, permission string) (domain.EditorialReader, error) {
	if err := s.require(ctx, p, permission); err != nil {
		return nil, err
	}
	r, ok := s.Store.(domain.EditorialReader)
	if !ok {
		return nil, domain.ErrUnavailable
	}
	return r, nil
}
func (s Service) Drafts(ctx context.Context, p domain.Principal, in domain.DraftRequest) (domain.DraftPage, error) {
	in, err := in.Normalized()
	if err != nil {
		return domain.DraftPage{}, err
	}
	r, err := s.reader(ctx, p, "help.catalog.preview")
	if err != nil {
		return domain.DraftPage{}, err
	}
	return r.ReadDrafts(ctx, in)
}
func (s Service) Preview(ctx context.Context, p domain.Principal, in domain.PreviewRequest) (domain.PreviewResult, error) {
	if !in.Valid() {
		return domain.PreviewResult{}, domain.ErrInvalid
	}
	r, err := s.reader(ctx, p, "help.catalog.preview")
	if err != nil {
		return domain.PreviewResult{}, err
	}
	return r.PreviewDraft(ctx, in)
}
func (s Service) Releases(ctx context.Context, p domain.Principal, limit, offset int) ([]domain.ReleaseRecord, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return nil, domain.ErrInvalid
	}
	r, e := s.reader(ctx, p, "help.catalog.preview")
	if e != nil {
		return nil, e
	}
	return r.ReadReleases(ctx, limit, offset)
}
func (s Service) Audit(ctx context.Context, p domain.Principal, limit, offset int) ([]domain.AuditRecord, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return nil, domain.ErrInvalid
	}
	r, e := s.reader(ctx, p, "help.audit.read")
	if e != nil {
		return nil, e
	}
	return r.ReadAudit(ctx, limit, offset)
}
