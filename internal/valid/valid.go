// Package valid holds the field formats shared by the wizard, the settings and the profile.
// They repeat the checks of the UI (src/composables/useSetup.js).
package valid

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // the hub image has no time zone database
	"unicode"
	"unicode/utf8"
)

var (
	email = regexp.MustCompile(`^[^\s@<>"(),:;\[\]\\]+@[^\s@<>"(),:;\[\]\\]+\.[^\s@<>"(),:;\[\]\\]+$`)
	host  = regexp.MustCompile(`(?i)^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)
	slug  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])$`)
)

// Password limits. The upper one keeps hashing cheap to call.
const (
	PasswordMin = 12
	PasswordMax = 256
)

// Email reports whether s looks like a mail address.
func Email(s string) bool { return len(s) <= 254 && utf8.ValidString(s) && email.MatchString(s) }

// NormEmail brings an address to the form it is stored and compared in.
func NormEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Host reports whether s is a host name or an IPv4 address.
func Host(s string) bool { return len(s) <= 253 && host.MatchString(s) }

// Slug reports whether s can be the short name of an organization.
func Slug(s string) bool { return slug.MatchString(s) }

// Text reports whether s is one line of minLen to maxLen characters without control characters.
func Text(s string, minLen, maxLen int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= minLen && n <= maxLen && !strings.ContainsFunc(s, unicode.IsControl)
}

// Timezone reports whether s is an IANA time zone name.
func Timezone(s string) bool {
	if s == "" || s == "Local" {
		return false
	}
	_, err := time.LoadLocation(s)
	return err == nil
}
