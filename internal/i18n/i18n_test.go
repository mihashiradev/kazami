package i18n

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
)

func TestTranslate(t *testing.T) {
	require.Equal(t, "Подождите", strings.Fields(T(RU, apperr.M("err.rateLimited", "minutes", 3)))[3])
	require.Equal(t, "From 8 to 64", T(EN, apperr.M("err.range", "min", 8, "max", 64)))
	require.Equal(t, "no.such.key", T(UK, apperr.M("no.such.key")))
}

func TestFromHeader(t *testing.T) {
	for header, want := range map[string]Lang{
		"": EN, "*": EN, "de": DE, "pt-BR,pt;q=0.9": PT, "sq": EN, "ru": RU, "uk-UA,uk;q=0.9,en;q=0.8": UK, "sq, en;q=0.5, ru;q=0.7": RU, "ru;q=0, uk;q=0.1": UK, "ru;q=x": EN,
	} {
		require.Equal(t, want, FromHeader(header), header)
	}
}

var (
	rePrefix = regexp.MustCompile(`"([a-z]+\.(?:[a-zA-Z]+\.)*)"`)
	reParam  = regexp.MustCompile(`\{\w+\}`)
	reKey    = regexp.MustCompile(`"([a-z][a-z0-9]*(?:\.[A-Za-z0-9]+)+)"`)
)

// All keys used in the code exist in every language with the same parameters, and none is left over.
func TestDictionariesAreComplete(t *testing.T) {
	base := dictionaries[RU]
	for _, lang := range Langs {
		require.ElementsMatch(t, slices.Collect(maps.Keys(base)), slices.Collect(maps.Keys(dictionaries[lang])), lang)
		for key, text := range dictionaries[lang] {
			require.ElementsMatch(t, reParam.FindAllString(base[key], -1), reParam.FindAllString(text, -1), "%s %s", lang, key)
		}
	}
	groups := map[string]bool{}
	for key := range base {
		groups[strings.SplitN(key, ".", 2)[0]] = true
	}
	used := map[string]bool{}
	var prefixes []string // of keys that are put together, like "alerts.starter."+name
	require.NoError(t, filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		for _, m := range rePrefix.FindAllSubmatch(raw, -1) {
			if prefix := string(m[1]); groups[strings.SplitN(prefix, ".", 2)[0]] {
				prefixes = append(prefixes, prefix)
			}
		}
		for _, m := range reKey.FindAllSubmatch(raw, -1) {
			if key := string(m[1]); groups[strings.SplitN(key, ".", 2)[0]] {
				used[key] = true
			}
		}
		return err
	}))
	for key := range used {
		if _, ok := base[key]; !ok && !strings.HasSuffix(key, ".db") && key != "mail.letter" {
			t.Errorf("no text for %q", key)
		}
	}
	for key := range base {
		put := slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(key, p) })
		require.True(t, used[key] || put, "%q is not used", key)
	}
}
