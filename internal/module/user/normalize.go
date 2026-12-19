package user

import (
	"net/mail"
	"strings"
	"unicode"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// Password length bounds for every password the platform sets or changes.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 72
)

func invalid(field, msg string) error {
	return apperror.Validation([]apperror.ErrorDetail{{Field: field, Message: msg}})
}

// NormalizeEmail trims and lower-cases an email and checks it is a single plain address with a
// dotted domain (rejects "a@b", display names, etc.).
func NormalizeEmail(raw string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" {
		return "", invalid("email", "is required")
	}
	if len(e) > 320 {
		return "", invalid("email", "is too long")
	}
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e || addr.Name != "" {
		return "", invalid("email", "must be a valid email address")
	}
	at := strings.LastIndex(e, "@")
	domain := e[at+1:]
	if at < 1 || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") ||
		strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return "", invalid("email", "must be a valid email address")
	}
	return e, nil
}

// NormalizePhone accepts an Indonesian phone number written as 08…, 62… or +62… (spaces, dashes,
// dots and parentheses allowed) and returns it in E.164 form (+62…). The national number must be
// 8–12 digits and not start with 0, e.g. 0812-3456-7890 → +6281234567890.
func NormalizePhone(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", invalid("phone_number", "is required")
	}
	plus := strings.HasPrefix(s, "+")
	var digits strings.Builder
	for i, r := range s {
		switch {
		case unicode.IsDigit(r):
			digits.WriteRune(r)
		case r == '+' && i == 0:
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return "", invalid("phone_number", "is not a valid phone number")
		}
	}
	d := digits.String()
	var national string
	switch {
	case plus && strings.HasPrefix(d, "62"):
		national = d[2:]
	case plus:
		return "", invalid("phone_number", "must be an Indonesian number (+62)")
	case strings.HasPrefix(d, "62"):
		national = d[2:]
	case strings.HasPrefix(d, "0"):
		national = d[1:]
	default:
		return "", invalid("phone_number", "is not a valid phone number")
	}
	if len(national) < 8 || len(national) > 12 || national[0] == '0' {
		return "", invalid("phone_number", "is not a valid phone number")
	}
	return "+62" + national, nil
}

// ValidPassword checks the length bounds shared by every password.
func ValidPassword(field, p string) error {
	if len([]rune(p)) < MinPasswordLength {
		return invalid(field, "must be at least 8 characters")
	}
	if len(p) > MaxPasswordLength {
		return invalid(field, "must be at most 72 characters")
	}
	return nil
}

// NormalizeName collapses whitespace and checks the 255-character column.
func NormalizeName(field, raw string) (string, error) {
	n := strings.Join(strings.Fields(raw), " ")
	if n == "" {
		return "", invalid(field, "is required")
	}
	if len(n) > 255 {
		return "", invalid(field, "is too long")
	}
	return n, nil
}

// LoginUsernames lists the user_credential.username values to try, in order, for what the user
// typed: the stored form first (lower-cased email, or the phone in 08… form), then for a phone
// the +62… form, then the input as typed.
func LoginUsernames(raw string) []string {
	raw = strings.TrimSpace(raw)
	var names []string
	if strings.Contains(raw, "@") {
		if e, err := NormalizeEmail(raw); err == nil {
			names = append(names, e)
		}
	} else if p, err := NormalizePhone(raw); err == nil {
		names = append(names, PhoneUsername(p), p)
	}
	names = append(names, raw, strings.ToLower(raw)) // usernames are stored lower-case
	out := names[:0]
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
