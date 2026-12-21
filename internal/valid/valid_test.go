package valid

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormats(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   func(string) bool
		good []string
		bad  []string
	}{
		{"email", Email, []string{"a@b.co", "first.last+tag@mail.example.com"}, []string{"", "a", "a@b", "a b@c.de", "<a@b.co>", "a@b.co\r\nBcc: x@y.zz", strings.Repeat("a", 250) + "@b.co"}},
		{"host", Host, []string{"smtp.example.com", "mailpit", "10.0.0.1"}, []string{"", "-a", "a..b", "a_b", "http://a", "a:25"}},
		{"slug", Slug, []string{"ab", "acme-2", strings.Repeat("a", 40)}, []string{"", "a", "-ab", "ab-", "Acme", "а-б", strings.Repeat("a", 41)}},
		{"timezone", Timezone, []string{"UTC", "Europe/Kyiv"}, []string{"", "Local", "Mars/Base", "../etc/passwd"}},
		{"text", func(s string) bool { return Text(s, 1, 3) }, []string{"a", "абв"}, []string{"", "абвг", "a\nb", "\xff"}},
	} {
		for _, s := range tc.good {
			require.True(t, tc.fn(s), "%s %q", tc.name, s)
		}
		for _, s := range tc.bad {
			require.False(t, tc.fn(s), "%s %q", tc.name, s)
		}
	}
	require.Equal(t, "ann@example.com", NormEmail(" Ann@Example.com "))
}
