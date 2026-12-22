package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/service/org"
)

// ——— The hub itself ———

func (a *api) hubStatus(ctx context.Context, _ *call, _ none) (instance.HubStatus, error) {
	return a.Instance.Status(ctx)
}

func (a *api) checkUpdates(ctx context.Context, _ *call, _ none) (instance.Updates, error) {
	return a.Instance.CheckUpdates(ctx)
}

type logLevelIn struct {
	Level string `json:"level" enum:"debug,info,warn,error" required:"true"`
}

func (a *api) setLogLevel(ctx context.Context, c *call, in logLevelIn) (none, error) {
	return none{}, a.Instance.SetLogLevel(ctx, c.who, c.org, in.Level)
}

func translatedBackups(c *call, b instance.BackupSettings) instance.BackupSettings {
	if b.LastTest != nil && b.LastTest.Problem != nil {
		b.LastTest.Error = i18n.T(c.client.Lang, *b.LastTest.Problem)
	}
	return b
}

func (a *api) backupSettings(ctx context.Context, c *call, _ none) (instance.BackupSettings, error) {
	out, err := a.Instance.BackupSettings(ctx)
	return translatedBackups(c, out), err
}

type setBackupsIn struct {
	ifMatch
	instance.BackupPatch
}

func (a *api) setBackupSettings(ctx context.Context, c *call, in setBackupsIn) (instance.BackupSettings, error) {
	out, err := a.Instance.SetBackupSettings(ctx, c.who, c.org, in.IfMatch, in.BackupPatch)
	return translatedBackups(c, out), err
}

func (a *api) testBackupStorage(ctx context.Context, c *call, in objstore.StorageInput) (checkOut, error) {
	r, err := a.Instance.TestStorage(ctx, c.who, c.org, in)
	return checked(c, r, err)
}

func translatedBackup(c *call, b instance.Backup) instance.Backup {
	if b.Problem != nil {
		b.Error = i18n.T(c.client.Lang, *b.Problem)
	}
	return b
}

func (a *api) backups(ctx context.Context, c *call, _ none) (list[instance.Backup], error) {
	items, err := a.Instance.Backups(ctx)
	for i := range items {
		items[i] = translatedBackup(c, items[i])
	}
	return list[instance.Backup]{items}, err
}

func (a *api) startBackup(ctx context.Context, c *call, _ none) (instance.Backup, error) {
	return a.Instance.Start(ctx, c.who, c.org)
}

// ——— Mail of an organization ———

func translatedMail(c *call, s org.MailSettings) org.MailSettings {
	if s.LastTest != nil && s.LastTest.Problem != nil {
		s.LastTest.Error = i18n.T(c.client.Lang, *s.LastTest.Problem)
	}
	return s
}

func (a *api) mail(ctx context.Context, c *call, _ orgPath) (org.MailSettings, error) {
	out, err := a.Org.Mail(ctx, c.org)
	return translatedMail(c, out), err
}

type setMailIn struct {
	orgPath
	ifMatch
	org.MailPatch
}

func (a *api) setMail(ctx context.Context, c *call, in setMailIn) (org.MailSettings, error) {
	out, err := a.Org.SetMail(ctx, c.who, c.org, in.IfMatch, in.MailPatch)
	return translatedMail(c, out), err
}

func (a *api) testMail(ctx context.Context, c *call, _ orgPath) (org.MailSettings, error) {
	out, err := a.Org.TestMail(ctx, c.who, c.org)
	return translatedMail(c, out), err
}

// ——— Export of the change log ———

type exportAuditIn struct {
	orgPath
	auditFilter
}

func (a *api) exportAudit(ctx context.Context, c *call, in exportAuditIn) error {
	h := c.w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audit-%s-%s.csv"`, c.org.Org.Slug, a.Now().UTC().Format(time.DateOnly)))
	h.Set("Cache-Control", "no-store")
	started := false
	w := csv.NewWriter(c.w)
	start := func() error {
		started = true
		if _, err := c.w.Write([]byte("\uFEFF")); err != nil { // otherwise Excel does not see that it is UTF-8
			return err
		}
		return w.Write([]string{"time", "actor", "actor_kind", "ip", "action", "target_kind", "target", "params", "changes"})
	}
	err := a.Org.ExportAudit(ctx, c.org, in.filter(), func(r org.AuditRecord) error {
		if !started {
			if err := start(); err != nil {
				return err
			}
		}
		changes := ""
		if len(r.Diff) > 0 {
			raw, err := json.Marshal(r.Diff)
			if err != nil {
				return err
			}
			changes = string(raw)
		}
		row := []string{r.At.Format(time.RFC3339), r.ActorName, r.ActorKind, r.IP, r.Action, r.TargetKind, r.TargetName, string(r.Params), changes}
		for i := range row {
			row[i] = cell(row[i])
		}
		return w.Write(row)
	})
	if !started {
		if err != nil {
			h.Del("Content-Disposition")
			return err
		}
		err = start()
	}
	w.Flush()
	if err = firstOf(err, w.Error()); err != nil && ctx.Err() == nil {
		a.Log.WarnContext(ctx, "export of the change log is cut", "error", err)
		panic(http.ErrAbortHandler) // the headers are gone; a broken download is better than a short file that looks complete
	}
	return nil
}

func firstOf(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// cell keeps spreadsheets from running names as formulas.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
