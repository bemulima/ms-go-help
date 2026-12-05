package domain

import (
	"context"
	"time"
)

// UsageEvent is an aggregate dimension only: never a user ID, raw query,
// message, article body, actor identity or request identifier.
type UsageEvent struct {
	TopicCode string
	Intent    string
	Locale    string
	Channel   string
	Outcome   string
}

func (e UsageEvent) Valid() bool {
	if e.TopicCode != "" && !ValidCode(e.TopicCode) || e.Intent != "" && !ValidIntent(e.Intent) || !ValidLocale(e.Locale) {
		return false
	}
	switch e.Channel {
	case "GUEST", "WEB", "TEACHER", "MCP":
	default:
		return false
	}
	switch e.Outcome {
	case "ANSWERED", "NOT_FOUND", "CLARIFICATION_REQUIRED", "TRANSLATION_FALLBACK", "STALE_REFERENCE", "DEPENDENCY_UNAVAILABLE":
		return true
	}
	return false
}

type UsageRecorder interface {
	RecordUsage(context.Context, UsageEvent) error
}
type UsageQuery struct {
	From, To      time.Time
	Limit, Offset int
}

func (q UsageQuery) Valid() bool {
	return !q.From.IsZero() && !q.To.Before(q.From) && q.To.Sub(q.From) <= 89*24*time.Hour && q.Limit >= 1 && q.Limit <= 100 && q.Offset >= 0 && q.Offset <= 10000
}

type DailyUsage struct {
	Date      string `json:"date"`
	TopicCode string `json:"topic_code"`
	Intent    string `json:"intent"`
	Locale    string `json:"locale"`
	Channel   string `json:"channel"`
	Outcome   string `json:"outcome"`
	Count     int64  `json:"count"`
}
type MissingTranslation struct {
	Locale string `json:"locale"`
	Count  int64  `json:"count"`
}
type UsageReport struct {
	Items               []DailyUsage         `json:"items"`
	MissingTranslations []MissingTranslation `json:"missing_translations"`
	Truncated           bool                 `json:"truncated"`
}
type AnalyticsReader interface {
	ReadUsage(context.Context, UsageQuery) (UsageReport, error)
}
