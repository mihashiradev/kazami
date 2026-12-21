// Package mailtest is a tiny SMTP server for tests.
package mailtest

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Letter is a received message.
type Letter struct {
	From, To, Subject string
	Plain, HTML       string
}

var reLink = regexp.MustCompile(`https?://\S+`)

// Link returns the first address in the text.
func (l Letter) Link() string { return reLink.FindString(l.Plain) }

// Server keeps the letters it gets.
type Server struct {
	Port int
	// User and Password turn on authentication. Reject is an address that is refused.
	User, Password, Reject string

	t       testing.TB
	letters chan Letter
}

// New starts a server on a random local port until the end of the test.
func New(t testing.TB) *Server {
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // lives as long as the test
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s := &Server{t: t, Port: ln.Addr().(*net.TCPAddr).Port, letters: make(chan Letter, 100)}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

// Next waits for a letter.
func (s *Server) Next() Letter {
	s.t.Helper()
	select {
	case l := <-s.letters:
		return l
	case <-time.After(10 * time.Second):
		s.t.Fatal("no letter has come")
		return Letter{}
	}
}

// Empty reports whether there are no unread letters.
func (s *Server) Empty() bool { return len(s.letters) == 0 }

func (s *Server) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	in := bufio.NewReader(conn)
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(conn, format+"\r\n", args...) }
	say("220 test")
	var l Letter
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); verb {
		case "EHLO", "HELO":
			if s.User != "" {
				say("250-test")
				say("250 AUTH PLAIN")
			} else {
				say("250 test")
			}
		case "AUTH":
			parts := strings.Fields(line)
			want := base64.StdEncoding.EncodeToString([]byte("\x00" + s.User + "\x00" + s.Password))
			if parts[len(parts)-1] != want {
				say("535 wrong password")
				continue
			}
			say("235 ok")
		case "MAIL":
			l.From = address(line)
			say("250 ok")
		case "RCPT":
			l.To = address(line)
			if s.Reject != "" && l.To == s.Reject {
				say("550 no such user")
				continue
			}
			say("250 ok")
		case "DATA":
			say("354 go on")
			if err := l.read(textproto.NewReader(in).DotReader()); err != nil {
				say("554 %v", err)
				continue
			}
			s.letters <- l
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func address(line string) string {
	_, rest, _ := strings.Cut(line, "<")
	addr, _, _ := strings.Cut(rest, ">")
	return addr
}

func (l *Letter) read(r io.Reader) error {
	msg, err := mail.ReadMessage(r)
	if err != nil {
		return err
	}
	if l.Subject, err = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil {
		return err
	}
	return l.part(textproto.MIMEHeader(msg.Header), msg.Body)
}

func (l *Letter) part(h textproto.MIMEHeader, body io.Reader) error {
	kind, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return err
	}
	if strings.HasPrefix(kind, "multipart/") {
		parts := multipart.NewReader(body, params["boundary"])
		for {
			p, err := parts.NextRawPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if err := l.part(p.Header, p); err != nil {
				return err
			}
		}
	}
	if strings.EqualFold(h.Get("Content-Transfer-Encoding"), "quoted-printable") {
		body = quotedprintable.NewReader(body)
	}
	raw, err := io.ReadAll(body)
	switch kind {
	case "text/plain":
		l.Plain = string(raw)
	case "text/html":
		l.HTML = string(raw)
	}
	return err
}
