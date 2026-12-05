package catalog

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type readSpy struct{ calls int }

func (s *readSpy) GetPublicArticle(_ context.Context, id, locale string) (domain.Article, error) {
	s.calls++
	return domain.Article{ID: id, RequestedLocale: locale}, nil
}

func TestReadRejectsInvalidBeforeStorage(t *testing.T) {
	s := &readSpy{}
	r := Reader{Store: s}
	if _, err := r.GetArticle(context.Background(), "bad", "ru"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal(err)
	}
	const id = "00000000-0000-0000-0000-000000000001"
	if _, err := r.GetArticle(context.Background(), id, "bad"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal(err)
	}
	if s.calls != 0 {
		t.Fatal("invalid input reached storage")
	}
	if _, err := r.GetArticle(context.Background(), id, "ky"); err != nil || s.calls != 1 {
		t.Fatalf("calls=%d err=%v", s.calls, err)
	}
}
