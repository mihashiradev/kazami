package setup

import (
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Input is what the hub cannot start without. Everything else has a default and is changed in the
// settings.
type Input struct {
	Org   OrgInput   `json:"org"`
	Owner OwnerInput `json:"owner"`
	// Both are on for a hub whose owner has not decided otherwise.
	Traces *bool `json:"traces,omitempty" description:"Whether the hub takes traces, yes by default"`
	Checks *bool `json:"checks,omitempty" description:"Whether the hub and the agents check sites and other addresses, yes by default"`
	// Clusters are off by default: most hubs have none.
	Clusters *bool `json:"clusters,omitempty" description:"Whether the hub shows clusters such as Docker Swarm, no by default"`
}

// OrgInput is the first organization.
type OrgInput struct {
	Name       string `json:"name" minLength:"2" maxLength:"60"`
	Slug       string `json:"slug" pattern:"^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])$"`
	Timezone   string `json:"timezone"`
	TimeFormat string `json:"timeFormat" enum:"24,12"`
}

// OwnerInput is the first person.
type OwnerInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password" minLength:"12"`
	Lang     string `json:"lang" enum:"ru,uk,en,cs,de,es,fr,hu,it,nl,pl,pt,ro,sk,sv"`
}

// normalize repeats every check of the UI. Field names are "<step>.<field>".
func (in *Input) normalize() error {
	f := apperr.Fields{}
	in.Org.Name = strings.TrimSpace(in.Org.Name)
	if !valid.Text(in.Org.Name, 2, 60) {
		f.Add("org.name", "setup.org.nameErr")
	}
	if !valid.Slug(in.Org.Slug) {
		f.Add("org.slug", "setup.org.slugErr")
	}
	if !valid.Timezone(in.Org.Timezone) {
		f.Add("org.timezone", "err.value")
	}
	if in.Org.TimeFormat != "24" && in.Org.TimeFormat != "12" {
		f.Add("org.timeFormat", "err.value")
	}
	in.Owner.Name, in.Owner.Email = strings.TrimSpace(in.Owner.Name), valid.NormEmail(in.Owner.Email)
	if !valid.Text(in.Owner.Name, 1, 80) {
		f.Add("owner.name", "setup.owner.nameErr")
	}
	if !valid.Email(in.Owner.Email) {
		f.Add("owner.email", "setup.owner.emailErr")
	}
	if !i18n.Valid(in.Owner.Lang) {
		f.Add("owner.lang", "err.value")
	}
	auth.AddPasswordProblem(f, "owner.password", in.Owner.Password, valid.PasswordMin)
	return f.Err()
}
