package wire

import (
	"regexp"
	"strings"
)

var colors = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// Plain removes colors of a terminal and broken characters.
func Plain(s string) string {
	return colors.ReplaceAllString(strings.ToValidUTF8(s, "�"), "")
}

// Clip makes one short line of a text.
func Clip(s string, characters int) string {
	s = strings.TrimSpace(Plain(s))
	if r := []rune(s); len(r) > characters {
		return string(r[:characters-1]) + "…"
	}
	return s
}
