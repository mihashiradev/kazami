package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"regexp"

	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/sso"
)

const (
	cookieFlow = "kz_sso"
	cookieLink = "kz_link"
	flowPath   = "/auth/"
	linkPath   = "/api/v1/auth/"
	ssoTestUI  = "/sso-test"
	maxAnswer  = 2 << 20
)

// Only pages of the hub itself; "//host" and "/\host" lead to other sites, and browsers drop tabs
// and line breaks before they look at the address.
var reNext = regexp.MustCompile(`^/($|[^/\\\x00-\x20][^\\\x00-\x1f]*$)`)

// ssoPages are the pages that browsers and identity providers open. They answer with redirects,
// not with JSON.
func (a *api) ssoPages(mux *http.ServeMux) {
	page := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if !a.Setup.Configured() {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET "+sso.OIDCStart, page(a.ssoStart))
	mux.HandleFunc("GET "+sso.SAMLStart, page(a.ssoStart))
	mux.HandleFunc("GET "+sso.OIDCCallback, page(func(w http.ResponseWriter, r *http.Request) {
		a.ssoFinish(w, r, sso.ProtocolOIDC, r.URL.Query())
	}))
	mux.HandleFunc("POST "+sso.SAMLACS, page(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxAnswer)
		_ = r.ParseForm() // what cannot be read is as good as missing
		a.ssoFinish(w, r, sso.ProtocolSAML, r.PostForm)
	}))
	mux.HandleFunc("GET "+sso.SAMLMetadata, page(func(w http.ResponseWriter, r *http.Request) {
		raw, err := sso.Metadata(a.PublicURL)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/samlmetadata+xml")
		_, _ = w.Write(raw)
	}))
}

func siteOf(protocol string) http.SameSite {
	if protocol == sso.ProtocolSAML {
		return http.SameSiteNoneMode // the answer is a form sent from the site of the provider
	}
	return http.SameSiteLaxMode
}

// loginPage is where a person learns what went wrong or enters a password.
func loginPage(next, key, value string) string {
	q := url.Values{key: {value}}
	if next != "" {
		q.Set("next", next)
	}
	return "/login?" + q.Encode()
}

func (a *api) ssoFailed(w http.ResponseWriter, r *http.Request, next string, test bool, err error) {
	code := auth.SSOCode(err)
	if code == "internal" {
		a.Log.ErrorContext(r.Context(), "sso sign-in failed", "error", err, "request_id", w.Header().Get(headerRequestID))
	}
	to := loginPage(next, "sso", code)
	if test {
		to = ssoTestUI
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (a *api) ssoStart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := auth.SSOStart{Org: q.Get("org"), Remember: q.Get("remember") == "1"}
	if next := q.Get("next"); reNext.MatchString(next) {
		in.Next = next
	}
	c := &call{w: w, r: r, client: a.clientOf(r)}
	test := q.Get("test") == "1"
	if test {
		who, err := a.identify(c)
		if err != nil || who == nil || who.Session == nil || who.MFASetupRequired {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		in.Tester = who
	}
	begun, err := a.Auth.StartSSO(r.Context(), c.client, in)
	if err != nil {
		a.ssoFailed(w, r, in.Next, test, err)
		return
	}
	a.setCookie(w, http.Cookie{ //nolint:gosec // see setCookie
		Name: cookieFlow, Value: begun.Cookie, Path: flowPath, MaxAge: int(begun.TTL.Seconds()), SameSite: siteOf(begun.Protocol),
	})
	http.Redirect(w, r, begun.URL, http.StatusSeeOther)
}

func (a *api) ssoFinish(w http.ResponseWriter, r *http.Request, protocol string, answer url.Values) {
	var flow string
	if cookie, err := r.Cookie(cookieFlow); err == nil {
		flow = cookie.Value
	}
	a.dropCookie(w, cookieFlow, flowPath, siteOf(protocol))
	res, err := a.Auth.FinishSSO(r.Context(), a.clientOf(r), protocol, flow, answer)
	if err != nil || res.Test {
		a.ssoFailed(w, r, res.Next, res.Test, err)
		return
	}
	to := res.Next
	if to == "" {
		to = "/"
	}
	if res.Session != nil {
		a.startSession(w, res.Session)
	} else {
		a.setCookie(w, http.Cookie{ //nolint:gosec // see setCookie
			Name: cookieLink, Value: res.Link, Path: linkPath, MaxAge: 600, SameSite: http.SameSiteStrictMode,
		})
		to = loginPage(res.Next, "link", "1")
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// pendingLink returns the connection of accounts that the person confirms with this request.
func pendingLink(c *call, wanted bool) string {
	cookie, err := c.r.Cookie(cookieLink)
	if err != nil || !wanted {
		return ""
	}
	return cookie.Value
}

// dropLink forgets the connection after any sign-in: it is either made or not wanted.
func (a *api) dropLink(c *call) {
	if _, err := c.r.Cookie(cookieLink); err == nil {
		a.dropCookie(c.w, cookieLink, linkPath, http.SameSiteStrictMode)
	}
}

// ——— API ———

type ssoInfoIn struct {
	Org string `query:"org" json:"-" description:"Short name of an organization"`
}

func (a *api) ssoInfo(ctx context.Context, _ *call, in ssoInfoIn) (auth.SSOInfo, error) {
	return a.Auth.SSOInfo(ctx, in.Org)
}

type emailIn struct {
	Email string `json:"email"`
}

func (a *api) findSSO(ctx context.Context, c *call, in emailIn) (*auth.SSOOption, error) {
	return a.Auth.FindSSO(ctx, c.client, in.Email)
}

func (a *api) ssoLink(ctx context.Context, c *call, _ none) (auth.PendingLink, error) {
	return a.Auth.PendingLink(ctx, pendingLink(c, true))
}

func translatedSSO(c *call, s org.SSO) org.SSO {
	if s.LastTest != nil && s.LastTest.Problem != nil {
		s.LastTest.Error = i18n.T(c.client.Lang, *s.LastTest.Problem)
	}
	return s
}

func (a *api) sso(ctx context.Context, c *call, _ orgPath) (org.SSO, error) {
	out, err := a.Org.SSO(ctx, c.org)
	return translatedSSO(c, out), err
}

type setSSOIn struct {
	orgPath
	ifMatch
	org.SSOPatch
}

func (a *api) setSSO(ctx context.Context, c *call, in setSSOIn) (org.SSO, error) {
	out, err := a.Org.SetSSO(ctx, c.who, c.org, in.IfMatch, in.SSOPatch)
	return translatedSSO(c, out), err
}

func (a *api) testSSO(ctx context.Context, c *call, _ orgPath) (org.SSO, error) {
	out, err := a.Org.TestSSO(ctx, c.who, c.org)
	return translatedSSO(c, out), err
}
