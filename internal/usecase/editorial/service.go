package editorial

import (
	"context"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type Service struct {
	Store domain.EditorialStore
	Auth  domain.Authorizer
}

func (s Service) require(ctx context.Context, p domain.Principal, permission string) error {
	if s.Auth == nil || s.Store == nil {
		return domain.ErrUnavailable
	}
	if !domain.ValidID(p.ID) {
		return domain.ErrForbidden
	}
	return s.Auth.Require(ctx, p, permission)
}
func (s Service) Edit(ctx context.Context, p domain.Principal, e domain.Edit) (domain.Receipt, error) {
	if err := e.Validate(); err != nil {
		return domain.Receipt{}, err
	}
	if err := s.require(ctx, p, e.Permission()); err != nil {
		return domain.Receipt{}, err
	}
	// Embedded translations, aliases and conditions need their own grants,
	// even when replaced together in one revision.
	grants := []string{"help.translation.manage"}
	if e.Topic != nil {
		grants = append(grants, "help.alias.manage")
		if domain.IsCapabilityTopic(e.Topic.Code) {
			grants = append(grants, "help.capability.manage")
		}
	}
	if e.Article != nil {
		grants = append(grants, "help.condition.manage")
	}
	for _, g := range grants {
		if err := s.require(ctx, p, g); err != nil {
			return domain.Receipt{}, err
		}
	}
	return s.Store.ApplyEdit(ctx, p, e)
}
func (s Service) Publish(ctx context.Context, p domain.Principal, in domain.Publish) (domain.Receipt, error) {
	if !in.Metadata.Valid() || in.ExpectedRelease < 0 || in.RollbackVersion < 0 {
		return domain.Receipt{}, domain.ErrInvalid
	}
	permission := "help.catalog.publish"
	if in.RollbackVersion > 0 {
		permission = "help.catalog.rollback"
	}
	if err := s.require(ctx, p, permission); err != nil {
		return domain.Receipt{}, err
	}
	return s.Store.PublishCatalog(ctx, p, in)
}
func (s Service) Status(ctx context.Context, p domain.Principal) (domain.CatalogStatus, error) {
	if err := s.require(ctx, p, "help.catalog.preview"); err != nil {
		return domain.CatalogStatus{}, err
	}
	return s.Store.Status(ctx)
}
func (s Service) Validate(ctx context.Context, p domain.Principal) (domain.CatalogStatus, error) {
	if err := s.require(ctx, p, "help.catalog.validate"); err != nil {
		return domain.CatalogStatus{}, err
	}
	return s.Store.ValidateDraft(ctx)
}
