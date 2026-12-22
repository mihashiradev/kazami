package org

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

// MailSettings is the SMTP server of an organization.
type MailSettings struct {
	Version  int64          `json:"version"`
	Enabled  bool           `json:"enabled"`
	Host     string         `json:"host"`
	Port     int64          `json:"port"`
	Security string         `json:"security" enum:"starttls,tls,none"`
	User     string         `json:"user"`
	Password core.SecretSet `json:"password"`
	From     string         `json:"from"`
	LastTest *MailTest      `json:"lastTest" description:"Null after a change of the server"`
}

// MailTest is the last test letter.
type MailTest struct {
	OK    bool      `json:"ok"`
	At    time.Time `json:"at"`
	By    string    `json:"by"`
	To    string    `json:"to"`
	Error string    `json:"error,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

type storedMailTest struct {
	OK    bool        `json:"ok"`
	At    int64       `json:"at"`
	By    string      `json:"by"`
	To    string      `json:"to"`
	Error *apperr.Msg `json:"error,omitempty"`
}

func mailOf(row db.MailSetting) (MailSettings, error) {
	out := MailSettings{
		Version: row.Version, Enabled: row.Enabled, Host: row.Host, Port: row.Port, Security: row.Security, User: row.Username, From: row.FromAddress,
		Password: core.SecretSet{Last4: row.PasswordLast4, SetAt: core.MillisPtr(row.PasswordSetAt)},
	}
	if row.LastTest == nil {
		return out, nil
	}
	var last storedMailTest
	err := json.Unmarshal([]byte(*row.LastTest), &last)
	out.LastTest = &MailTest{OK: last.OK, At: core.Millis(last.At), By: last.By, To: last.To, Problem: last.Error}
	return out, err
}

// Mail reads the settings of the mail server.
func (s *Service) Mail(ctx context.Context, m *core.Membership) (MailSettings, error) {
	row, err := s.Store.Read().GetMailSettings(ctx, m.Org.ID)
	if err != nil {
		return MailSettings{}, err
	}
	return mailOf(row)
}

// mayChangeMail reports whether the caller may choose the mail server. The server of the first
// organization also carries the links to set a new password for everybody on the hub: whoever
// chooses it can get into any account.
func (s *Service) mayChangeMail(ctx context.Context, who *core.Identity, m *core.Membership) (bool, error) {
	first, err := s.Store.Read().FirstOrg(ctx)
	if err != nil || first != m.Org.ID {
		return err == nil, err
	}
	hub, err := s.HubOwner(ctx, who)
	return hub != nil, err
}

// MailPatch changes the mail server; nil keeps the old value.
type MailPatch struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Host     *string `json:"host,omitempty"`
	Port     *int64  `json:"port,omitempty" minimum:"1" maximum:"65535"`
	Security *string `json:"security,omitempty" enum:"starttls,tls,none"`
	User     *string `json:"user,omitempty"`
	Password *string `json:"password,omitempty" description:"Never returned. Required again when the host changes"`
	From     *string `json:"from,omitempty"`
}

// SetMail changes the mail server. A server that is turned on has to be complete.
func (s *Service) SetMail(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in MailPatch) (out MailSettings, err error) {
	for _, v := range []*string{in.Host, in.User, in.From} {
		if v != nil {
			*v = strings.TrimSpace(*v)
		}
	}
	if own, err := s.mayChangeMail(ctx, who, m); err != nil {
		return out, err
	} else if !own {
		return out, apperr.New(403, "forbidden", "smtp.hubOwner")
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetMailSettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		old, diff := row, map[string]audit.Change{}
		change(diff, "enabled", &row.Enabled, in.Enabled)
		change(diff, "host", &row.Host, in.Host)
		change(diff, "port", &row.Port, in.Port)
		change(diff, "security", &row.Security, in.Security)
		change(diff, "user", &row.Username, in.User)
		change(diff, "from", &row.FromAddress, in.From)

		server := mail.Server{Host: row.Host, Port: int(row.Port), Security: row.Security, User: row.Username, From: row.FromAddress}
		typed := in.Password != nil && *in.Password != ""
		switch {
		case typed:
			server.Password = *in.Password
		case !old.Password.IsZero():
			server.Password = "stored" // only its presence is checked below
		}
		f := apperr.Fields{}
		server.Validate(f)
		if !row.Enabled {
			in.keepProblems(f)
		}
		// Somebody who may change the settings but does not know the password must not be able to
		// have it sent to a server of their own. A server that is off forgets it.
		moved := !typed && !old.Password.IsZero() && !strings.EqualFold(old.Host, row.Host)
		if moved && row.Enabled && row.Username != "" {
			f.Add("password", "smtp.passwordAgain")
		}
		if err := f.Err(); err != nil {
			return err
		}
		row.Host, row.Username, row.FromAddress = server.Host, server.User, server.From
		switch {
		case row.Username == "" || moved:
			row.Password, row.PasswordLast4, row.PasswordSetAt = crypto.Secret{}, "", nil
			typed = false
		case typed:
			row.Password, row.PasswordLast4 = s.Keys.Seal(crypto.AAD("mail_settings", "password", row.OrgID), *in.Password), crypto.Last4(*in.Password)
			row.PasswordSetAt = core.Ptr(s.Now().UnixMilli())
		}
		if len(diff) == 0 && !typed {
			out, err = mailOf(row)
			return err
		}
		if _, only := diff["enabled"]; typed || len(diff) > 1 || !only {
			row.LastTest = nil
		}
		if err := q.UpdateMailSettings(ctx, db.UpdateMailSettingsParams{
			Enabled: row.Enabled, Host: row.Host, Port: row.Port, Security: row.Security, Username: row.Username, Password: row.Password,
			PasswordLast4: row.PasswordLast4, PasswordSetAt: row.PasswordSetAt, FromAddress: row.FromAddress, LastTest: row.LastTest,
			UpdatedAt: s.Now().UnixMilli(), OrgID: row.OrgID,
		}); err != nil {
			return err
		}
		row.Version++
		if out, err = mailOf(row); err != nil {
			return err
		}
		if typed {
			if err := audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.MailPassword}); err != nil {
				return err
			}
		}
		if len(diff) == 0 {
			return nil
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.MailChanged, Diff: diff})
	})
	return out, err
}

// keepProblems leaves only the problems of what was sent: a form of a server that is off may be
// half empty.
func (in *MailPatch) keepProblems(f apperr.Fields) {
	filled := func(v *string) bool { return v != nil && *v != "" }
	for name, sent := range map[string]bool{
		"host": filled(in.Host), "port": in.Port != nil, "security": in.Security != nil, "user": filled(in.User), "from": filled(in.From), "password": false,
	} {
		if !sent {
			delete(f, name)
		}
	}
}

// TestMail sends a letter to the person who asks and remembers the result.
func (s *Service) TestMail(ctx context.Context, who *core.Identity, m *core.Membership) (MailSettings, error) {
	row, err := s.Store.Read().GetMailSettings(ctx, m.Org.ID)
	if err != nil {
		return MailSettings{}, err
	}
	server, on, err := s.MailServer(ctx, m.Org.ID)
	if err != nil {
		return MailSettings{}, err
	}
	if !on {
		return MailSettings{}, conflict("mail_off", "smtp.testOff")
	}
	to := valid.NormEmail(who.User.Email)
	last := storedMailTest{OK: true, At: s.Now().UnixMilli(), By: who.Actor().Name, To: to}
	if err := mail.Send(ctx, s.Net, server, mail.Test(to, i18n.Lang(who.User.Lang), s.PublicURL.Host)); err != nil {
		s.Log.InfoContext(ctx, "test letter failed", "org", m.Org.Slug, "error", err)
		last.OK, last.Error = false, mail.Reason(err)
	}
	raw, err := json.Marshal(last)
	if err != nil {
		return MailSettings{}, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		now, err := q.GetMailSettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if now.Version != row.Version { // the result is about the old settings
			return apperr.Stale()
		}
		row.LastTest = core.Ptr(string(raw))
		if err := q.SetMailTest(ctx, db.SetMailTestParams{LastTest: row.LastTest, OrgID: m.Org.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.MailTested, Params: map[string]any{"ok": last.OK}})
	})
	if err != nil {
		return MailSettings{}, err
	}
	return mailOf(row)
}
