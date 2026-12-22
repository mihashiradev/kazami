package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	ssoTTL     = 10 * time.Minute
	ssoWindow  = 15 * time.Minute
	ssoPerIP   = 60
	signFlow   = "sso-flow"
	signLink   = "sso-link"
	methodPass = "password"
	methodSSO  = "sso"
	maxNext    = 1000
	maxGroups  = 1000
)

// Codes of refused sign-ins, besides those of the sso package. The sign-in page has a text for each.
const (
	codeOff          = "off"          // SSO is not set up here
	codeUnverified   = "unverified"   // the provider does not vouch for the address
	codeDomain       = "domain"       // the address is not from an allowed domain
	codeNoAccount    = "noAccount"    // nobody invited the person and new people are not created
	codeOtherAccount = "otherAccount" // the account belongs to other organizations and has no password
	codeDisabled     = "disabled"
	codeIP           = "ip"
	codeTooMany      = "tooMany"
	codeInternal     = "internal"
)

// The UI has the same texts for the codes it gets in the address of the sign-in page.
var ssoTexts = map[string]string{
	codeOff:          "auth.sso.err.off",
	sso.CodeProvider: "auth.sso.err.provider",
	sso.CodeDenied:   "auth.sso.err.denied",
	sso.CodeExpired:  "auth.sso.err.expired",
	sso.CodeEmail:    "auth.sso.err.email",
	codeUnverified:   "auth.sso.err.unverified",
	codeDomain:       "auth.sso.err.domain",
	codeNoAccount:    "auth.sso.err.noAccount",
	codeOtherAccount: "auth.sso.err.otherAccount",
	codeDisabled:     "auth.sso.err.disabled",
	codeIP:           "auth.sso.err.ip",
	codeTooMany:      "auth.sso.err.tooMany",
	codeInternal:     "auth.sso.err.internal",
}

func refuse(code string) error {
	return &sso.Error{Code: code, Cause: errors.New("refused by the hub")}
}

// SSOCode is the code of a failed sign-in for the address of the sign-in page.
func SSOCode(err error) string {
	var bad *sso.Error
	if errors.As(err, &bad) {
		return bad.Code
	}
	var app *apperr.Error
	if errors.As(err, &app) {
		switch app.Code {
		case "rate_limited":
			return codeTooMany
		case "ip_not_allowed":
			return codeIP
		}
	}
	return codeInternal
}

// SSOOption is a way to sign in through an identity provider.
type SSOOption struct {
	Provider string `json:"provider" description:"Kind of the provider, saml for any SAML one"`
	URL      string `json:"url" description:"Page of the hub that sends the browser to the provider"`
}

func optionOf(row db.SsoSetting, slug string) *SSOOption {
	o := &SSOOption{Provider: row.Provider, URL: sso.OIDCStart}
	if row.Protocol == sso.ProtocolSAML {
		o.Provider, o.URL = "saml", sso.SAMLStart
	}
	if slug != "" {
		o.URL += "?org=" + url.QueryEscape(slug)
	}
	return o
}

// SSOInfo tells the sign-in page how SSO works on this hub.
type SSOInfo struct {
	Ways   string     `json:"ways" enum:"none,one,many" description:"With many the person types an address first"`
	Option *SSOOption `json:"option" description:"Only for one way, or for the asked organization"`
}

func (s *Service) ssoRows(ctx context.Context) ([]db.ListSSORow, error) {
	rows, err := s.Store.Read().ListSSO(ctx)
	return slices.DeleteFunc(rows, func(r db.ListSSORow) bool { return !s.SSOReady(r.SsoSetting) }), err
}

// SSOInfo describes the ways to sign in without naming organizations.
func (s *Service) SSOInfo(ctx context.Context, slug string) (SSOInfo, error) {
	rows, err := s.ssoRows(ctx)
	if err != nil {
		return SSOInfo{}, err
	}
	out := SSOInfo{Ways: "many"}
	switch len(rows) {
	case 0:
		out.Ways = "none"
	case 1:
		out.Ways, out.Option = "one", optionOf(rows[0].SsoSetting, "")
	}
	for _, r := range rows {
		if slug != "" && r.Slug == slug {
			out.Option = optionOf(r.SsoSetting, slug)
		}
	}
	return out, nil
}

// FindSSO finds the provider for an address by its domain. When several organizations have the
// same domain, the one the person belongs to wins.
func (s *Service) FindSSO(ctx context.Context, c core.Client, email string) (*SSOOption, error) {
	if wait, ok := s.ssoIP.Take(realip.Who(c.IP)); !ok {
		return nil, apperr.TooMany(wait)
	}
	email = valid.NormEmail(email)
	if !valid.Email(email) {
		return nil, apperr.Field("email", "auth.login.errEmail")
	}
	rows, err := s.ssoRows(ctx)
	if err != nil {
		return nil, err
	}
	var fits []db.ListSSORow
	for _, r := range rows {
		ok, err := core.InDomains(r.SsoSetting.Domains, email)
		if err != nil {
			return nil, err
		}
		if ok {
			fits = append(fits, r)
		}
	}
	if len(fits) == 0 {
		return nil, apperr.New(http.StatusNotFound, "sso_not_found", "auth.sso.notFound")
	}
	best := fits[0]
	if len(fits) > 1 {
		mine, err := s.orgsOf(ctx, email)
		if err != nil {
			return nil, err
		}
		if n := slices.IndexFunc(fits, func(r db.ListSSORow) bool { return slices.Contains(mine, r.SsoSetting.OrgID) }); n > 0 {
			best = fits[n]
		}
	}
	return optionOf(best.SsoSetting, best.Slug), nil
}

func (s *Service) orgsOf(ctx context.Context, email string) ([]string, error) {
	user, err := s.Store.Read().GetUserByEmail(ctx, email)
	if meta.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.Store.Read().ListMemberOrgIDs(ctx, user.ID)
}

// flowState travels in a cookie of the browser while the person is at the provider.
type flowState struct {
	sso.Flow
	Org      string `json:"o"`
	Protocol string `json:"p"`
	Next     string `json:"x,omitempty"`
	Remember bool   `json:"m,omitempty"`
	TestBy   string `json:"t,omitempty"` // name of the admin who tests the settings
	Version  int64  `json:"w"`           // of the settings, a test is about these ones only
	Expires  int64  `json:"e"`
}

// SSOStart is what a sign-in begins with.
type SSOStart struct {
	Org      string // empty is fine while there is one way
	Next     string
	Remember bool
	Tester   *core.Identity // set for a test sign-in, which works before SSO is turned on
}

// SSOBegun is where to send the browser and what it must keep.
type SSOBegun struct {
	URL      string
	Cookie   string
	Protocol string
	TTL      time.Duration
}

// StartSSO sends a person to the identity provider.
func (s *Service) StartSSO(ctx context.Context, c core.Client, in SSOStart) (SSOBegun, error) {
	if wait, ok := s.ssoIP.Take(realip.Who(c.IP)); !ok {
		return SSOBegun{}, apperr.TooMany(wait)
	}
	row, err := s.startWith(ctx, in)
	if err != nil {
		return SSOBegun{}, err
	}
	conf, err := s.SSOConfig(row)
	if err != nil {
		return SSOBegun{}, err
	}
	st := flowState{
		Flow: sso.Flow{State: crypto.NewToken(crypto.TokenFlow)}, Org: row.OrgID, Protocol: row.Protocol,
		Remember: in.Remember, Version: row.Version, Expires: s.Now().Add(ssoTTL).UnixMilli(),
	}
	if len(in.Next) <= maxNext {
		st.Next = in.Next
	}
	if in.Tester != nil {
		st.TestBy = in.Tester.User.Name
	}
	address, err := conf.Start(ctx, s.Net, s.PublicURL, &st.Flow)
	if err != nil {
		s.Log.WarnContext(ctx, "sso sign-in did not start", "org_id", row.OrgID, "error", err)
		if st.TestBy != "" {
			return SSOBegun{}, errors.Join(err, s.storeTest(ctx, row.OrgID, core.SSOTest{By: st.TestBy, Error: ssoText(err)}))
		}
		return SSOBegun{}, err
	}
	raw, err := json.Marshal(st)
	return SSOBegun{URL: address, Cookie: s.Keys.Sign(signFlow, raw), Protocol: row.Protocol, TTL: ssoTTL}, err
}

// startWith picks the settings to sign in with.
func (s *Service) startWith(ctx context.Context, in SSOStart) (db.SsoSetting, error) {
	if in.Tester != nil {
		m, err := in.Tester.Org(in.Org, authz.Org, authz.Write)
		if err != nil {
			return db.SsoSetting{}, err
		}
		row, err := s.Store.Read().GetSSOSettings(ctx, m.Org.ID)
		if err == nil && !s.SSOComplete(row) {
			err = refuse(codeOff)
		}
		return row, err
	}
	rows, err := s.ssoRows(ctx)
	if err != nil {
		return db.SsoSetting{}, err
	}
	for _, r := range rows {
		if r.Slug == in.Org || in.Org == "" && len(rows) == 1 {
			return r.SsoSetting, nil
		}
	}
	return db.SsoSetting{}, refuse(codeOff)
}

func ssoText(err error) *apperr.Msg {
	m := apperr.M(ssoTexts[SSOCode(err)])
	return &m
}

// SSOResult is a finished sign-in.
type SSOResult struct {
	Session *NewSession
	// Link is set instead of a session when the person has to prove with a password that the
	// account in Kazami is theirs.
	Link string
	Next string
	Test bool
}

// FinishSSO reads the answer of the provider and signs the person in. The result tells where to
// go even when there is an error.
func (s *Service) FinishSSO(ctx context.Context, c core.Client, protocol, cookie string, answer url.Values) (SSOResult, error) {
	var st flowState
	raw, ok := s.Keys.Verify(signFlow, cookie)
	if !ok || json.Unmarshal(raw, &st) != nil {
		return SSOResult{}, refuse(sso.CodeExpired)
	}
	res := SSOResult{Next: st.Next, Test: st.TestBy != ""}
	state := answer.Get("state")
	if protocol == sso.ProtocolSAML {
		state = answer.Get("RelayState")
	}
	if st.Protocol != protocol || st.State == "" || state != st.State || s.Now().UnixMilli() >= st.Expires {
		return res, refuse(sso.CodeExpired)
	}
	var fresh int64
	if err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		fresh, err = q.UseOnce(ctx, db.UseOnceParams{IDHash: s.Keys.HashToken(st.State), ExpiresAt: st.Expires})
		return err
	}); err != nil {
		return res, err
	}
	if fresh == 0 {
		return res, refuse(sso.CodeExpired)
	}

	row, err := s.Store.Read().GetSSOSettings(ctx, st.Org)
	if err == nil && res.Test && row.Version != st.Version {
		return res, refuse(sso.CodeExpired)
	}
	if meta.NotFound(err) || err == nil && (!s.SSOComplete(row) || !row.Enabled && !res.Test || row.Protocol != protocol) {
		return res, refuse(codeOff)
	}
	if err != nil {
		return res, err
	}
	conf, err := s.SSOConfig(row)
	if err != nil {
		return res, err
	}
	p, err := conf.Finish(ctx, s.Net, s.PublicURL, st.Flow, answer)
	if err != nil {
		s.Log.WarnContext(ctx, "sso sign-in failed", "org_id", row.OrgID, "error", err)
	}
	p.Groups = p.Groups[:min(len(p.Groups), maxGroups)]
	if res.Test {
		return res, s.finishTest(ctx, row, st.TestBy, p, err)
	}
	if err != nil {
		return res, err
	}
	res.Session, res.Link, err = s.enterSSO(ctx, c, row, st.Remember, p)
	if code := SSOCode(err); err != nil && code != codeInternal {
		// The provider knows the person and Kazami does not let them in: admins will want to know why.
		err = errors.Join(err, s.Store.Tx(ctx, func(q *db.Queries) error {
			return audit.Record(ctx, q, s.Now(), audit.Entry{
				OrgID: row.OrgID, Actor: audit.Actor{Kind: audit.ActorSystem, IP: c.IP.String()}, Action: audit.SSOFailed,
				TargetKind: "user", TargetName: p.Email, Params: map[string]any{"reason": code},
			})
		}))
	}
	return res, err
}

func (s *Service) storeTest(ctx context.Context, orgID string, t core.SSOTest) error {
	t.At, t.OK = s.Now().UnixMilli(), t.Error == nil
	raw, err := t.Store()
	if err != nil {
		return err
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetSSOTest(ctx, db.SetSSOTestParams{LastTest: raw, OrgID: orgID})
	})
}

// finishTest saves what the provider said instead of signing in.
func (s *Service) finishTest(ctx context.Context, row db.SsoSetting, by string, p sso.Profile, failed error) error {
	t := core.SSOTest{By: by}
	if failed == nil {
		failed = trusted(row, p)
	}
	if failed != nil {
		t.Error = ssoText(failed)
	} else {
		role, _, err := roleFor(ctx, s.Store.Read(), row, p.Groups)
		if err != nil {
			return err
		}
		t.Email, t.Groups, t.Role = p.Email, p.Groups[:min(len(p.Groups), 50)], role
	}
	return errors.Join(failed, s.storeTest(ctx, row.OrgID, t))
}

// trusted checks that the address in a profile really belongs to the person.
func trusted(row db.SsoSetting, p sso.Profile) error {
	if !valid.Email(p.Email) {
		return refuse(sso.CodeEmail)
	}
	known, err := core.InDomains(row.Domains, p.Email)
	if err != nil {
		return err
	}
	// Entra ID never says whether an address is verified. Then the organization vouches for
	// its own domains by listing them.
	if p.Verified == sso.Yes || p.Verified == sso.Unknown && known {
		return nil
	}
	return refuse(codeUnverified)
}

// roleFor picks the widest role of the groups. mapped is false when groups do not matter here.
func roleFor(ctx context.Context, q *db.Queries, row db.SsoSetting, groups []string) (role string, mapped bool, err error) {
	list, err := q.ListGroupMappings(ctx, row.OrgID)
	if err != nil {
		return "", false, err
	}
	role, best := row.DefaultRole, -1
	for _, g := range list {
		if g.RoleID == authz.Owner || !slices.ContainsFunc(groups, func(x string) bool { return sso.SameGroup(x, g.GroupName) }) {
			continue
		}
		r, err := q.GetRole(ctx, db.GetRoleParams{ID: g.RoleID, OrgID: &row.OrgID})
		if err != nil {
			return "", false, err
		}
		perms, err := core.RolePerms(r)
		if err != nil {
			return "", false, err
		}
		if w := perms.Width(); w > best {
			role, best = r.ID, w
		}
	}
	return role, len(list) > 0, nil
}

// link is what connects an account of the provider with an account in Kazami.
type link struct {
	User     string `json:"u"`
	Org      string `json:"o"`
	Protocol string `json:"p"`
	Issuer   string `json:"i"`
	Subject  string `json:"s"`
	Role     string `json:"r"`
	Mapped   bool   `json:"m,omitempty"`
	Expires  int64  `json:"e"`
}

// enterSSO decides who the profile is and what they may do.
func (s *Service) enterSSO(ctx context.Context, c core.Client, row db.SsoSetting, remember bool, p sso.Profile) (sess *NewSession, pending string, err error) {
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		l := link{Org: row.OrgID, Protocol: row.Protocol, Issuer: p.Issuer, Subject: p.Subject, Expires: s.Now().Add(ssoTTL).UnixMilli()}
		if l.Role, l.Mapped, err = roleFor(ctx, q, row, p.Groups); err != nil {
			return err
		}
		known, err := q.GetIdentity(ctx, db.GetIdentityParams{OrgID: l.Org, Protocol: l.Protocol, Issuer: l.Issuer, Subject: l.Subject})
		if err != nil && !meta.NotFound(err) {
			return err
		}
		var user db.User
		if err == nil {
			user, err = q.GetUser(ctx, known.UserID)
		} else {
			if err := trusted(row, p); err != nil {
				return err
			}
			user, err = q.GetUserByEmail(ctx, p.Email)
		}
		if err != nil && !meta.NotFound(err) {
			return err
		}
		if meta.NotFound(err) {
			if user, err = s.newSSOUser(ctx, q, c, row, p); err != nil {
				return err
			}
		} else {
			risky, err := s.risky(ctx, q, user, l.Org)
			if err != nil {
				return err
			}
			if risky && known.UserID == "" && user.PasswordHash == nil {
				return refuse(codeOtherAccount)
			}
			if risky && user.PasswordHash != nil && !known.Confirmed {
				l.User = user.ID
				raw, err := json.Marshal(l)
				pending = s.Keys.Sign(signLink, raw)
				return err
			}
		}
		l.User = user.ID
		if err := s.useLink(ctx, q, c, row, user, l, false); err != nil {
			return err
		}
		sess, err = s.begin(ctx, q, c, user, remember, methodSSO, l.Org)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return sess, pending, nil
}

// risky tells that whoever controls the provider of one organization would get more than this
// organization already lets them control: an owner or a member of other organizations.
func (s *Service) risky(ctx context.Context, q *db.Queries, user db.User, orgID string) (bool, error) {
	if user.Status != "active" {
		return false, refuse(codeDisabled)
	}
	orgs, err := q.ListEveryMemberOrgIDs(ctx, user.ID)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(orgs, func(other string) bool { return other != orgID }) {
		return true, nil
	}
	mem, err := q.GetMember(ctx, db.GetMemberParams{OrgID: orgID, UserID: user.ID})
	if meta.NotFound(err) {
		return user.PasswordHash != nil, nil
	}
	return err == nil && mem.Role.ID == authz.Owner, err
}

// newSSOUser creates an account without a password.
func (s *Service) newSSOUser(ctx context.Context, q *db.Queries, c core.Client, row db.SsoSetting, p sso.Profile) (db.User, error) {
	now := s.Now().UnixMilli()
	name := p.Name
	if !valid.Text(name, 1, 80) {
		name = p.Email[:strings.LastIndexByte(p.Email, '@')]
	}
	user := db.User{ID: id.New(), Email: p.Email, Name: name, Status: "active"}
	return user, q.CreateUser(ctx, db.CreateUserParams{
		ID: user.ID, Email: user.Email, Name: user.Name, Lang: string(c.Lang), Auth: methodSSO,
		CurrentOrgID: &row.OrgID, CreatedAt: now, UpdatedAt: now,
	})
}

// useLink makes the person a member if needed, updates the role and remembers the account of
// the provider. confirmed means that the person has just entered the password.
func (s *Service) useLink(ctx context.Context, q *db.Queries, c core.Client, row db.SsoSetting, user db.User, l link, confirmed bool) error {
	mem, err := q.GetMember(ctx, db.GetMemberParams{OrgID: l.Org, UserID: user.ID})
	switch {
	case meta.NotFound(err):
		if err := s.joinSSO(ctx, q, c, row, user, l); err != nil {
			return err
		}
	case err != nil:
		return err
	case mem.OrgMember.Status != "active":
		return refuse(codeDisabled)
	case l.Mapped && mem.Role.ID != authz.Owner && mem.Role.ID != l.Role:
		role, err := q.GetRole(ctx, db.GetRoleParams{ID: l.Role, OrgID: &l.Org})
		if err != nil {
			return err
		}
		if err := q.UpdateMemberRole(ctx, db.UpdateMemberRoleParams{RoleID: role.ID, OrgID: l.Org, UserID: user.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: l.Org, Actor: audit.Actor{Kind: audit.ActorSystem, Name: "SSO", IP: c.IP.String()}, Action: audit.SetRole,
			TargetKind: "user", TargetID: user.ID, TargetName: user.Email, Params: map[string]any{"role": role.Name},
		}); err != nil {
			return err
		}
	}
	now := s.Now().UnixMilli()
	if err := q.AddIdentity(ctx, db.AddIdentityParams{
		OrgID: l.Org, Protocol: l.Protocol, Issuer: l.Issuer, Subject: l.Subject, UserID: user.ID, Confirmed: confirmed, CreatedAt: now, LastUsedAt: now,
	}); err != nil {
		return err
	}
	if !confirmed {
		return nil
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: l.Org, Actor: core.UserActor(user, c), Action: audit.SSOLinked, TargetKind: "user", TargetID: user.ID, TargetName: user.Email,
	})
}

// joinSSO lets in a person who is not a member yet: by an invitation, or by the rule of the
// organization that creates everyone the provider knows.
func (s *Service) joinSSO(ctx context.Context, q *db.Queries, c core.Client, row db.SsoSetting, user db.User, l link) error {
	now := s.Now().UnixMilli()
	inv, err := q.GetPendingInvite(ctx, db.GetPendingInviteParams{OrgID: l.Org, Email: user.Email})
	if err == nil && inv.ExpiresAt > now {
		if l.Mapped && inv.RoleID != authz.Owner {
			inv.RoleID = l.Role
		}
		return s.join(ctx, q, c, inv, user)
	}
	if err != nil && !meta.NotFound(err) {
		return err
	}
	if !row.Jit {
		return refuse(codeNoAccount)
	}
	if row.Domains != "[]" {
		if ok, err := core.InDomains(row.Domains, user.Email); err != nil {
			return err
		} else if !ok {
			return refuse(codeDomain)
		}
	}
	if err := q.AddMember(ctx, db.AddMemberParams{OrgID: l.Org, UserID: user.ID, RoleID: l.Role, JoinedAt: now}); err != nil {
		return err
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: l.Org, Actor: core.UserActor(user, c), Action: audit.SSOUserCreated, TargetKind: "user", TargetID: user.ID, TargetName: user.Email,
	})
}

// PendingLink is shown on the sign-in page while a password is needed to connect the accounts.
type PendingLink struct {
	Email   string `json:"email"`
	OrgName string `json:"orgName"`
}

func (s *Service) openLink(value string) *link {
	raw, ok := s.Keys.Verify(signLink, value)
	l := &link{}
	if !ok || json.Unmarshal(raw, l) != nil || s.Now().UnixMilli() >= l.Expires {
		return nil
	}
	return l
}

// linkOf returns the connection that this person has to confirm.
func (s *Service) linkOf(value string, user db.User) *link {
	if l := s.openLink(value); l != nil && l.User == user.ID {
		return l
	}
	return nil
}

// PendingLink describes the connection that waits for a password.
func (s *Service) PendingLink(ctx context.Context, value string) (PendingLink, error) {
	l := s.openLink(value)
	if l == nil {
		return PendingLink{}, apperr.NotFound()
	}
	user, err := s.Store.Read().GetUser(ctx, l.User)
	if err != nil {
		return PendingLink{}, err
	}
	org, err := s.Store.Read().GetOrg(ctx, l.Org)
	return PendingLink{Email: user.Email, OrgName: org.Name}, err
}

// confirmLink connects the accounts after the password was right.
func (s *Service) confirmLink(ctx context.Context, q *db.Queries, c core.Client, user db.User, l *link) error {
	row, err := q.GetSSOSettings(ctx, l.Org)
	if err != nil && !meta.NotFound(err) {
		return err
	}
	if err != nil || !s.SSOReady(row) || row.Protocol != l.Protocol {
		return apperr.New(statusConflict, "sso_changed", "auth.sso.err.expired")
	}
	if _, err := q.GetRole(ctx, db.GetRoleParams{ID: l.Role, OrgID: &l.Org}); meta.NotFound(err) {
		l.Role = row.DefaultRole // deleted a minute ago
	}
	err = s.useLink(ctx, q, c, row, user, *l, true)
	var bad *sso.Error
	if errors.As(err, &bad) {
		return apperr.New(statusForbidden, "sso_refused", ssoTexts[bad.Code])
	}
	return err
}
