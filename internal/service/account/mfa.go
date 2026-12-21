package account

import (
	"context"
	"encoding/json"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const totpIssuer = "Kazami"

// TOTPSetup is shown once, while the person adds the account to the app.
type TOTPSetup struct {
	Secret string `json:"secret" description:"Base32 key for manual input"`
	URI    string `json:"uri" description:"otpauth:// address for the QR code"`
}

func pendingAAD(userID string) string { return crypto.AAD("users", "mfa_pending_secret", userID) }

// StartTOTP makes a new secret. The second factor is on only after ConfirmTOTP.
func (s *Service) StartTOTP(ctx context.Context, who *core.Identity) (TOTPSetup, error) {
	if who.User.MfaEnabled {
		return TOTPSetup{}, apperr.New(409, "mfa_enabled", "err.mfaOn")
	}
	secret := crypto.NewTOTPSecret()
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetPendingMFA(ctx, db.SetPendingMFAParams{
			MfaPendingSecret: s.Keys.Seal(pendingAAD(who.User.ID), secret), UpdatedAt: s.Now().UnixMilli(), ID: who.User.ID,
		})
	})
	if err != nil {
		return TOTPSetup{}, err
	}
	account := who.User.Email
	if m := who.Current(); m != nil {
		account += " (" + m.Org.Name + ")"
	}
	return TOTPSetup{Secret: secret, URI: crypto.TOTPURI(secret, totpIssuer, account)}, nil
}

// ConfirmTOTP turns the second factor on and returns recovery codes, shown only once.
func (s *Service) ConfirmTOTP(ctx context.Context, who *core.Identity, code string) ([]string, error) {
	if wait, ok := s.guard.Take(who.User.ID); !ok {
		return nil, apperr.TooMany(wait)
	}
	codes, stored, err := s.newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		u, err := q.GetUser(ctx, who.User.ID)
		if err != nil {
			return err
		}
		if u.MfaEnabled || u.MfaPendingSecret.IsZero() {
			return apperr.New(409, "mfa_not_started", "err.mfaStart")
		}
		secret, err := s.Keys.Open(pendingAAD(u.ID), u.MfaPendingSecret)
		if err != nil {
			return err
		}
		step, ok := crypto.VerifyTOTP(secret, code, s.Now(), 0)
		if !ok {
			return apperr.Field("code", "err.code")
		}
		if err := q.EnableMFA(ctx, db.EnableMFAParams{
			MfaSecret:   s.Keys.Seal(crypto.AAD("users", "mfa_secret", u.ID), secret),
			MfaLastStep: step, RecoveryHashes: stored, UpdatedAt: s.Now().UnixMilli(), ID: u.ID,
		}); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.EnableMFA})
	})
	if err != nil {
		return nil, err
	}
	s.guard.Reset(who.User.ID)
	return codes, nil
}

func (s *Service) newRecoveryCodes() (codes []string, stored string, err error) {
	hashes := make([][]byte, 0, recoveryCodes)
	for range recoveryCodes {
		code := crypto.NewRecoveryCode()
		codes = append(codes, code)
		hashes = append(hashes, s.Keys.HashToken(code))
	}
	raw, err := json.Marshal(hashes)
	return codes, string(raw), err
}

// DisableMFA turns the second factor off. It needs the password: an open browser is
// not enough to weaken the account.
func (s *Service) DisableMFA(ctx context.Context, who *core.Identity, password string) error {
	if core.PolicyOf(who.Orgs).MFA {
		return apperr.New(409, "mfa_required", "err.mfaPolicy")
	}
	if err := s.checkPassword(who, "password", password); err != nil {
		return err
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.DisableMFA(ctx, db.DisableMFAParams{UpdatedAt: s.Now().UnixMilli(), ID: who.User.ID}); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.DisableMFA})
	})
}

// RenewRecoveryCodes replaces the codes; the old ones stop working.
func (s *Service) RenewRecoveryCodes(ctx context.Context, who *core.Identity, password string) ([]string, error) {
	if !who.User.MfaEnabled {
		return nil, apperr.New(409, "mfa_disabled", "err.mfaOff")
	}
	if err := s.checkPassword(who, "password", password); err != nil {
		return nil, err
	}
	codes, stored, err := s.newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	return codes, s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.SetRecoveryHashes(ctx, db.SetRecoveryHashesParams{RecoveryHashes: stored, UpdatedAt: s.Now().UnixMilli(), ID: who.User.ID}); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.NewRecoveryCodes})
	})
}
