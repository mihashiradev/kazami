// Package redact hides passwords and keys in texts that leave the machine or the hub.
package redact

import (
	"regexp"
	"strings"
	"sync"
)

const hidden = "***"

// patterns are what secrets look like. The first group stays and the rest is hidden. They are made
// when they are needed: the agent usually does without them.
var patterns = sync.OnceValue(func() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, text := range []string{
		`()-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`,
		`()\bkz_[a-z]+_[A-Za-z0-9_-]{8,}`,
		`()\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`, // JWT
		`()\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`,
		`()\b(?:sk|pk|rk)[-_][A-Za-z0-9_-]{16,}`, // OpenAI, Anthropic, Stripe
		`()\bAIza[A-Za-z0-9_-]{20,}`,
		`()\b(?:gh[pousr]_|github_pat_|glpat-|xox[abprse]-|npm_|dop_v1_)[A-Za-z0-9_-]{10,}`,
		`()\b\d{6,12}:AA[A-Za-z0-9_-]{30,}`,                 // bots of Telegram
		`(\b[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]*:)[^\s/@]+@`, // a password in an address
		`(?i)(\b(?:proxy-)?authorization["']?\s*[:=]\s*["']?(?:(?:basic|bearer|token)\s+)?)[^\s"',;]{4,}`,
		`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]{12,}`,
		`(?i)([a-z0-9_.-]*(?:passw(?:or)?d|passphrase|pwd|secret|token|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|auth[-_]?key)["']?=["']?)[^\s"'&;,]{3,}`,
		`(?i)([a-z0-9_.-]*(?:passw(?:or)?d|passphrase|pwd|secret|token|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|auth[-_]?key)["']?:\s*["']?)[^\s"'&;,]{6,}`,
	} {
		out = append(out, regexp.MustCompile(text))
	}
	return out
})

const passwordInURL = 8

// Secrets hides what looks like a password or a key.
func Secrets(text string) string {
	for i, re := range patterns() {
		to := "${1}" + hidden
		if i == passwordInURL {
			to += "@"
		}
		text = re.ReplaceAllString(text, to)
	}
	return text
}

var words = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)^--?[a-z0-9_.-]*(pass(w(or)?d|phrase)?|pwd|secret|token|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|auth([-_]?key)?|requirepass|masterauth)$`)
})

// random is a long word of letters and digits: people do not write such things, programs make keys so.
var random = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9+/=_-]{32,}$`) })

// Short options with a password, by the program. The names of clients begin with these words.
var short = map[string]string{"mysql": "-p", "mariadb": "-p", "sshpass": "-p", "redis-cli": "-a", "curl": "-u", "wget": "", "mongo": "-p", "ldap": "-w", "smbclient": "-U"}

// Command joins the arguments of a program and hides the secrets in them. It knows more than Secrets:
// a password may be a word of its own that only the option before it tells about.
func Command(program string, args []string) string {
	option := ""
	for name, flag := range short {
		if strings.HasPrefix(program, name) {
			option = flag
		}
	}
	out := make([]string, 0, len(args))
	next := false
	for _, a := range args {
		switch {
		case next && !strings.HasPrefix(a, "--"):
			a = hidden
		case option != "" && a != option && strings.HasPrefix(a, option):
			a = option + hidden
		case random().MatchString(a) && strings.ContainsAny(a, "0123456789") && strings.ContainsAny(strings.ToLower(a), "abcdefghijklmnopqrstuvwxyz") && !strings.HasPrefix(a, "/") && !strings.HasPrefix(a, "-"):
			a = hidden
		}
		next = a == option && option != "" || words().MatchString(a)
		out = append(out, a)
	}
	return Secrets(strings.Join(out, " "))
}
