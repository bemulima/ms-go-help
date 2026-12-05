package config

import "strings"

func ValidServiceToken(v string) bool {
	if len(v) < 32 || len(v) > 4096 || strings.IndexFunc(v, func(r rune) bool { return r < 33 || r > 126 || r == ',' }) >= 0 {
		return false
	}
	for _, s := range []string{"placeholder", "change-me", "replace-me", "example", "${"} {
		if strings.Contains(strings.ToLower(v), s) {
			return false
		}
	}
	return true
}
