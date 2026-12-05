package editorial

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type deny struct{}

func (deny) Require(context.Context, domain.Principal, string) error { return domain.ErrForbidden }

type spy struct {
	domain.EditorialStore
	writes int
}

func (s *spy) ApplyEdit(context.Context, domain.Principal, domain.Edit) (domain.Receipt, error) {
	s.writes++
	return domain.Receipt{}, nil
}
func TestDeniedEditDoesNotCallStore(t *testing.T) {
	s := &spy{}
	svc := Service{Store: s, Auth: deny{}}
	e := domain.Edit{Metadata: domain.Metadata{IdempotencyKey: "x"}, Category: &domain.CategoryDraft{Code: "auth", Status: "ACTIVE", Translations: []domain.NameTranslation{{Locale: "ru", Title: "Auth"}}}}
	_, err := svc.Edit(context.Background(), domain.Principal{ID: "00000000-0000-0000-0000-000000000001"}, e)
	if !errors.Is(err, domain.ErrForbidden) || s.writes != 0 {
		t.Fatalf("err=%v writes=%d", err, s.writes)
	}
}
