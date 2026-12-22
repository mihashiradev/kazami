package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/llm/llmtest"
)

func TestSetup(t *testing.T) {
	h := newHub(t)
	b := h.client()

	// Until the wizard is finished nothing else works.
	inst := b.ok("GET", "/instance", nil)
	require.Equal(t, false, inst.at("configured"))
	require.Regexp(t, `^[0-9a-f]{4}·[0-9a-f]{4}·[0-9a-f]{4}$`, inst.at("secretKey", "fingerprint"))
	b.do("GET", "/me", nil).fails(409, "setup_required")
	b.do("POST", "/auth/login", m{"email": ownerEmail, "password": "x"}).fails(409, "setup_required")
	b.do("GET", "/hosts", nil).fails(409, "setup_required")
	b.do("POST", "/setup/apply", setupInput(h)).fails(401, "setup_token")
	b.do("POST", "/setup/check/ai", m{}).fails(401, "setup_token")

	// The code from the log opens the wizard.
	logged := regexp.MustCompile(`setup code: ([0-9A-Z]{4}-[0-9A-Z]{4})`).FindStringSubmatch(h.log.String())
	require.Len(t, logged, 2)
	res := b.do("POST", "/setup/verify", m{"code": "ZZZZ-ZZZZ"}, "Accept-Language", "ru").fails(422, "validation_failed")
	require.Equal(t, "Код не подошёл. Возьмите последний из журнала хаба.", res.at("error", "fields", "code"))
	res = b.ok("POST", "/setup/verify", m{"code": strings.ToLower(strings.ReplaceAll(logged[1], "-", " "))})
	require.Len(t, res.cookies, 1)
	cookie := res.cookies[0]
	require.True(t, cookie.HttpOnly && cookie.Secure)
	require.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	require.Equal(t, "/api/v1/setup", cookie.Path)

	// Every mistake comes back at once with the path of its field, and nothing is written.
	bad := setupInput(h)
	bad["org"].(m)["slug"] = "A"
	bad["owner"].(m)["password"] = "short"
	bad["mail"].(m)["port"] = 0
	bad["ai"] = m{"enabled": true, "provider": "anthropic", "model": "claude-opus-5-6", "key": "nope"}
	fields := b.do("POST", "/setup/apply", bad).fails(422, "validation_failed").at("error", "fields").(m)
	require.Len(t, fields, 4, "%v", fields)
	for _, name := range []string{"org.slug", "owner.password", "mail.port", "ai.key"} {
		require.Contains(t, fields, name)
	}
	b.do("GET", "/me", nil).fails(409, "setup_required")

	res = b.ok("POST", "/setup/apply", setupInput(h))
	require.Equal(t, "text/event-stream", res.header.Get("Content-Type"))
	var tasks []string
	for _, e := range regexp.MustCompile(`"task":"(\w+)"`).FindAllStringSubmatch(res.text, -1) {
		tasks = append(tasks, e[1])
	}
	require.Equal(t, []string{"encrypt", "org", "owner", "signin", "mail", "data"}, tasks)
	require.True(t, strings.HasSuffix(res.text, "data: {\"type\":\"done\"}\n\n"), res.text)

	me := b.signedIn()
	require.Equal(t, ownerEmail, me["email"])
	require.Equal(t, "acme", me["org"].(m)["slug"])
	require.Equal(t, "owner", me["org"].(m)["role"])

	inst = b.ok("GET", "/instance", nil)
	require.Equal(t, true, inst.at("configured"))
	require.Equal(t, true, inst.at("passwordReset"))
	require.Empty(t, inst.at("secretKey", "fingerprint"))
	b.do("POST", "/setup/verify", m{"code": logged[1]}).fails(409, "already_configured")
	b.do("POST", "/setup/apply", setupInput(h)).fails(409, "already_configured")
	require.Error(t, func() error { _, err := h.deps.Setup.NewCode(t.Context()); return err }())

	log := b.ok("GET", "/orgs/acme/audit", nil).at("items").([]any)
	require.Len(t, log, 1)
	require.Equal(t, "setupDone", log[0].(m)["action"])
	require.NotContains(t, h.log.String(), ownerPassword)
}

func TestSetupCodeLimits(t *testing.T) {
	h := newHub(t)
	old := h.setupCode()
	code := h.setupCode()
	b := h.client()
	b.do("POST", "/setup/verify", m{"code": old}).fails(422, "validation_failed")
	for range 9 {
		b.do("POST", "/setup/verify", m{"code": "AAAA-AAAA"}).fails(422, "validation_failed")
	}
	res := b.do("POST", "/setup/verify", m{"code": code}).fails(429, "rate_limited")
	require.NotEmpty(t, res.header.Get("Retry-After"))

	other := h.client()
	other.ip = "203.0.113.6"
	h.wait(25 * time.Hour)
	other.do("POST", "/setup/verify", m{"code": code}).fails(422, "validation_failed")
	other.ok("POST", "/setup/verify", m{"code": h.setupCode()})
	h.wait(3 * time.Hour)
	other.do("POST", "/setup/apply", setupInput(h)).fails(401, "setup_token")
}

func TestSetupStoresSecretsEncrypted(t *testing.T) {
	h := newHub(t)
	b := h.client()
	b.ok("POST", "/setup/verify", m{"code": h.setupCode()})
	in := setupInput(h)
	h.mail.User, h.mail.Password = "robot", "mail-password"
	in["mail"].(m)["user"], in["mail"].(m)["password"] = "robot", "mail-password"
	in["signin"] = m{"sso": true, "provider": "keycloak", "issuer": "https://id.example.com/realms/a", "clientId": "kazami",
		"clientSecret": "sso-secret-1", "domains": []string{"Example.com"}, "jit": true, "defaultRole": "editor"}
	in["data"] = m{"retention": m{"metrics": 7, "logs": 7}, "backups": true, "storage": m{"provider": "s3", "endpoint": "http://127.0.0.1:9",
		"region": "us-east-1", "bucket": "backups", "pathStyle": true, "accessKeyId": "minio", "secret": "storage-secret"}}
	in["ai"] = m{"enabled": true, "provider": "openai", "model": "gpt-6.2-sol", "key": "sk-aaaaaaaaaaaaaaaaaaaaaaaa"}
	require.Contains(t, b.ok("POST", "/setup/apply", in).text, `"task":"ai"`)

	server, on, err := h.deps.MailServer(t.Context(), "")
	require.NoError(t, err)
	require.True(t, on)
	require.Equal(t, "mail-password", server.Password)

	require.JSONEq(t, `["example.com"]`, h.value("SELECT domains FROM sso_settings WHERE enabled = 1"))
	require.Contains(t, h.value("SELECT config FROM backup_settings WHERE enabled = 1"), `"bucket":"backups"`)
	require.Equal(t, "cret", h.value("SELECT secret_last4 FROM backup_settings"))
	require.NoError(t, h.deps.Store.Close(t.Context()), "moves everything into the main file")
	raw, err := os.ReadFile(h.path)
	require.NoError(t, err)
	for _, secret := range []string{"mail-password", "sso-secret-1", "storage-secret", "sk-aaaaaaa", ownerPassword} {
		require.NotContains(t, string(raw), secret)
	}
}

func TestPublicAddressCheck(t *testing.T) {
	h := newHub(t)
	check := func(address string) any {
		u, err := url.Parse(address)
		require.NoError(t, err)
		h.deps.PublicURL = u
		return h.client().ok("GET", "/setup/environment", nil).at("publicUrl")
	}
	self := httptest.NewServer(h.h)
	defer self.Close()
	require.Equal(t, "ok", check(self.URL))

	other := httptest.NewServer(newHub(t).h)
	defer other.Close()
	require.Equal(t, "mismatch", check(other.URL))

	tls := httptest.NewTLSServer(h.h)
	defer tls.Close()
	require.Equal(t, "tls_error", check(tls.URL))
	require.Equal(t, "unreachable", check("http://127.0.0.1:1"))
}

func TestSetupChecks(t *testing.T) {
	h := newHub(t)
	b := h.client()
	b.ok("POST", "/setup/verify", m{"code": h.setupCode()})

	server := m{"host": "127.0.0.1", "port": h.mail.Port, "security": "none", "from": "kazami@example.com", "to": ownerEmail}
	res := b.ok("POST", "/setup/check/mail", server, "Accept-Language", "ru")
	require.Equal(t, true, res.at("ok"), res.text)
	letter := h.mail.Next()
	require.Equal(t, "Kazami: почта работает", letter.Subject)
	require.Equal(t, ownerEmail, letter.To)
	require.Contains(t, letter.HTML, "Почта работает")

	server["port"] = 1
	res = b.ok("POST", "/setup/check/mail", server)
	require.Equal(t, false, res.at("ok"))
	require.Contains(t, res.at("error"), "refused the connection")

	server["to"] = "nobody"
	b.do("POST", "/setup/check/mail", server).fails(422, "validation_failed")
	b.do("POST", "/setup/check/sso", m{"provider": "okta"}).fails(422, "validation_failed")
	b.do("POST", "/setup/check/storage", m{"provider": "aws"}).fails(422, "validation_failed")
	res = b.ok("POST", "/setup/check/ai", m{"provider": "local", "baseUrl": "http://127.0.0.1:1/v1", "model": "llama3"})
	require.Equal(t, false, res.at("ok"))
	require.Empty(t, res.at("models"))

	// A server of one's own tells what it has, and only then the model is chosen
	own := m{"provider": "local", "baseUrl": h.llm.URL + "/v1", "key": llmtest.Key, "model": ""}
	res = b.ok("POST", "/setup/check/ai", own)
	require.Equal(t, true, res.at("ok"))
	require.Equal(t, "qwen3:32b", res.at("models").([]any)[0].(m)["id"])
	require.Equal(t, "low", res.at("models").([]any)[1].(m)["quality"])
	own["model"] = "gone:7b"
	res = b.ok("POST", "/setup/check/ai", own)
	require.Equal(t, false, res.at("ok"))
	b.do("POST", "/setup/check/ai", m{"provider": "openai", "key": llmtest.Key, "model": ""}).fails(422, "validation_failed")
}
