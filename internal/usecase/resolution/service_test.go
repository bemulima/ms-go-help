package resolution

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type spy struct{ calls int }

func (s *spy) SearchPublished(context.Context, domain.AccessScope, domain.ReadRequest) (domain.SearchResult, error) {
	s.calls++
	return domain.SearchResult{}, nil
}

type brokenScope struct{}

func (brokenScope) CurrentScope(context.Context) (domain.AccessScope, error) {
	return domain.AccessScope{}, domain.ErrForbidden
}
func TestCredentialFailureDoesNotDowngradeToGuest(t *testing.T) {
	store := &spy{}
	svc := Service{Store: store}
	_, err := svc.Search(context.Background(), brokenScope{}, domain.ReadRequest{Locale: "ru"})
	if !errors.Is(err, domain.ErrForbidden) || store.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, store.calls)
	}
}
