//go:build integration

package mail_test

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/dockertest"
)

func TestSendToMailpit(t *testing.T) {
	addrs := dockertest.RunPorts(t, "axllent/mailpit:v1.27.0", []string{"1025/tcp", "8025/tcp"},
		[]string{"MP_SMTP_AUTH=robot:secret", "MP_SMTP_AUTH_ALLOW_INSECURE=1"})
	host, port, err := net.SplitHostPort(addrs[0])
	require.NoError(t, err)
	n, err := strconv.Atoi(port)
	require.NoError(t, err)
	server := mail.Server{Host: host, Port: n, Security: mail.SecurityNone, User: "robot", Password: "secret", From: "kazami@example.com"}

	letter := mail.Reset("ann@example.com", i18n.UK, "hub.example.com", "https://hub.example.com/reset-password/x")
	require.Eventually(t, func() bool { return mail.Send(t.Context(), local, server, letter) == nil }, 30*time.Second, 200*time.Millisecond)

	resp, err := http.Get("http://" + addrs[1] + "/api/v1/message/latest")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		Subject, Text, HTML string
		Inline              []struct{ FileName string }
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	require.Equal(t, "Новий пароль для Kazami", got.Subject)
	require.Contains(t, got.Text, "https://hub.example.com/reset-password/x")
	require.Contains(t, got.HTML, "Задати пароль")
	require.Len(t, got.Inline, 1, "the logo is attached to the letter")

	server.Password = "wrong"
	err = mail.Send(t.Context(), local, server, letter)
	require.Error(t, err)
	require.Equal(t, "smtp.failAuth", mail.Reason(err).Key)
}
