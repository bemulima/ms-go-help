package domain

import "testing"

func TestDraftAndPreviewBounds(t *testing.T) {
	for _, r := range []DraftRequest{{Kind: "sql"}, {Kind: "article", Limit: 21}, {Kind: "topic", Version: 1}, {Kind: "category", Offset: -1}} {
		if _, e := r.Normalized(); e == nil {
			t.Fatalf("invalid draft request accepted: %+v", r)
		}
	}
	if (PreviewRequest{ArticleID: "11111111-1111-4111-8111-111111111111", Locale: "ru", Role: "owner"}).Valid() {
		t.Fatal("unrecognized role")
	}
}
