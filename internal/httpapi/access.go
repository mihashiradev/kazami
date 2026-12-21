package httpapi

import (
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/core"
)

const (
	cookieSession = "kz_session"
	cookieSetup   = "kz_setup"
	setupPath     = "/api/v1/setup"
	headerCSRF    = "X-Kazami-CSRF"
)

func errSetupRequired() error {
	return apperr.New(http.StatusConflict, "setup_required", "err.setupRequired")
}

// admit checks everything a route demands before its handler runs.
func (a *api) admit(rt route, c *call) (err error) {
	configured := a.Setup.Configured()
	switch rt.access {
	case public:
		return nil
	case setupStart, setupToken:
		if configured {
			return apperr.New(http.StatusConflict, "already_configured", "err.configured")
		}
		if rt.access == setupStart {
			return nil
		}
		cookie, err := c.r.Cookie(cookieSetup)
		if err != nil {
			return apperr.New(http.StatusUnauthorized, "setup_token", "err.setupToken")
		}
		return a.Setup.Authorize(c.r.Context(), cookie.Value)
	}
	if !configured {
		return errSetupRequired()
	}
	c.who, err = a.identify(c)
	if rt.access == anonymous {
		return nil // whoever it is; an invitation wants to know
	}
	if err != nil {
		return err
	}
	if c.who == nil {
		return apperr.Unauthorized()
	}
	if c.who.Token != nil && rt.access != inOrg && rt.access != inProject {
		return apperr.New(http.StatusForbidden, "session_required", "err.session")
	}
	// A cookie is sent by the browser itself, the header only by our UI.
	if c.who.Session != nil && c.r.Method != http.MethodGet && c.r.Method != http.MethodHead &&
		!a.Keys.CSRFMatches(c.who.Session.ID, c.r.Header.Get(headerCSRF)) {
		return apperr.New(http.StatusForbidden, "csrf", "err.csrf")
	}
	if c.who.MFASetupRequired && rt.access != personalMFA {
		return apperr.New(http.StatusForbidden, "mfa_setup_required", "err.mfaSetup")
	}
	switch rt.access {
	case inOrg, inOrgPerson:
		c.org, err = c.who.Org(c.r.PathValue("org"), rt.area, rt.level)
	case inProject:
		c.org, err = c.who.Project(c.r.PathValue("org"), c.r.PathValue("id"), rt.area, rt.level)
	}
	return err
}

// identify finds the caller by an API token or a session cookie, nil if there is neither.
func (a *api) identify(c *call) (*core.Identity, error) {
	if h := c.r.Header.Get("Authorization"); h != "" {
		scheme, token, _ := strings.Cut(h, " ")
		if !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, string(crypto.TokenAPI)) {
			return nil, apperr.Unauthorized()
		}
		return a.Auth.Token(c.r.Context(), c.client, token)
	}
	cookie, err := c.r.Cookie(cookieSession)
	if err != nil {
		return nil, nil
	}
	return a.Auth.Session(c.r.Context(), c.client, cookie.Value)
}

func (a *api) clientOf(r *http.Request) core.Client {
	return core.Client{
		IP: clientIP(r, a.TrustedProxies), UserAgent: r.UserAgent(), Lang: i18n.FromHeader(r.Header.Get("Accept-Language")),
	}
}

// clientIP finds the address of the client. X-Forwarded-For is a list where every proxy adds
// the address it saw to the end, so it is read from the end while the proxies are ours.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.IPv4Unspecified()
	}
	ip := ap.Addr().Unmap().WithZone("")
	isProxy := func(ip netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isProxy(ip); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = next.Unmap().WithZone("")
	}
	return ip
}

// setCookie is the only way to set a cookie: it adds what every cookie of the hub must have.
func (a *api) setCookie(w http.ResponseWriter, c http.Cookie) { //nolint:gosec // the flags are set in the next line
	c.HttpOnly, c.Secure = true, a.PublicURL.Scheme == "https"
	http.SetCookie(w, &c)
}

func (a *api) startSession(w http.ResponseWriter, s *auth.NewSession) {
	c := http.Cookie{Name: cookieSession, Value: s.Token, Path: "/", SameSite: http.SameSiteLaxMode} //nolint:gosec // see setCookie
	if s.Persistent {
		c.Expires = s.ExpiresAt
		c.MaxAge = int(time.Until(s.ExpiresAt).Seconds())
	}
	a.setCookie(w, c)
}

func (a *api) dropCookie(w http.ResponseWriter, name, path string, site http.SameSite) {
	a.setCookie(w, http.Cookie{Name: name, Path: path, MaxAge: -1, SameSite: site}) //nolint:gosec // see setCookie
}
