package mail_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/mail/mailtest"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

var local = safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second}

func server(s *mailtest.Server) mail.Server {
	return mail.Server{Host: "127.0.0.1", Port: s.Port, Security: mail.SecurityNone, From: "kazami@example.com"}
}

func TestSend(t *testing.T) {
	smtp := mailtest.New(t)
	letter := mail.Invite("ann@example.com", i18n.RU, "hub.example.com", `<b>"Acme"</b>`, "Ольга", "https://hub.example.com/invite/x", 7)
	require.NoError(t, mail.Send(t.Context(), local, server(smtp), letter))
	got := smtp.Next()
	require.Equal(t, "kazami@example.com", got.From)
	require.Equal(t, `Приглашение в <b>"Acme"</b>`, got.Subject)
	require.Equal(t, "https://hub.example.com/invite/x", got.Link())
	require.Contains(t, got.Plain, "Ольга приглашает вас")
	require.NotContains(t, got.HTML, "<b>")
	require.Contains(t, got.HTML, `href="https://hub.example.com/invite/x"`)
}

func TestReasons(t *testing.T) {
	letter := mail.Test("ann@example.com", i18n.EN, "hub.example.com")
	for _, tc := range []struct {
		want   string
		change func(smtp *mailtest.Server, s *mail.Server)
	}{
		{"smtp.failAuth", func(m *mailtest.Server, s *mail.Server) {
			m.User, m.Password, s.User, s.Password = "u", "right", "u", "wrong"
		}},
		{"smtp.failNoAuth", func(_ *mailtest.Server, s *mail.Server) { s.User, s.Password = "u", "p" }},
		{"smtp.failStartTLS", func(_ *mailtest.Server, s *mail.Server) { s.Security = mail.SecurityStartTLS }},
		{"net.tls", func(_ *mailtest.Server, s *mail.Server) { s.Security = mail.SecurityTLS }},
		{"smtp.failTo", func(m *mailtest.Server, _ *mail.Server) { m.Reject = "ann@example.com" }},
		{"net.refused", func(_ *mailtest.Server, s *mail.Server) { s.Port = 1 }},
	} {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			smtp := mailtest.New(t)
			s := server(smtp)
			tc.change(smtp, &s)
			err := mail.Send(t.Context(), local, s, letter)
			require.Error(t, err)
			require.Equal(t, tc.want, mail.Reason(err).Key, err.Error())
		})
	}
	smtp := mailtest.New(t)
	err := mail.Send(t.Context(), safenet.Net{Timeout: time.Second}, server(smtp), letter)
	require.Equal(t, "net.blocked", mail.Reason(err).Key)
}

func TestValidate(t *testing.T) {
	f := apperr.Fields{}
	s := mail.Server{Host: "bad host", Port: 70000, Security: "ssl", User: "u", From: "x"}
	s.Validate(f)
	require.Len(t, f, 5)
	f = apperr.Fields{}
	s = mail.Server{Host: " smtp.example.com ", Port: 587, Security: "starttls", Password: "left over", From: "a@b.co"}
	s.Validate(f)
	require.Empty(t, f)
	require.Equal(t, "smtp.example.com", s.Host)
	require.Empty(t, s.Password, "a password without a user is dropped")
}

func TestLogoIsTheIconOfTheUI(t *testing.T) {
	want, err := os.ReadFile("../../public/apple-touch-icon.png")
	require.NoError(t, err)
	got, err := os.ReadFile("logo.png")
	require.NoError(t, err)
	require.Equal(t, want, got)
}
