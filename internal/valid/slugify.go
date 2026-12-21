package valid

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'ґ': "g", 'д': "d", 'е': "e", 'ё': "e", 'є': "ye", 'ж': "zh", 'з': "z", 'и': "i",
	'і': "i", 'ї': "yi", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t",
	'у': "u", 'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// Slugify makes a short name out of any text, like src/lib/slug.js does. The result may be empty.
func Slugify(s string, maxLen int) string {
	var latin strings.Builder
	for _, r := range strings.ToLower(s) {
		if l, ok := translit[r]; ok {
			latin.WriteString(l)
		} else {
			latin.WriteRune(r)
		}
	}
	var b strings.Builder
	for _, r := range norm.NFKD.String(latin.String()) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if r < 0x300 || r > 0x36f { // accents of a letter disappear, everything else separates words
			if out := b.String(); out != "" && !strings.HasSuffix(out, "-") {
				b.WriteByte('-')
			}
		}
	}
	out := b.String()
	return strings.Trim(out[:min(len(out), maxLen)], "-")
}
