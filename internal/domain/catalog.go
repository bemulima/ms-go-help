package domain

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
)

var (
	ErrInvalid     = errors.New("invalid help request")
	ErrNotFound    = errors.New("help resource not found")
	ErrConflict    = errors.New("help catalog version conflict")
	ErrForbidden   = errors.New("help operation forbidden")
	ErrUnavailable = errors.New("help dependency unavailable")
)

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

func ValidCode(s string) bool { return len(s) <= 160 && codePattern.MatchString(s) }

func Locales() []string { return []string{"ru", "en", "kk", "ky", "uz", "tg", "tk"} }
func ValidLocale(s string) bool {
	for _, locale := range Locales() {
		if s == locale {
			return true
		}
	}
	return false
}

// LocaleOrder is deterministic and never claims the fallback is the requested language.
func LocaleOrder(locale string) []string {
	out := []string{locale}
	for _, fallback := range []string{"ru", "en"} {
		if fallback != locale {
			out = append(out, fallback)
		}
	}
	return out
}

type Article struct {
	ID              string          `json:"id"`
	RevisionID      string          `json:"revision_id"`
	Version         int64           `json:"revision"`
	Release         int64           `json:"release_version"`
	TopicCode       string          `json:"topic_code"`
	Variant         string          `json:"variant"`
	RequestedLocale string          `json:"requested_locale"`
	Locale          string          `json:"locale"`
	Fallback        bool            `json:"fallback"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	Content         string          `json:"content"`
	Format          string          `json:"content_format"`
	Steps           json.RawMessage `json:"steps"`
	Links           json.RawMessage `json:"links"`
}

// PublicReader is intentionally public-only. It cannot authorize restricted
// material using an asserted role or actor type supplied by a caller.
type PublicReader interface {
	GetPublicArticle(context.Context, string, string) (Article, error)
}
