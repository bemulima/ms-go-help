package domain

import (
	"reflect"
	"testing"
)

func TestLocaleOrder(t *testing.T) {
	for _, tc := range []struct {
		locale string
		want   []string
	}{
		{"ky", []string{"ky", "ru", "en"}}, {"ru", []string{"ru", "en"}}, {"en", []string{"en", "ru"}},
	} {
		if got := LocaleOrder(tc.locale); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%v != %v", got, tc.want)
		}
	}
	if ValidLocale("RU") || ValidLocale("fr") {
		t.Fatal("unexpected locale")
	}
}
func TestCodes(t *testing.T) {
	if !ValidCode("auth.password_reset") || !ValidCode("sandbox.environment.variables") {
		t.Fatal("valid code rejected")
	}
	for _, code := range []string{"", "Auth", "auth..password", "../auth", "auth/password", "auth."} {
		if ValidCode(code) {
			t.Fatalf("accepted %q", code)
		}
	}
}
