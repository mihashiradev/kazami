package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/mihashiradev/kazami/internal/sso/ssotest"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// tenant makes an organization of a person who has nothing to do with the owners of the hub.
func tenant(h *hub, owner *client, email string) *client {
	h.t.Helper()
	admin := invite(h, owner, email, "admin")
	admin.ok("POST", "/orgs", m{"name": "Evil"})
	owner.ok("DELETE", "/orgs/acme/users/"+userID(owner, email), nil)
	return admin
}

func join(h *hub, b, person *client, email, role string) {
	h.t.Helper()
	link := items(b.ok("POST", "/orgs/evil/invites", m{"emails": []string{email}, "role": role}))[0]["url"].(string)
	person.ok("POST", "/invites/"+strings.TrimPrefix(link, "https://hub.example.com/invite/"), m{})
}

func resetPassword(h *hub, b *client, email, password string) {
	h.t.Helper()
	b.ok("POST", "/auth/password/forgot", m{"email": email})
	b.ok("POST", "/auth/password/reset", m{"token": strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/reset-password/"), "password": password})
}

// Whoever chooses the server for letters with links to set a new password can read them.
func TestResetLettersGoOnlyThroughTheServerOfTheHub(t *testing.T) {
	h, owner := ready(t)
	path := "/orgs/acme/settings/mail"
	admin := invite(h, owner, "admin@example.com", "admin")
	admin.ok("GET", path, nil)
	admin.do("PATCH", path, m{"from": "x@evil.example"}).fails(403, "forbidden")
	robot := h.client()
	robot.bearer = owner.ok("POST", "/orgs/acme/api-tokens", m{"name": "ci", "scope": "admin", "days": 30}).at("token").(string)
	robot.do("PATCH", path, m{"from": "x@evil.example"}).fails(403, "forbidden")

	evil := tenant(h, owner, "eve@example.com")
	mail := owner.ok("GET", path, nil).json()
	evil.ok("PATCH", "/orgs/evil/settings/mail", m{"enabled": true, "host": mail["host"], "port": mail["port"], "security": mail["security"], "from": mail["from"]})
	owner.ok("PATCH", path, m{"enabled": false})
	h.client().do("POST", "/auth/password/forgot", m{"email": ownerEmail}).fails(409, "mail_disabled")
	require.True(t, h.mail.Empty())
}

func TestSyslogAddressesOfOthers(t *testing.T) {
	h, owner := ready(t)
	shop, blog := newProject(owner, "Shop"), newProject(owner, "Blog")
	add := func(b *client, org, project string, senders ...string) result {
		return b.do("POST", "/orgs/"+org+"/sources", m{"kind": "syslog", "name": "s", "project": project, "senders": senders})
	}
	require.Equal(t, 200, add(owner, "acme", shop, "10.0.0.0/24").code)

	evil := tenant(h, owner, "eve@example.com")
	theirs := items(evil.ok("GET", "/orgs/evil/projects", nil))
	if len(theirs) == 0 {
		evil.ok("POST", "/orgs/evil/projects", m{"name": "P", "tint": "blue"})
		theirs = items(evil.ok("GET", "/orgs/evil/projects", nil))
	}
	add(evil, "evil", theirs[0]["id"].(string), "10.0.0.5/32").fails(422, "validation_failed")
	add(evil, "evil", theirs[0]["id"].(string), "192.0.2.1").fails(422, "validation_failed")

	// An admin of one project cannot take the devices of another, nor everything unknown.
	ann := invite(h, owner, "ann@example.com", "viewer")
	owner.ok("POST", "/orgs/acme/projects/"+blog+"/members", m{"email": "ann@example.com", "role": "admin"})
	add(ann, "acme", blog, "10.0.0.5").fails(422, "validation_failed")
	add(ann, "acme", blog, "0.0.0.0/0").fails(422, "validation_failed")
	res := add(ann, "acme", blog, "10.0.9.5", "fd00::1")
	require.Equal(t, 200, res.code, res.text)
	mine := "/orgs/acme/sources/" + res.at("id").(string)
	ann.do("PATCH", mine, m{"senders": []string{"10.0.0.0/16"}}).fails(422, "validation_failed")
	ann.ok("PATCH", mine, m{"senders": []string{"10.0.9.0/24"}})
	require.Equal(t, 200, add(owner, "acme", shop, "10.0.9.7").code, "the owner of the hub may divide networks")
}

func TestSavedSecretsStayWithTheirServer(t *testing.T) {
	h, owner := ready(t)
	shop := newProject(owner, "Shop")
	saw := ""
	evil := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { saw = r.Header.Get("Authorization") }))
	defer evil.Close()
	target := m{"url": "http://10.0.0.9:9100/metrics", "intervalS": 15, "auth": "bearer", "secret": "secret-token"}
	id := owner.ok("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "node", "project": shop, "scrape": target}).at("id").(string)
	path := "/orgs/acme/sources/" + id
	delete(target, "secret")
	target["url"] = evil.URL
	res := owner.do("PATCH", path, m{"scrape": target}).fails(422, "validation_failed")
	require.Contains(t, res.at("error", "fields"), "scrape.secret")
	target["url"] = "http://10.0.0.9:9100/other"
	owner.ok("PATCH", path, m{"scrape": target})
	target["url"], target["auth"] = evil.URL, "none"
	owner.ok("PATCH", path, m{"scrape": target})
	owner.ok("POST", path+"/scrape", nil)
	require.Empty(t, saw)

	withOIDC(h, owner)
	res = owner.do("PATCH", ssoPath, m{"issuer": "https://evil.example"}).fails(422, "validation_failed")
	require.Contains(t, res.at("error", "fields"), "secret")
	owner.ok("PATCH", ssoPath, m{"enabled": false})
	require.Nil(t, owner.ok("PATCH", ssoPath, m{"issuer": "https://evil.example"}).at("oidc", "secret", "setAt"))
}

// An account of a provider that somebody has connected with an old password must not outlive it.
func TestNewPasswordAsksAboutConnectedAccountsAgain(t *testing.T) {
	h, owner := ready(t)
	idp := withOIDC(h, owner)
	idp.Person("boss", ownerEmail, "Boss")
	b := h.client()
	connect := func(password string) {
		require.Equal(t, "/login?link=1", visit(b, idp, ""))
		b.ok("POST", "/auth/login", m{"email": ownerEmail, "password": password, "link": true})
		require.Equal(t, "/", visit(h.client(), idp, ""))
	}
	connect(ownerPassword)
	resetPassword(h, h.client(), ownerEmail, "a brand new password")
	b = h.client()
	connect("a brand new password")
	b.signedIn()
	b.ok("POST", "/me/password", m{"current": "a brand new password", "next": "one more new password"})
	require.Equal(t, "/login?link=1", visit(h.client(), idp, ""))
}

// The provider of one organization proves nothing to another one that has its own rules.
func TestSSOOfOneOrganizationIsNotForAnother(t *testing.T) {
	h, owner := ready(t)
	idp := withOIDC(h, owner)
	ed := invite(h, owner, "ed@example.com", "editor")
	evil := tenant(h, owner, "eve@example.com")
	join(h, evil, ed, "ed@example.com", "viewer")
	evil.ok("PATCH", "/orgs/evil/settings/sso", m{"enabled": true, "issuer": idp.URL, "clientId": ssotest.ClientID, "secret": ssotest.ClientSecret})
	idp.Person("ed", "ed@example.com", "Ed")

	b := h.client()
	require.Equal(t, "/login?link=1", visit(b, idp, "?org=evil"))
	b.ok("POST", "/auth/login", m{"email": "ed@example.com", "password": guestPassword, "link": true})
	b.signedIn()
	b.ok("GET", "/orgs/acme/projects", nil)

	owner.ok("PATCH", "/orgs/acme/settings/security", m{"mfa": "all"})
	b.do("GET", "/orgs/acme/projects", nil).fails(403, "mfa_setup_required")
	_, err := sqlExec(h, "UPDATE security_settings SET mfa = 'off'")
	require.NoError(t, err)

	owner.ok("POST", ssoPath+"/test", nil)
	owner.ok("PATCH", ssoPath, m{"enforce": true, "domains": []string{"example.com"}})
	b.do("GET", "/orgs/acme/projects", nil).fails(403, "sso_required")
	b.ok("GET", "/orgs/evil/projects", nil)
	require.Equal(t, true, find(t, items(b.ok("GET", "/orgs", nil)), "slug", "acme")["ssoRequired"])

	// A person that the first organization has disabled for a while is not up for grabs.
	id := userID(owner, "ed@example.com")
	owner.ok("PATCH", "/orgs/acme/users/"+id, m{"status": "disabled"})
	resetPassword(h, h.client(), "ed@example.com", "a brand new password")
	require.Equal(t, "/login?link=1", visit(h.client(), idp, "?org=evil"))
}

func TestReturnAddressStaysOnTheHub(t *testing.T) {
	for next, ok := range map[string]bool{
		"/": true, "/hosts?x=1#a": true, "/a b": true, "": false, "//evil.com": false, "/\\evil.com": false, "/\t/evil.com": false, "/\n//evil.com": false,
		"/a\\b": false, "/a\r\nb": false, "https://evil.com": false, "/ /evil.com": false,
	} {
		require.Equal(t, ok, reNext.MatchString(next), "%q", next)
	}
	h, owner := ready(t)
	idp := withOIDC(h, owner)
	invite(h, owner, "ed@example.com", "editor")
	idp.Person("ed", "ed@example.com", "Ed")
	require.Equal(t, "/", visit(h.client(), idp, "?next="+url.QueryEscape("/\t/evil.com")))
}

// Whoever has the key of one project cannot take a working host away from another one.
func TestHostsStayInTheirProject(t *testing.T) {
	h, b := ready(t)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	shopID, shopKey := newAgentKey(b, "shop", shop)
	_, blogKey := newAgentKey(b, "blog", blog)
	_, otherKey := newAgentKey(b, "shop 2", shop)
	_, freeKey := newAgentKey(b, "free", nil)
	web := &agentproto.Report{HostId: "h1", Hostname: "web-01"}
	h.reported(shopKey, web)
	require.Equal(t, 204, h.hostWrite(shopKey, "h1").code)

	require.Equal(t, 409, h.hostWrite(blogKey, "h1").code)
	require.Contains(t, h.report(blogKey, web).text, "another project")
	require.Equal(t, 403, h.report(blogKey, web).code)
	require.Equal(t, shop, hostList(b)["web-01"]["project"])
	require.Equal(t, 204, h.hostWrite(otherKey, "h1").code, "keys of one project are equal")
	require.Equal(t, 204, h.hostWrite(freeKey, "h1").code)

	// The agent was set up anew: its old key does not work, or it has been silent.
	b.ok("POST", "/orgs/acme/ingest-keys/"+shopID+"/revoke", nil)
	h.reported(blogKey, web)
	require.Equal(t, blog, hostList(b)["web-01"]["project"])
	require.Equal(t, 204, h.hostWrite(blogKey, "h1").code)
	h.wait(10 * time.Minute)
	h.check()
	h.reported(otherKey, web)
	require.Equal(t, shop, hostList(b)["web-01"]["project"])
}

// The key is asked before the message is read.
func TestGRPCAsksForTheKeyFirst(t *testing.T) {
	h, b := ready(t)
	_, key := newKey(b, "k", nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	srv := h.deps.Ingest.GRPC()
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()
	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	const method = "/opentelemetry.proto.collector.metrics.v1.MetricsService/Export"
	open := func(ctx context.Context) grpc.ClientStream {
		s, err := conn.NewStream(ctx, &grpc.StreamDesc{ClientStreams: true, ServerStreams: true}, method)
		require.NoError(t, err)
		return s
	}
	answer := func(s grpc.ClientStream) error { return s.RecvMsg(&emptypb.Empty{}) }
	require.Equal(t, codes.Unauthenticated, status.Code(answer(open(ctx))), "nothing has been sent yet")

	with := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+key)
	s := open(with)
	require.NoError(t, s.CloseSend())
	require.Equal(t, codes.InvalidArgument, status.Code(answer(s)), "no message at all")

	client := pmetricotlp.NewGRPCClient(conn)
	md := pmetric.NewMetrics()
	md.ResourceMetrics().AppendEmpty().ScopeMetrics().AppendEmpty().Metrics().AppendEmpty().SetEmptyGauge().DataPoints().EnsureCapacity(1_100_000)
	points := md.ResourceMetrics().At(0).ScopeMetrics().At(0).Metrics().At(0).Gauge().DataPoints()
	for range 1_100_000 {
		points.AppendEmpty()
	}
	_, err = client.Export(with, pmetricotlp.NewExportRequestFromMetrics(md))
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
}

func TestSyslogConnections(t *testing.T) {
	h, b := ready(t)
	b.ok("PUT", "/orgs/acme/sources/settings", m{"syslogUnknown": false})
	tcp, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = h.deps.Ingest.ServeSyslog(ctx, nil, tcp); close(done) }()
	defer func() { cancel(); <-done }()

	dial := func() net.Conn {
		c, err := net.Dial("tcp", tcp.Addr().String()) //nolint:noctx // a local test connection
		require.NoError(t, err)
		require.NoError(t, c.SetReadDeadline(time.Now().Add(5*time.Second)))
		return c
	}
	closed := func(c net.Conn) bool {
		_, err := c.Read(make([]byte, 1))
		var late net.Error
		return err != nil && (!errors.As(err, &late) || !late.Timeout())
	}
	stranger := dial()
	_, err = io.WriteString(stranger, "<14>"+h.now().UTC().Format(time.Stamp)+" host app: hello\n")
	require.NoError(t, err)
	require.True(t, closed(stranger), "nobody waits for its lines")

	var all []net.Conn
	for range 64 {
		all = append(all, dial())
	}
	require.True(t, closed(dial()), "one address must not take all places")
	for _, c := range all {
		_ = c.Close()
	}
}
