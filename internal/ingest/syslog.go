package ingest

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/leodido/go-syslog/v4"
	"github.com/leodido/go-syslog/v4/rfc3164"
	"github.com/leodido/go-syslog/v4/rfc5424"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/meta"
)

const (
	maxSyslogLine   = 64 << 10
	maxSyslogConns  = 256
	maxSyslogPerIP  = 64 // devices behind one address translation look the same
	syslogIdle      = 5 * time.Minute
	syslogFlush     = time.Second
	syslogBatch     = 1000
	syslogReload    = 30 * time.Second
	syslogTransport = "syslog"
	// maxUnknownSyslog is how many senders may wait for a project.
	maxUnknownSyslog = 200
)

// sender is a network that a syslog source takes lines from.
type sender struct {
	org, source string
	net         netip.Prefix
}

// syslogState holds the senders of all organizations and the lines that wait to be written.
type syslogState struct {
	mu      sync.Mutex
	senders []sender
	loaded  time.Time
	pending map[string]*pendingLines // by source
	conns   map[netip.Addr]int
	open    int // all of them
	// closed means that unknown senders are not accepted until the senders are read again.
	closed bool
}

type pendingLines struct {
	org, transport, addr string
	rows                 []logs.Row
}

// syslogLine is a parsed line.
type syslogLine struct {
	row  logs.Row
	host string
}

// syslogParser reads messages. It has a state, so every connection needs its own.
type syslogParser struct{ rfc5424, rfc3164 syslog.Machine }

func newSyslogParser() *syslogParser {
	return &syslogParser{rfc5424.NewParser(rfc5424.WithBestEffort()), rfc3164.NewParser(rfc3164.WithBestEffort(), rfc3164.WithYear(rfc3164.CurrentYear{}))}
}

// syslogLevels turns the severity of syslog into a level: 0–3 error, 4 warn, 5–6 info, 7 debug.
var syslogLevels = [8]string{"error", "error", "error", "error", "warn", "info", "info", "debug"}

var facilities = []string{"kern", "user", "mail", "daemon", "auth", "syslog", "lpr", "news", "uucp", "cron", "authpriv", "ftp", "ntp", "security", "console", "solaris-cron",
	"local0", "local1", "local2", "local3", "local4", "local5", "local6", "local7"}

// plainSyslog cuts the priority off a message that has nothing else of syslog: "<11>text".
func plainSyslog(raw []byte) (level, text string) {
	level, text = "info", string(raw)
	if rest, ok := strings.CutPrefix(text, "<"); ok {
		if digits, tail, ok := strings.Cut(rest, ">"); ok && len(digits) <= 3 {
			if n, err := strconv.Atoi(digits); err == nil && n >= 0 && n < 192 {
				return syslogLevels[n%8], tail
			}
		}
	}
	return level, text
}

// parse reads one message of RFC 5424 or RFC 3164.
func (p *syslogParser) parse(raw []byte, now time.Time) (syslogLine, bool) {
	raw = bytes.TrimRight(raw, "\r\n\x00")
	if len(raw) == 0 {
		return syslogLine{}, false
	}
	var base *syslog.Base
	exact := false
	if i := bytes.IndexByte(raw, '>'); i > 0 && i < 5 && len(raw) > i+2 && raw[i+1] == '1' && raw[i+2] == ' ' {
		if m, _ := p.rfc5424.Parse(raw); m != nil {
			if msg, ok := m.(*rfc5424.SyslogMessage); ok {
				base, exact = &msg.Base, true
			}
		}
	}
	if base == nil {
		if m, _ := p.rfc3164.Parse(raw); m != nil {
			if msg, ok := m.(*rfc3164.SyslogMessage); ok {
				base = &msg.Base
			}
		}
	}
	text := func(p *string) string {
		if p == nil || *p == "-" {
			return ""
		}
		return *p
	}
	line := syslogLine{row: logs.Row{Time: now, Level: "info"}}
	if base == nil || base.Message == nil && base.Appname == nil {
		level, text := plainSyslog(raw) // hardly syslog, but a line still
		line.row.Level, line.row.Message = level, clip(strings.TrimSpace(text), maxMessage)
		line.row.Source = logs.Source{Type: logs.System, Name: syslogTransport}
		return line, line.row.Message != ""
	}
	// Times of RFC 3164 have no zone and devices write their local one, so the time of arrival is
	// closer to the truth.
	if exact && base.Timestamp != nil && !base.Timestamp.IsZero() {
		line.row.Time = *base.Timestamp
	}
	if base.Severity != nil && *base.Severity < 8 {
		line.row.Level = syslogLevels[*base.Severity]
	}
	line.host = clip(text(base.Hostname), maxSource)
	line.row.Source = logs.Source{Type: logs.System, Host: line.host, Name: clip(cmp.Or(text(base.Appname), syslogTransport), maxSource)}
	line.row.Message = clip(strings.TrimSpace(text(base.Message)), maxMessage)
	var attrs attrList
	if base.Facility != nil && int(*base.Facility) < len(facilities) {
		attrs.add("facility", facilities[*base.Facility])
	}
	attrs.add("pid", text(base.ProcID))
	attrs.add("msgid", text(base.MsgID))
	line.row.Attrs = attrs
	return line, line.row.Message != ""
}

// ServeSyslog accepts syslog until ctx is done. Either listener may be nil.
func (s *Service) ServeSyslog(ctx context.Context, udp net.PacketConn, tcp net.Listener) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if udp != nil {
		wg.Go(func() {
			<-ctx.Done()
			_ = udp.Close()
		})
		wg.Go(func() { s.readUDP(ctx, udp) })
	}
	if tcp != nil {
		wg.Go(func() {
			<-ctx.Done()
			_ = tcp.Close()
		})
		wg.Go(func() { s.acceptTCP(ctx, tcp, &wg) })
	}
	tick := time.NewTicker(syslogFlush)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			s.flushSyslog(context.WithoutCancel(ctx))
			return nil
		case <-tick.C:
			s.flushSyslog(ctx)
		}
	}
}

func (s *Service) readUDP(ctx context.Context, conn net.PacketConn) {
	buf, parser := make([]byte, maxSyslogLine), newSyslogParser()
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				s.Log.WarnContext(ctx, "syslog over UDP stopped", "error", err)
			}
			return
		}
		ip := netip.Addr{}
		if a, ok := from.(*net.UDPAddr); ok {
			ip, _ = netip.AddrFromSlice(a.IP)
		}
		_ = s.takeSyslog(ctx, parser, ip.Unmap(), "UDP", buf[:n])
	}
}

func (s *Service) acceptTCP(ctx context.Context, ln net.Listener, wg *sync.WaitGroup) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				s.Log.WarnContext(ctx, "syslog over TCP stopped", "error", err)
			}
			return
		}
		ip := netip.Addr{}
		if a, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
			ip, _ = netip.AddrFromSlice(a.IP)
			ip = ip.Unmap()
		}
		s.syslog.mu.Lock()
		full := s.syslog.open >= maxSyslogConns || s.syslog.conns[ip] >= maxSyslogPerIP
		if !full {
			s.syslog.open++
			s.syslog.conns[ip]++
		}
		s.syslog.mu.Unlock()
		if full {
			_ = conn.Close()
			continue
		}
		wg.Go(func() {
			defer func() {
				_ = conn.Close()
				s.syslog.mu.Lock()
				s.syslog.open--
				if s.syslog.conns[ip]--; s.syslog.conns[ip] <= 0 {
					delete(s.syslog.conns, ip)
				}
				s.syslog.mu.Unlock()
			}()
			s.readTCP(ctx, conn, ip)
		})
	}
}

// readTCP reads frames with octet counting ("12 <34>…") or lines that end with a new line.
func (s *Service) readTCP(ctx context.Context, conn net.Conn, ip netip.Addr) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	r, parser := bufio.NewReaderSize(conn, 32<<10), newSyslogParser()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(syslogIdle))
		first, err := r.Peek(1)
		if err != nil {
			return
		}
		var frame []byte
		if first[0] >= '1' && first[0] <= '9' {
			size, err := r.ReadString(' ')
			if err != nil {
				return
			}
			n, err := strconv.Atoi(strings.TrimSpace(size))
			if err != nil || n <= 0 || n > maxSyslogLine {
				return
			}
			frame = make([]byte, n)
			if _, err := io.ReadFull(r, frame); err != nil {
				return
			}
		} else {
			line, err := r.ReadSlice('\n')
			if errors.Is(err, bufio.ErrBufferFull) {
				for errors.Is(err, bufio.ErrBufferFull) { // a line that is too long is skipped
					_, err = r.ReadSlice('\n')
				}
				continue
			}
			if err != nil && len(line) == 0 {
				return
			}
			frame = append([]byte(nil), line...)
		}
		if !s.takeSyslog(ctx, parser, ip, "TCP", frame) {
			return // nobody waits for this sender, and its connection takes the place of another one
		}
	}
}

// takeSyslog finds the source of a line and keeps the line until the next write. It reports false
// if the sender belongs to nobody.
func (s *Service) takeSyslog(ctx context.Context, parser *syslogParser, ip netip.Addr, transport string, raw []byte) bool {
	line, ok := parser.parse(raw, s.Now())
	if !ok || !ip.IsValid() {
		return true
	}
	org, sourceID, err := s.syslogSource(ctx, ip, line.host)
	if err != nil {
		if ctx.Err() == nil {
			s.Log.WarnContext(ctx, "syslog is not accepted", "error", err)
		}
		return true
	}
	if sourceID == "" {
		s.refusals.WithLabelValues("syslog_unknown").Inc()
		return false
	}
	if line.row.Host == "" {
		line.row.Host = ip.String()
	}
	line.row.Attrs = append(line.row.Attrs, logs.Attr{Name: "sender", Value: ip.String()})
	s.syslog.mu.Lock()
	defer s.syslog.mu.Unlock()
	p := s.syslog.pending[sourceID]
	if p == nil {
		p = &pendingLines{org: org, transport: transport, addr: ip.String()}
		s.syslog.pending[sourceID] = p
	}
	if len(p.rows) < syslogBatch*10 { // beyond this the hub cannot keep up, lines are dropped
		line.row.Number = len(p.rows)
		p.rows = append(p.rows, line.row)
	}
	return true
}

// syslogSource finds the source of a sender: a source whose network has the address, or a new
// unknown source of the first organization, if it takes unknown senders.
func (s *Service) syslogSource(ctx context.Context, ip netip.Addr, host string) (org, sourceID string, err error) {
	if err := s.loadSenders(ctx); err != nil {
		return "", "", err
	}
	s.syslog.mu.Lock()
	best := -1
	for i, one := range s.syslog.senders {
		if one.net.Contains(ip) && (best < 0 || one.net.Bits() > s.syslog.senders[best].net.Bits()) {
			best = i
		}
	}
	if best >= 0 {
		found := s.syslog.senders[best]
		s.syslog.mu.Unlock()
		return found.org, found.source, nil
	}
	closed := s.syslog.closed
	s.syslog.mu.Unlock()
	if closed {
		return "", "", nil
	}
	q := s.Store.Read()
	row, err := q.SyslogOrg(ctx)
	known := int64(0)
	if err == nil {
		known, err = q.CountUnknownSyslog(ctx, row.ID)
	}
	if err != nil && !meta.NotFound(err) {
		return "", "", err
	}
	// Anybody can send syslog, also with addresses that are not theirs.
	if err != nil || !row.SyslogUnknown || known >= maxUnknownSyslog {
		s.syslog.mu.Lock()
		s.syslog.closed = true
		s.syslog.mu.Unlock()
		return "", "", nil
	}
	senders, _ := json.Marshal([]string{netip.PrefixFrom(ip, ip.BitLen()).String()}) // texts always encode
	src, err := s.source(ctx, row.ID, "", "", KindSyslog, "ip:"+ip.String(), Seen{Name: cmp.Or(host, ip.String()), Transport: "UDP/TCP", Addr: ip.String(), Senders: string(senders)})
	if err != nil {
		return "", "", err
	}
	s.ForgetSenders()
	return row.ID, src.id, nil
}

// ForgetSenders makes the hub read the networks of syslog sources again.
func (s *Service) ForgetSenders() {
	s.syslog.mu.Lock()
	defer s.syslog.mu.Unlock()
	s.syslog.loaded = time.Time{}
}

func (s *Service) loadSenders(ctx context.Context) error {
	now := s.Now()
	s.syslog.mu.Lock()
	fresh := now.Sub(s.syslog.loaded) < syslogReload
	s.syslog.mu.Unlock()
	if fresh {
		return nil
	}
	rows, err := s.Store.Read().ListSyslogSources(ctx)
	if err != nil {
		return err
	}
	var list []sender
	for _, r := range rows {
		var nets []string
		if err := json.Unmarshal([]byte(r.Senders), &nets); err != nil {
			return err
		}
		for _, n := range nets {
			if p, err := netip.ParsePrefix(n); err == nil {
				list = append(list, sender{r.OrgID, r.ID, p})
			}
		}
	}
	s.syslog.mu.Lock()
	defer s.syslog.mu.Unlock()
	s.syslog.senders, s.syslog.loaded, s.syslog.closed = list, now, false
	return nil
}

// flushSyslog writes the lines that have come.
func (s *Service) flushSyslog(ctx context.Context) {
	s.syslog.mu.Lock()
	todo := s.syslog.pending
	s.syslog.pending = map[string]*pendingLines{}
	s.syslog.mu.Unlock()
	for sourceID, p := range todo {
		src, err := s.sourceByID(ctx, p.org, sourceID)
		if meta.NotFound(err) {
			continue // deleted a moment ago
		}
		if err == nil {
			k := &key{id: "syslog:" + sourceID, org: p.org}
			_, err = s.writeSourceLogs(ctx, "syslog", k, src, LogBatch{Rows: p.rows}, 0, Seen{Transport: p.transport, Addr: p.addr})
		}
		if err != nil && ctx.Err() == nil {
			s.Log.WarnContext(ctx, "syslog is not written", "source", sourceID, "error", err)
		}
	}
}
