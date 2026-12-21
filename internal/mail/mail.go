// Package mail sends letters through the SMTP server of an organization.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"html/template"
	"net"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Timeout limits the delivery of one letter.
const Timeout = 15 * time.Second

// Kinds of connection encryption.
const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
)

// Server is an SMTP server with credentials.
type Server struct {
	Host     string
	Port     int
	Security string
	User     string
	Password string
	From     string
}

// Validate normalizes the fields and reports problems with the texts of the UI.
func (s *Server) Validate(f apperr.Fields) {
	s.Host, s.User, s.From = strings.TrimSpace(s.Host), strings.TrimSpace(s.User), strings.TrimSpace(s.From)
	if s.User == "" {
		s.Password = ""
	}
	if !valid.Host(s.Host) {
		f.Add("host", "smtp.hostErr")
	}
	if s.Port < 1 || s.Port > 65535 {
		f.Add("port", "smtp.portErr")
	}
	switch s.Security {
	case SecurityStartTLS, SecurityTLS, SecurityNone:
	default:
		f.Add("security", "err.value")
	}
	if !valid.Email(s.From) {
		f.Add("from", "smtp.fromErr")
	}
	if s.User != "" && s.Password == "" {
		f.Add("password", "smtp.passwordErr")
	}
	if !valid.Text(s.User, 0, 254) {
		f.Add("user", "err.value")
	}
	if len(s.Password) > 1024 {
		f.Add("password", "err.value")
	}
}

// Letter is a message with one optional button.
type Letter struct {
	To      string
	Also    []string // more recipients of the same letter
	Lang    i18n.Lang
	Subject apperr.Msg
	Title   apperr.Msg
	Text    []apperr.Msg
	Button  *Button
	Footer  apperr.Msg
}

// Button is a link in a letter.
type Button struct {
	Text apperr.Msg
	URL  string
}

//go:embed letter.html logo.png
var files embed.FS

var (
	page    = template.Must(template.ParseFS(files, "letter.html"))
	logo, _ = files.ReadFile("logo.png") // embedded, cannot fail
)

func (l Letter) render() (html, plain string, err error) {
	t := func(m apperr.Msg) string { return i18n.T(l.Lang, m) }
	data := struct {
		Lang, Title, Footer, LinkHint, ButtonText, ButtonURL string
		Text                                                 []string
	}{Lang: string(l.Lang), Title: t(l.Title), Footer: t(l.Footer), LinkHint: t(apperr.M("mail.linkHint"))}
	for _, p := range l.Text {
		data.Text = append(data.Text, t(p))
	}
	parts := append([]string{data.Title}, data.Text...)
	if l.Button != nil {
		data.ButtonText, data.ButtonURL = t(l.Button.Text), l.Button.URL
		parts = append(parts, data.ButtonText+":\n"+data.ButtonURL)
	}
	parts = append(parts, "--\n"+data.Footer)
	var buf bytes.Buffer
	if err := page.Execute(&buf, data); err != nil {
		return "", "", err
	}
	return buf.String(), strings.Join(parts, "\n\n") + "\n", nil
}

// Send delivers a letter. Reason explains the error to a person.
func Send(ctx context.Context, n safenet.Net, s Server, l Letter) error {
	msg := gomail.NewMsg()
	if err := errors.Join(msg.FromFormat("Kazami", s.From), msg.To(append([]string{l.To}, l.Also...)...)); err != nil {
		return err
	}
	html, plain, err := l.render()
	if err != nil {
		return err
	}
	msg.Subject(i18n.T(l.Lang, l.Subject))
	msg.SetDate()
	msg.SetMessageID()
	// Automatic answers ("out of office") must not come back.
	msg.SetGenHeader("Auto-Submitted", "auto-generated")
	msg.SetBodyString(gomail.TypeTextPlain, plain)
	msg.AddAlternativeString(gomail.TypeTextHTML, html)
	if err := msg.EmbedReader("logo.png", bytes.NewReader(logo)); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	n.Timeout = Timeout
	opts := []gomail.Option{
		gomail.WithPort(s.Port),
		gomail.WithTimeout(Timeout),
		gomail.WithTLSPolicy(gomail.TLSMandatory),
		gomail.WithDialContextFunc(n.DialContext),
	}
	plainAuth, loginAuth := gomail.SMTPAuthPlain, gomail.SMTPAuthLogin
	switch s.Security {
	case SecurityTLS:
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS), gomail.WithDialContextFunc(
			func(ctx context.Context, network, addr string) (net.Conn, error) {
				raw, err := n.DialContext(ctx, network, addr)
				if err != nil {
					return nil, err
				}
				conn := tls.Client(raw, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
				if err := conn.HandshakeContext(ctx); err != nil {
					_ = raw.Close()
					return nil, err
				}
				return conn, nil
			}))
	case SecurityNone:
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
		plainAuth, loginAuth = gomail.SMTPAuthPlainNoEnc, gomail.SMTPAuthLoginNoEnc
	}
	if s.User != "" {
		opts = append(opts, gomail.WithUsername(s.User), gomail.WithPassword(s.Password), gomail.WithOpportunisticSMTPAuth(
			gomail.SMTPAuthSCRAMSHA256, gomail.SMTPAuthSCRAMSHA1, gomail.SMTPAuthCramMD5, plainAuth, loginAuth))
	}
	client, err := gomail.NewClient(s.Host, opts...)
	if err != nil {
		return err
	}
	return client.DialAndSendWithContext(ctx, msg)
}

// Reason translates a delivery error.
func Reason(err error) *apperr.Msg {
	var send *gomail.SendError
	text := err.Error()
	switch {
	case strings.Contains(text, "SMTP AUTH failed"):
		return check.Fail("smtp.failAuth")
	case strings.Contains(text, "does not support SMTP AUTH"), errors.Is(err, gomail.ErrNoSupportedAuthDiscovered):
		return check.Fail("smtp.failNoAuth")
	case strings.Contains(text, "STARTTLS"):
		return check.Fail("smtp.failStartTLS")
	case errors.As(err, &send):
		switch send.Reason {
		case gomail.ErrSMTPMailFrom:
			return check.Fail("smtp.failFrom")
		case gomail.ErrSMTPRcptTo:
			return check.Fail("smtp.failTo")
		}
		return check.Fail("smtp.failSend")
	}
	return check.Network(err)
}
