package user

import (
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"0812-3456-7890":    "+6281234567890",
		"+62 812 3456 7890": "+6281234567890",
		"6281234567890":     "+6281234567890",
	} {
		if got, err := NormalizePhone(in); err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "12", "+1 555 0100", "0012345678"} {
		if got, err := NormalizePhone(in); err == nil {
			t.Errorf("NormalizePhone(%q) = %q, want an error", in, got)
		}
	}
}

func TestLoginUsernames(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"owner@corp.test":   "owner@corp.test",
		"Owner@Corp.test":   "owner@corp.test,Owner@Corp.test",
		"081234567890":      "081234567890,+6281234567890",
		"0812-3456-7890":    "081234567890,+6281234567890,0812-3456-7890",
		"+62 812 3456 7890": "081234567890,+6281234567890,+62 812 3456 7890",
		"admin":             "admin",
	} {
		if got := strings.Join(LoginUsernames(in), ","); got != want {
			t.Errorf("LoginUsernames(%q) = %q, want %q", in, got, want)
		}
	}
}
