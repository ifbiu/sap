package validation

import "testing"

func TestHostPattern(t *testing.T) {
	ok := []string{
		"myapp.myteam.candide.local",
		"api.example.com",
		"a.b.c",
	}
	for _, h := range ok {
		if !hostPattern.MatchString(h) {
			t.Fatalf("expected valid: %q", h)
		}
	}
	bad := []string{"", "-bad.com", "foo..bar", "*.wildcard.local"}
	for _, h := range bad {
		if hostPattern.MatchString(h) {
			t.Fatalf("expected invalid: %q", h)
		}
	}
}
