// Package setup is the first-run wizard: the setup code, connection checks and the
// creation of the first organization with its owner.
package setup

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	codeTTL     = 24 * time.Hour
	tokenTTL    = 2 * time.Hour
	verifyTries = 10
	selfTimeout = 5 * time.Second
)

// Service runs the wizard.
type Service struct {
	*core.Core
	auth       *auth.Service
	verify     *limiter.Limiter
	configured atomic.Bool
	instanceID string
}

// New makes the service.
func New(c *core.Core, a *auth.Service) *Service {
	return &Service{Core: c, auth: a, verify: limiter.New(verifyTries, time.Hour, c.Now), instanceID: rand.Text()}
}

// Configured reports whether the wizard is finished.
func (s *Service) Configured() bool { return s.configured.Load() }

// InstanceID is a random name of this process. The hub finds it behind its own public
// address to make sure that the address leads here and not somewhere else.
func (s *Service) InstanceID() string { return s.instanceID }

// Start loads the state. An unconfigured hub writes a new setup code to the log.
func (s *Service) Start(ctx context.Context) error {
	inst, err := s.Store.Read().GetInstance(ctx)
	if err != nil {
		return err
	}
	if inst.ConfiguredAt != nil {
		s.configured.Store(true)
		return nil
	}
	code, err := s.NewCode(ctx)
	if err != nil {
		return err
	}
	s.Log.Info("setup code: " + code + " (valid 24h), open " + s.Link("/setup"))
	return nil
}

// NewCode replaces the setup code. Only its hash is stored, so the old one cannot be shown again.
func (s *Service) NewCode(ctx context.Context) (string, error) {
	code := crypto.NewSetupCode()
	return code, s.Store.Tx(ctx, func(q *db.Queries) error {
		inst, err := q.GetInstance(ctx)
		if err != nil {
			return err
		}
		if inst.ConfiguredAt != nil {
			return errConfigured()
		}
		return q.SetSetupCode(ctx, db.SetSetupCodeParams{
			SetupCodeHash: s.Keys.HashToken(code), SetupCodeExpiresAt: core.Ptr(s.Now().Add(codeTTL).UnixMilli()), UpdatedAt: s.Now().UnixMilli(),
		})
	})
}

func errConfigured() error {
	return apperr.New(http.StatusConflict, "already_configured", "err.configured")
}

// Verify exchanges the code from the log for a wizard token.
func (s *Service) Verify(ctx context.Context, c core.Client, code string) (token string, expires time.Time, err error) {
	if wait, ok := s.verify.Take(c.IP.String()); !ok {
		return "", time.Time{}, apperr.TooMany(wait)
	}
	inst, err := s.Store.Read().GetInstance(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.Now()
	if inst.SetupCodeExpiresAt == nil || now.UnixMilli() >= *inst.SetupCodeExpiresAt {
		return "", time.Time{}, apperr.Field("code", "err.setupCodeOld")
	}
	if !hmac.Equal(inst.SetupCodeHash, s.Keys.HashToken(crypto.NormalizeSetupCode(code))) {
		return "", time.Time{}, apperr.Field("code", "err.setupCode")
	}
	token, expires = crypto.NewToken(crypto.TokenSetup), now.Add(tokenTTL)
	return token, expires, s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.CreateSetupToken(ctx, db.CreateSetupTokenParams{TokenHash: s.Keys.HashToken(token), ExpiresAt: expires.UnixMilli()})
	})
}

// Authorize checks the wizard token.
func (s *Service) Authorize(ctx context.Context, token string) error {
	_, err := s.Store.Read().GetSetupToken(ctx, db.GetSetupTokenParams{TokenHash: s.Keys.HashToken(token), Now: s.Now().UnixMilli()})
	if meta.NotFound(err) {
		return apperr.New(http.StatusUnauthorized, "setup_token", "err.setupToken")
	}
	return err
}

// Results of the check of the public address.
const (
	URLOk          = "ok"
	URLUnreachable = "unreachable"
	URLTLS         = "tls_error"
	URLMismatch    = "mismatch"
)

// CheckPublicURL asks the hub for its own health through the public address. It finds
// mistakes in DNS and the proxy before people get links that do not work.
func (s *Service) CheckPublicURL(ctx context.Context) string {
	n := s.Net
	// The address comes from the environment, not from the browser.
	n.AllowLoopback, n.Timeout = true, selfTimeout
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Link("/healthz"), nil)
	if err != nil {
		return URLUnreachable
	}
	resp, err := n.Client().Do(req)
	if err != nil {
		if m := check.Network(err); m.Key == "net.cert" || m.Key == "net.tls" {
			return URLTLS
		}
		return URLUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		Instance string `json:"instance"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if json.Unmarshal(raw, &body) != nil || body.Instance != s.instanceID {
		return URLMismatch
	}
	return URLOk
}

// CheckSSO tries an OpenID Connect provider.
func (s *Service) CheckSSO(ctx context.Context, in SSOInput) (check.Result, error) {
	o, f := in.oidc(), apperr.Fields{}
	if o.Validate(f); len(f) > 0 {
		return check.Result{}, f.Err()
	}
	return o.Check(ctx, s.Net), nil
}

// MailCheckInput is a mail server and the address for a test letter.
type MailCheckInput struct {
	MailServerInput
	To string `json:"to"`
}

// CheckMail sends a test letter.
func (s *Service) CheckMail(ctx context.Context, lang i18n.Lang, in MailCheckInput) (check.Result, error) {
	server, f := in.server(), apperr.Fields{}
	server.Validate(f)
	to := valid.NormEmail(in.To)
	if !valid.Email(to) {
		f.Add("to", "setup.owner.emailErr")
	}
	if len(f) > 0 {
		return check.Result{}, f.Err()
	}
	var r check.Result
	r.Do("send", func() *apperr.Msg {
		if err := mail.Send(ctx, s.Net, server, mail.Test(to, lang, s.PublicURL.Host)); err != nil {
			s.Log.DebugContext(ctx, "test letter failed", "error", err)
			return mail.Reason(err)
		}
		return nil
	})
	return r, nil
}

// CheckStorage tries a bucket.
func (s *Service) CheckStorage(ctx context.Context, in objstore.StorageInput) (check.Result, error) {
	t, f := in.Target(), apperr.Fields{}
	if t.Validate(f); len(f) > 0 {
		return check.Result{}, f.Err()
	}
	return t.Check(ctx, s.Net), nil
}

// CheckAI tries a key of a model provider. For a server of one's own the model may be empty: it
// is chosen from the returned list.
func (s *Service) CheckAI(ctx context.Context, in LLMInput) (check.Result, []llm.Model, error) {
	a, f, models := in.access(), apperr.Fields{}, []llm.Model{}
	if in.Provider == llm.Local && in.Model == "" {
		a.ValidateKey(f)
	} else {
		a.Validate(f)
	}
	if len(f) > 0 {
		return check.Result{}, models, f.Err()
	}
	r, names := a.Ask(ctx, s.Net)
	for _, name := range names {
		models = append(models, llm.LocalModel(name))
	}
	return r, models, nil
}
