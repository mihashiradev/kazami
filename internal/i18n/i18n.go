// Package i18n translates the texts the hub sends to people: errors and mail.
package i18n

import (
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/mihashiradev/kazami/internal/apperr"
)

// Lang is an interface language.
type Lang string

// Supported languages.
const (
	RU Lang = "ru"
	UK Lang = "uk"
	EN Lang = "en"
	CS Lang = "cs"
	DE Lang = "de"
	ES Lang = "es"
	FR Lang = "fr"
	HU Lang = "hu"
	IT Lang = "it"
	NL Lang = "nl"
	PL Lang = "pl"
	PT Lang = "pt" // of Portugal
	RO Lang = "ro"
	SK Lang = "sk"
	SV Lang = "sv"

	// Default is used when a client does not ask for a language, as scripts do.
	Default = EN
)

// Langs lists the supported languages.
var Langs = []Lang{RU, UK, EN, CS, DE, ES, FR, HU, IT, NL, PL, PT, RO, SK, SV}

//go:embed *.toml
var files embed.FS

var dictionaries = load()

func load() map[Lang]map[string]string {
	out := map[Lang]map[string]string{}
	for _, lang := range Langs {
		raw, err := files.ReadFile(string(lang) + ".toml")
		if err != nil {
			panic(err)
		}
		var tree map[string]any
		if err := toml.Unmarshal(raw, &tree); err != nil {
			panic(fmt.Sprintf("%s.toml: %v", lang, err))
		}
		flat := map[string]string{}
		flatten("", tree, flat)
		out[lang] = flat
	}
	return out
}

func flatten(prefix string, tree map[string]any, out map[string]string) {
	for key, v := range tree {
		switch v := v.(type) {
		case string:
			out[prefix+key] = v
		case map[string]any:
			flatten(prefix+key+".", v, out)
		default:
			panic(fmt.Sprintf("i18n: %s%s is not a text", prefix, key))
		}
	}
}

// Valid reports whether the language is supported.
func Valid(lang string) bool {
	_, ok := dictionaries[Lang(lang)]
	return ok
}

// T translates a message. An unknown key is returned as is; a test keeps this from happening.
func T(lang Lang, m apperr.Msg) string {
	text, ok := dictionaries[lang][m.Key]
	if !ok {
		if text, ok = dictionaries[Default][m.Key]; !ok {
			return m.Key
		}
	}
	for name, v := range m.Params {
		if inner, ok := v.(apperr.Msg); ok {
			v = T(lang, inner)
		}
		text = strings.ReplaceAll(text, "{"+name+"}", fmt.Sprint(v))
	}
	return text
}

// FromHeader picks a language from an Accept-Language header.
func FromHeader(header string) Lang {
	type want struct {
		lang Lang
		q    float64
	}
	var all []want
	for part := range strings.SplitSeq(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			parsed, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			q = parsed
		}
		if Valid(base) && q > 0 {
			all = append(all, want{Lang(base), q})
		}
	}
	if len(all) == 0 {
		return Default
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].q > all[j].q })
	return all[0].lang
}
