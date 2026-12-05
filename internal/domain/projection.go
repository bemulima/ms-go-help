package domain

import "context"

type CategoryItem struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	ParentCode  string `json:"parent_code,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Locale      string `json:"locale"`
	SortOrder   int    `json:"sort_order"`
}
type TopicItem struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	CategoryCode string `json:"category_code"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Locale       string `json:"locale"`
	SortOrder    int    `json:"sort_order"`
}
type CatalogProjection struct {
	SchemaVersion string         `json:"schema_version"`
	Release       int64          `json:"release_version"`
	Categories    []CategoryItem `json:"categories,omitempty"`
	Topics        []TopicItem    `json:"topics,omitempty"`
	Truncated     bool           `json:"truncated"`
}
type ProjectionReader interface {
	ProjectPublished(context.Context, AccessScope, ReadRequest, string, string) (CatalogProjection, error)
}
