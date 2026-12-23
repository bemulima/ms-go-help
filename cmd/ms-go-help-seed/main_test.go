package main

import "testing"

func TestDraftComparison(t *testing.T) {
	a := canonical([]byte(`{"code":"x","translations":[{"locale":"ru"},{"locale":"en"}]}`))
	b := canonical([]byte(`{"id":"test","expected_revision":1,"code":"x","translations":[{"locale":"en"},{"locale":"ru"}],"aliases":[]}`))
	if a != b || a == "" {
		t.Fatal("revision metadata and order must be ignored")
	}
	if a == canonical([]byte(`{"code":"x","status":"ARCHIVED","translations":[{"locale":"en"},{"locale":"ru"}]}`)) {
		t.Fatal("status mismatch ignored")
	}
}
