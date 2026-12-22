package mail

import (
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
)

// Test is the letter of the "send a test email" button.
func Test(to string, lang i18n.Lang, hub string) Letter {
	return Letter{
		To: to, Lang: lang,
		Subject: apperr.M("mail.test.subject"), Title: apperr.M("mail.test.title"),
		Text:   []apperr.Msg{apperr.M("mail.test.text")},
		Footer: apperr.M("mail.footer", "hub", hub),
	}
}

// Invite asks a person to join an organization.
func Invite(to string, lang i18n.Lang, hub, org, inviter, url string, days int) Letter {
	return Letter{
		To: to, Lang: lang,
		Subject: apperr.M("mail.invite.subject", "org", org), Title: apperr.M("mail.invite.title", "org", org),
		Text:   []apperr.Msg{apperr.M("mail.invite.text", "name", inviter, "org", org), apperr.M("mail.invite.expires", "days", days)},
		Button: &Button{Text: apperr.M("mail.invite.button"), URL: url},
		Footer: apperr.M("mail.footer", "hub", hub),
	}
}

// BackupFailed tells an owner of the hub that there is no fresh backup.
func BackupFailed(to string, lang i18n.Lang, hub string, reason apperr.Msg, url string) Letter {
	return Letter{
		To: to, Lang: lang,
		Subject: apperr.M("mail.backup.subject", "hub", hub), Title: apperr.M("mail.backup.title"),
		Text:   []apperr.Msg{apperr.M("mail.backup.text"), reason, apperr.M("mail.backup.next")},
		Button: &Button{Text: apperr.M("mail.backup.button"), URL: url},
		Footer: apperr.M("mail.footer", "hub", hub),
	}
}

// Reset carries a link to set a new password.
func Reset(to string, lang i18n.Lang, hub, url string) Letter {
	return Letter{
		To: to, Lang: lang,
		Subject: apperr.M("mail.reset.subject"), Title: apperr.M("mail.reset.title"),
		Text:   []apperr.Msg{apperr.M("mail.reset.text", "email", to), apperr.M("mail.reset.ignore")},
		Button: &Button{Text: apperr.M("mail.reset.button"), URL: url},
		Footer: apperr.M("mail.footer", "hub", hub),
	}
}
