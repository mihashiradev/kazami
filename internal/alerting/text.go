package alerting

import (
	"cmp"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var rePlace = regexp.MustCompile(`\{\{\s*(?:\.Labels\.)?([a-zA-Z_][\w.:]*)\s*\}\}`)

// Render puts labels and the value into a text like "{{host}} is full: {{value}}". An unknown name
// stays as it is, so that people see the mistake.
func Render(text string, labels map[string]string, value string) string {
	return rePlace.ReplaceAllStringFunc(text, func(place string) string {
		name := rePlace.FindStringSubmatch(place)[1]
		if name == "value" {
			return value
		}
		if v, ok := labels[name]; ok {
			return v
		}
		return place
	})
}

// comma tells which languages write a comma before the fraction: all but English.
func comma(lang string) bool { return lang != english }

const english = "en"

// spaced are the languages that write a space before %.
var spaced = map[string]bool{"ru": true, "uk": true, "cs": true, "de": true, "es": true, "fr": true, "ro": true, "sk": true, "sv": true}

func number(v float64, lang string) string {
	digits := 1
	switch a := math.Abs(v); {
	case v == math.Trunc(v) || a >= 100:
		digits = 0
	case a < 1:
		digits = 2
	}
	out := strconv.FormatFloat(v, 'f', digits, 64)
	if comma(lang) {
		out = strings.Replace(out, ".", ",", 1)
	}
	return out
}

var (
	byteUnits = map[string][]string{"ru": {"Б", "КБ", "МБ", "ГБ", "ТБ"}, "uk": {"Б", "КБ", "МБ", "ГБ", "ТБ"}, "fr": {"o", "Ko", "Mo", "Go", "To"}}
	latin     = []string{"B", "KB", "MB", "GB", "TB"}
	second    = map[string]string{"ru": "с", "uk": "с"}
)

// FormatValue writes a value with its unit.
func FormatValue(v float64, unit, lang string) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	names, s := byteUnits[lang], cmp.Or(second[lang], "s")
	if names == nil {
		names = latin
	}
	switch unit {
	case "percent":
		if spaced[lang] {
			return number(v, lang) + " %"
		}
		return number(v, lang) + "%"
	case "celsius":
		return number(v, lang) + " °C"
	case "seconds":
		return number(v, lang) + " " + s
	case "per_sec":
		return number(v, lang) + "/" + s
	case "bytes", "bytes_counter", "bytes_rate":
		i := 0
		for i < len(names)-1 && math.Abs(v) >= 1024 {
			v /= 1024
			i++
		}
		out := number(v, lang) + " " + names[i]
		if unit == "bytes_rate" {
			out += "/" + s
		}
		return out
	}
	return number(v, lang)
}
