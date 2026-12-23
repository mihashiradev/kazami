package httpapi

import (
	"encoding/csv"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/objstore/s3test"
	"github.com/mihashiradev/kazami/internal/service/instance"
)

func storageForm(server *s3test.Server) m {
	return m{"provider": "s3", "endpoint": server.URL, "region": "us-east-1", "bucket": s3test.Bucket, "prefix": "hub", "pathStyle": true, "verifyTls": true,
		"accessKeyId": s3test.KeyID, "secret": s3test.Secret}
}

const backupsPath = "/instance/backups/settings"

func TestHubOwner(t *testing.T) {
	h, owner := ready(t)
	require.Equal(t, true, owner.signedIn()["hubOwner"])
	status := owner.ok("GET", "/instance/status", nil)
	require.Greater(t, status.at("settingsBytes"), 0.0)
	require.Equal(t, 100.0, status.at("diskTotal"))

	// The owner of another organization has nothing to do with the hub.
	other := invite(h, owner, "petro@example.com", "admin")
	require.Equal(t, false, other.signedIn()["hubOwner"])
	for _, path := range []string{"/instance/status", backupsPath, "/instance/backups"} {
		other.do("GET", path, nil).fails(403, "forbidden")
	}
	other.do("PATCH", backupsPath, m{"keep": 3}).fails(403, "forbidden")
	mine := "/orgs/" + other.ok("POST", "/orgs", m{"name": "Mine"}).at("slug").(string)
	require.Equal(t, false, other.signedIn()["hubOwner"])
	other.do("GET", "/instance/status", nil).fails(403, "forbidden")
	require.NotContains(t, other.ok("GET", mine+"/alert-rules", nil).text, "hub-backup")
	require.Contains(t, owner.ok("GET", "/orgs/acme/alert-rules", nil).text, "hub-backup")
	other.do("POST", "/instance/backups", nil).fails(403, "forbidden")
	h.client().do("GET", "/instance/status", nil).fails(401, "unauthorized")
	token := owner.ok("POST", "/orgs/acme/api-tokens", m{"name": "ci", "scope": "write", "days": nil}).at("token").(string)
	script := h.client()
	script.bearer = token
	script.do("GET", "/instance/status", nil).fails(403, "session_required")
}

func TestBackupSettings(t *testing.T) {
	h, owner := ready(t)
	server := s3test.New(t)
	s := owner.ok("GET", backupsPath, nil)
	require.Equal(t, false, s.at("enabled"))
	require.Equal(t, "Europe/Kyiv", s.at("timezone"))
	require.Equal(t, "all", s.at("contents"))
	require.Nil(t, s.at("nextAt"))
	owner.do("PATCH", backupsPath, m{"enabled": true}).fails(409, "storage_incomplete")
	owner.do("POST", "/instance/backups", nil).fails(409, "storage_incomplete")
	for _, bad := range []m{{"time": "25:00"}, {"schedule": "hourly"}, {"keep": 0}, {"contents": "logs"}, {"timezone": "Mars"}, {"storage": m{"provider": "s3"}}} {
		owner.do("PATCH", backupsPath, bad).fails(422, "validation_failed")
	}
	form := storageForm(server)
	delete(form, "secret")
	res := owner.do("PATCH", backupsPath, m{"storage": form}).fails(422, "validation_failed")
	require.Contains(t, res.text, `"storage.secret"`)

	// The form is checked before it is saved, and the result is not remembered yet.
	require.Equal(t, true, owner.ok("POST", "/instance/backups/test", storageForm(server)).at("ok"))
	require.Nil(t, owner.ok("GET", backupsPath, nil).at("lastTest"))

	s = owner.ok("PATCH", backupsPath, m{"enabled": true, "storage": storageForm(server), "time": "04:30", "keep": 3})
	require.NotContains(t, s.text, s3test.Secret)
	require.Equal(t, "cret", s.at("storage", "secret", "last4"))
	require.Equal(t, "hub/", s.at("storage", "prefix"))
	next, err := time.Parse(time.RFC3339, s.at("nextAt").(string))
	require.NoError(t, err)
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	require.NoError(t, err)
	require.Equal(t, "04:30", next.In(kyiv).Format("15:04"))
	require.True(t, next.After(h.now()) && next.Before(h.now().Add(25*time.Hour)))
	owner.do("PATCH", backupsPath, m{"keep": 5}, "If-Match", `"1"`).fails(412, "version_mismatch")
	require.NotContains(t, h.value("SELECT hex(secret) || config FROM backup_settings"), s3test.Secret)

	// Now the secret is not needed any more.
	require.Equal(t, true, owner.ok("POST", "/instance/backups/test", form).at("ok"))
	require.Equal(t, true, owner.ok("GET", backupsPath, nil).at("lastTest", "ok"))
	form["bucket"] = "missing"
	failed := owner.ok("POST", "/instance/backups/test", form)
	require.Equal(t, false, failed.at("ok"))
	require.Equal(t, true, owner.ok("GET", backupsPath, nil).at("lastTest", "ok"), "another bucket says nothing about the stored one")
	form["bucket"] = "backups-2"
	s = owner.ok("PATCH", backupsPath, m{"storage": form})
	require.Nil(t, s.at("lastTest"))
	require.Equal(t, "cret", s.at("storage", "secret", "last4"), "the secret stays")
	owner.do("PATCH", backupsPath, m{"storage": m{"provider": "r2", "bucket": "b", "accountId": "x"}}).fails(422, "validation_failed")

	log := owner.ok("GET", "/orgs/acme/audit", nil).text
	for _, action := range []string{"backupsChanged", "storageSecret", "storageTested", "storageFailed", `"storage.bucket"`} {
		require.Contains(t, log, action)
	}
	require.NotContains(t, log, s3test.Secret)
}

// latest is the newest backup in the history.
func latest(t *testing.T, b *client) m {
	t.Helper()
	items := b.ok("GET", "/instance/backups", nil).at("items").([]any)
	require.NotEmpty(t, items)
	return items[0].(m)
}

func TestBackupsBySchedule(t *testing.T) {
	h, owner := ready(t)
	server := s3test.New(t)
	wait := func(d time.Duration) {
		h.wait(d)
		owner.login(ownerEmail, ownerPassword) // the session is over by then
	}
	// Backups go at night and on Sundays: the story always begins at noon of a Monday.
	noon := h.now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	noon = noon.AddDate(0, 0, 7-(int(noon.Weekday())+6)%7)
	wait(noon.Sub(h.now()))
	tick := func() { require.NoError(t, h.deps.Instance.Tick(t.Context())) }
	count := func() int { return len(owner.ok("GET", "/instance/backups", nil).at("items").([]any)) }
	alert := func() bool {
		h.evaluate()
		h.wait(2 * time.Minute)
		h.evaluate()
		return strings.Contains(owner.ok("GET", "/orgs/acme/alerts", nil).text, "hub-backup")
	}
	project := newProject(owner, "Shop")
	_, key := newKey(owner, "shop", project)
	require.Equal(t, 204, h.write(key, sample(h.now(), 1, "__name__", "up", "job", "web")).code)
	tick()
	require.Zero(t, count(), "backups are off")

	owner.ok("PATCH", backupsPath, m{"enabled": true, "storage": storageForm(server)})
	tick()
	require.Zero(t, count(), "it is not time yet")
	wait(24 * time.Hour)
	tick()
	tick()
	require.Equal(t, 1, count())
	b := latest(t, owner)
	require.Equal(t, "ok", b["state"], b)
	require.Equal(t, false, b["manual"])
	require.Greater(t, b["bytes"], 0.0)
	require.False(t, alert())
	for _, name := range server.Files() {
		require.Regexp(t, `^hub/kazami-[0-9a-f]{16}/(backups/\d{8}T\d{6}Z-[0-9a-f]{8}\.enc|parts/[0-9a-f]{8}/[0-9a-f]{2}/[0-9a-f]{64})$`, name)
	}

	// The next day the storage does not work: the hub tries again, and only then worries.
	server.Fail(func(*http.Request) (int, string) { return 403, "AccessDenied" })
	wait(24 * time.Hour)
	tick()
	b = latest(t, owner)
	require.Equal(t, "failed", b["state"])
	require.NotEmpty(t, b["error"])
	require.False(t, alert())
	tick()
	require.Equal(t, 2, count(), "not at once")
	h.wait(16 * time.Minute)
	tick()
	require.Equal(t, 3, count())
	require.Equal(t, 2.0, latest(t, owner)["attempt"])
	require.NotEmpty(t, h.mail.Next())
	require.True(t, alert())
	h.wait(20 * time.Minute)
	tick()
	require.Equal(t, 3, count(), "two attempts are enough")

	// A person fixes it and does not wait for the night.
	server.Fail(nil)
	b = owner.ok("POST", "/instance/backups", nil).json()
	require.Equal(t, "running", b["state"])
	h.jobs.Wait()
	b = latest(t, owner)
	require.Equal(t, "ok", b["state"], b)
	require.Equal(t, true, b["manual"])
	require.False(t, alert())
	wait(24 * time.Hour)
	tick()
	require.Equal(t, 5, count(), "the schedule goes on")

	// Weekly means Sunday.
	owner.ok("PATCH", backupsPath, m{"schedule": "weekly", "contents": "settings"})
	wait(7 * 24 * time.Hour)
	tick()
	require.Equal(t, 6, count())
	b = latest(t, owner)
	require.Equal(t, "settings", b["contents"])
	wait(24 * time.Hour)
	tick()
	require.Equal(t, 6, count())
}

func TestMailSettings(t *testing.T) {
	h, owner := ready(t)
	path := "/orgs/acme/settings/mail"
	s := owner.ok("GET", path, nil)
	require.Equal(t, true, s.at("enabled"))
	require.Equal(t, "127.0.0.1", s.at("host"))
	s = owner.ok("POST", path+"/test", nil)
	require.Equal(t, true, s.at("lastTest", "ok"), s.text)
	require.Equal(t, ownerEmail, s.at("lastTest", "to"))
	require.NotEmpty(t, h.mail.Next())

	owner.do("PATCH", path, m{"host": "", "from": "nobody"}).fails(422, "validation_failed")
	owner.do("PATCH", path, m{"user": "robot"}).fails(422, "validation_failed") // needs a password
	s = owner.ok("PATCH", path, m{"user": "robot", "password": "mail-password"})
	require.NotContains(t, s.text, "mail-password")
	require.Equal(t, "word", s.at("password", "last4"))
	require.Nil(t, s.at("lastTest"))
	owner.do("PATCH", path, m{"port": 25}, "If-Match", `"1"`).fails(412, "version_mismatch")

	// The stored password must not travel to a server of somebody else.
	res := owner.do("PATCH", path, m{"host": "smtp.evil.example"}).fails(422, "validation_failed")
	require.Contains(t, res.text, `"password"`)
	owner.ok("PATCH", path, m{"host": "localhost", "password": "mail-password"})
	require.Equal(t, false, owner.ok("POST", path+"/test", nil).at("lastTest", "ok"), "the fake server has no accounts")

	owner.ok("PATCH", path, m{"enabled": false, "host": ""})
	owner.do("POST", path+"/test", nil).fails(409, "mail_off")
	require.Nil(t, owner.ok("GET", path, nil).at("password", "setAt"), "another server must not get the password")
	res = owner.do("PATCH", path, m{"enabled": true, "host": "localhost"}).fails(422, "validation_failed")
	require.Contains(t, res.text, `"password"`)
	owner.ok("PATCH", path, m{"enabled": true, "host": "127.0.0.1", "user": ""})
	viewer := invite(h, owner, "petro@example.com", "viewer")
	viewer.do("PATCH", path, m{"enabled": true}).fails(403, "forbidden")
	log := owner.ok("GET", "/orgs/acme/audit", nil).text
	for _, action := range []string{"mailChanged", "mailPassword", "mailTested"} {
		require.Contains(t, log, action)
	}
	require.NotContains(t, log, "mail-password")
}

func TestAuditFilterAndExport(t *testing.T) {
	h, owner := ready(t)
	for _, name := range []string{"=HYPERLINK(1)", "Shop", "Blog"} {
		newProject(owner, name)
	}
	owner.ok("PATCH", "/orgs/acme/settings/retention", m{"logs": 15})
	actions := func(query string) (out []string) {
		for _, x := range owner.ok("GET", "/orgs/acme/audit?"+query, nil).at("items").([]any) {
			out = append(out, x.(m)["action"].(string))
		}
		return out
	}
	require.Equal(t, []string{"retentionChanged", "createProject", "createProject", "createProject"}, actions("action=createProject,retentionChanged"))
	require.Empty(t, actions("action=Project"))
	require.Empty(t, actions("actor=system"))

	res := owner.ok("GET", "/orgs/acme/audit.csv?action=createProject", nil)
	require.Contains(t, res.header.Get("Content-Disposition"), "audit-acme-")
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(res.text, "\uFEFF"))).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 4)
	require.Equal(t, "'=HYPERLINK(1)", rows[3][6])
	require.Equal(t, "Olha", rows[1][1])
	rows, err = csv.NewReader(strings.NewReader(strings.TrimPrefix(owner.ok("GET", "/orgs/acme/audit.csv?action=nothing", nil).text, "\uFEFF"))).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	h.client().do("GET", "/orgs/acme/audit.csv", nil).fails(401, "unauthorized")
}

func TestUpdates(t *testing.T) {
	answer, code, asked := "", 404, 0
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		require.Equal(t, "kazami-hub", r.UserAgent(), "nothing about this hub may be sent")
		require.Empty(t, r.URL.RawQuery)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(answer))
	}))
	defer github.Close()
	h, owner := ready(t, func(d *Deps) {
		d.Instance = instance.New(d.Core, instance.Options{Dir: t.TempDir(), Releases: github.URL, Version: "1.0.0"})
	})
	state := func() result { return owner.ok("GET", "/instance/status", nil) }
	require.Equal(t, true, state().at("updates", "enabled"))
	require.Nil(t, state().at("updates", "checkedAt"))

	// Nothing is published yet.
	res := owner.ok("POST", "/instance/update-check", nil)
	require.Nil(t, res.at("latest"))
	require.Equal(t, false, res.at("failed"))
	require.NotNil(t, res.at("checkedAt"))

	code, answer = 200, `{"tag_name":"v1.2.0","html_url":"https://github.com/mihashiradev/kazami/releases/tag/v1.2.0","published_at":"2027-01-10T10:00:00Z","body":"notes"}`
	res = owner.ok("POST", "/instance/update-check", nil)
	require.Equal(t, true, res.at("available"))
	require.Equal(t, "1.2.0", state().at("updates", "latest", "version"))

	// A failure keeps what is known. A link to another site is never shown.
	for _, bad := range []string{"not json", `{"tag_name":"latest"}`, `{"tag_name":"v9.0.0","html_url":"https://example.com/kazami"}`} {
		answer = bad
		res = owner.ok("POST", "/instance/update-check", nil)
		require.Equal(t, true, res.at("failed"), bad)
		require.Equal(t, "1.2.0", res.at("latest", "version"), bad)
	}
	code = 500
	require.Equal(t, true, owner.ok("POST", "/instance/update-check", nil).at("failed"))
	invite(h, owner, "petro@example.com", "admin").do("POST", "/instance/update-check", nil).fails(403, "forbidden")

	was := asked
	h, owner = ready(t, func(d *Deps) {
		d.Instance = instance.New(d.Core, instance.Options{Dir: t.TempDir(), Releases: github.URL, NoUpdateCheck: true})
	})
	require.Equal(t, false, owner.ok("GET", "/instance/status", nil).at("updates", "enabled"))
	owner.do("POST", "/instance/update-check", nil).fails(409, "update_check_off")
	require.NoError(t, h.deps.Instance.RunUpdates(t.Context()))
	require.Equal(t, was, asked)
}

func TestLogLevel(t *testing.T) {
	level := new(slog.LevelVar)
	h, owner := ready(t, func(d *Deps) {
		d.Instance = instance.New(d.Core, instance.Options{Dir: t.TempDir(), LogLevel: level})
	})
	require.Equal(t, "info", owner.ok("GET", "/instance/status", nil).at("logLevel"))
	owner.ok("PATCH", "/instance/log-level", m{"level": "debug"})
	require.Equal(t, slog.LevelDebug, level.Level())
	require.Equal(t, "debug", owner.ok("GET", "/instance/status", nil).at("logLevel"))
	require.Contains(t, owner.ok("GET", "/orgs/acme/audit", nil).text, "logLevelChanged")
	for _, bad := range []string{"", "DEBUG", "info+2", "trace"} {
		require.GreaterOrEqual(t, owner.do("PATCH", "/instance/log-level", m{"level": bad}).code, 400, bad)
	}
	require.Equal(t, slog.LevelDebug, level.Level())
	invite(h, owner, "petro@example.com", "admin").do("PATCH", "/instance/log-level", m{"level": "info"}).fails(403, "forbidden")
}
