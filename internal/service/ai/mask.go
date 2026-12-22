package ai

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/service/hosts"
)

const hidden = "***"

// secrets are patterns whose first group stays and the rest is hidden.
var secrets = []*regexp.Regexp{
	regexp.MustCompile(`()-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`),
	regexp.MustCompile(`()\bkz_[a-z]+_[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`()\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`), // JWT
	regexp.MustCompile(`()\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`),
	regexp.MustCompile(`()\b(?:sk|pk|rk)[-_][A-Za-z0-9_-]{16,}`), // OpenAI, Anthropic, Stripe
	regexp.MustCompile(`()\bAIza[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`()\b(?:gh[pousr]_|github_pat_|glpat-|xox[abprse]-|npm_|dop_v1_)[A-Za-z0-9_-]{10,}`),
	regexp.MustCompile(`()\b\d{6,12}:AA[A-Za-z0-9_-]{30,}`),                 // bots of Telegram
	regexp.MustCompile(`(\b[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]*:)[^\s/@]+@`), // a password in an address
	regexp.MustCompile(`(?i)(\b(?:proxy-)?authorization["']?\s*[:=]\s*["']?(?:(?:basic|bearer|token)\s+)?)[^\s"',;]{4,}`),
	regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]{12,}`),
	regexp.MustCompile(`(?i)([a-z0-9_.-]*(?:passw(?:or)?d|passphrase|pwd|secret|token|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|auth[-_]?key)["']?=["']?)[^\s"'&;,]{3,}`),
	regexp.MustCompile(`(?i)([a-z0-9_.-]*(?:passw(?:or)?d|passphrase|pwd|secret|token|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|auth[-_]?key)["']?:\s*["']?)[^\s"'&;,]{6,}`),
}

// maskSecrets hides what looks like a password or a key.
func maskSecrets(text string) string {
	for i, re := range secrets {
		to := "${1}" + hidden
		if i == passwordInURL {
			to += "@"
		}
		text = re.ReplaceAllString(text, to)
	}
	return text
}

const passwordInURL = 8

// masker prepares texts for a model and turns its answers back.
type masker struct {
	mu           sync.Mutex // the title of a chat is made next to the answer
	secrets, ips bool
	names        map[netip.Addr]string // address to its name
	back         map[string]string
	n            int
	// code names unknown addresses the same way every time. Without it they are numbered: that is
	// shorter, but holds only for one answer.
	code func(netip.Addr) string
}

func newMasker(hideSecrets, hideIPs bool, fleet []hosts.Host) *masker {
	k := &masker{secrets: hideSecrets, ips: hideIPs, names: map[netip.Addr]string{}, back: map[string]string{}}
	if hideIPs {
		for _, h := range fleet {
			for _, ip := range h.IPs {
				if a, err := netip.ParseAddr(ip); err == nil && private(a) {
					k.name(a.Unmap(), "addr-"+h.Name)
				}
			}
		}
	}
	return k
}

// private reports whether an address tells anything about the network.
func private(a netip.Addr) bool { return !a.IsLoopback() && !a.IsUnspecified() }

func (k *masker) name(a netip.Addr, want string) string {
	if name, ok := k.names[a]; ok {
		return name
	}
	if want == "" && k.code != nil {
		want = "addr-" + k.code(a)
	}
	name := want
	for i := 2; name == "" || k.back[name] != ""; i++ {
		if want == "" {
			k.n++
			name = fmt.Sprintf("addr-%d", k.n)
		} else {
			name = fmt.Sprintf("%s.%d", want, i)
		}
	}
	k.names[a], k.back[name] = name, a.String()
	return name
}

var reAddr = regexp.MustCompile(`[0-9A-Za-z_.:]*[0-9A-Fa-f]?[.:][0-9A-Za-z_.:]*`)

// hide masks a text.
func (k *masker) hide(text string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.secrets {
		text = maskSecrets(text)
	}
	if !k.ips {
		return text
	}
	return reAddr.ReplaceAllStringFunc(text, func(word string) string {
		core := strings.TrimRight(word, ".:")
		tail := word[len(core):]
		if core == "" {
			return word
		}
		if a, err := netip.ParseAddr(core); err == nil {
			if !private(a) {
				return word
			}
			return k.name(a.Unmap(), "") + tail
		}
		if strings.HasSuffix(tail, "::") { // a network like fd00::
			if a, err := netip.ParseAddr(core + "::"); err == nil && private(a) {
				return k.name(a, "") + tail[2:]
			}
		}
		// 10.0.0.1:80, and things like peer:10.0.0.1:80
		parts := strings.Split(core, ":")
		for i, p := range parts {
			if a, err := netip.ParseAddr(p); err == nil && a.Is4() && private(a) {
				parts[i] = k.name(a, "")
			}
		}
		return strings.Join(parts, ":") + tail
	})
}

var reName = regexp.MustCompile(`addr-[\p{L}\p{N}][\p{L}\p{N}_.-]*`)

// show puts the addresses back.
func (k *masker) show(text string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.back) == 0 || !strings.Contains(text, "addr-") {
		return text
	}
	return reName.ReplaceAllStringFunc(text, func(word string) string {
		for n := len(word); n > len("addr-"); { // the end of a sentence is not a part of the name
			if ip, ok := k.back[word[:n]]; ok {
				return ip + word[n:]
			}
			_, size := utf8.DecodeLastRuneInString(word[:n])
			if last := word[n-size : n]; last != "." && last != "-" && last != "_" {
				break
			}
			n -= size
		}
		return word
	})
}
