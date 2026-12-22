package setup

import (
	"encoding/json"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/internal/valid"
)

const maxRetentionDays = 3650

// Input is the whole draft of the wizard with the secrets.
type Input struct {
	Org    OrgInput    `json:"org"`
	Owner  OwnerInput  `json:"owner"`
	Signin SigninInput `json:"signin"`
	Mail   MailInput   `json:"mail"`
	Data   DataInput   `json:"data"`
	AI     AIInput     `json:"ai"`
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
	Lang     string `json:"lang" enum:"ru,uk,en"`
}

// SSOInput is an OpenID Connect provider.
type SSOInput struct {
	Provider     string `json:"provider" enum:"keycloak,okta,entra,google,authentik,other"`
	Issuer       string `json:"issuer"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

func (i SSOInput) oidc() sso.OIDC {
	return sso.OIDC{Provider: i.Provider, Issuer: i.Issuer, ClientID: i.ClientID, ClientSecret: i.ClientSecret}
}

// SigninInput is the sign-in step.
type SigninInput struct {
	SSO bool `json:"sso"`
	SSOInput
	Domains     []string `json:"domains"`
	JIT         bool     `json:"jit"`
	DefaultRole string   `json:"defaultRole" enum:"admin,editor,viewer"`
}

// MailServerInput is an SMTP server.
type MailServerInput struct {
	Host     string `json:"host"`
	Port     int    `json:"port" minimum:"1" maximum:"65535"`
	Security string `json:"security" enum:"starttls,tls,none"`
	User     string `json:"user"`
	Password string `json:"password"`
	From     string `json:"from"`
}

func (i MailServerInput) server() mail.Server {
	return mail.Server{Host: i.Host, Port: i.Port, Security: i.Security, User: i.User, Password: i.Password, From: i.From}
}

// MailInput is the mail step.
type MailInput struct {
	Enabled bool `json:"enabled"`
	MailServerInput
}

// StorageInput is a bucket for backups. The fields depend on the provider.
type StorageInput struct {
	Provider     string `json:"provider" enum:"aws,r2,s3"`
	Region       string `json:"region,omitempty"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix,omitempty"`
	StorageClass string `json:"storageClass,omitempty"`
	SSE          string `json:"sse,omitempty"`
	KMSKeyID     string `json:"kmsKeyId,omitempty"`
	Auth         string `json:"auth,omitempty" enum:"keys,role"`
	AccountID    string `json:"accountId,omitempty"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
	Preset       string `json:"preset,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	PathStyle    bool   `json:"pathStyle,omitempty"`
	VerifyTLS    bool   `json:"verifyTls,omitempty"`
	AccessKeyID  string `json:"accessKeyId,omitempty"`
	Secret       string `json:"secret,omitempty"`
}

func (i StorageInput) target() objstore.Target { return objstore.Target(i) }

// DataInput is the data step.
type DataInput struct {
	Retention struct {
		Metrics int64 `json:"metrics" minimum:"1" maximum:"3650"`
		Logs    int64 `json:"logs" minimum:"1" maximum:"3650"`
	} `json:"retention"`
	Starters *bool        `json:"starters,omitempty" description:"Add the starter dashboards and rules of alerts, true by default"`
	Backups  bool         `json:"backups"`
	Storage  StorageInput `json:"storage"`
}

// LLMInput is a provider of language models.
type LLMInput struct {
	Provider string `json:"provider" enum:"anthropic,openai,google,local"`
	BaseURL  string `json:"baseUrl,omitempty"`
	Model    string `json:"model"`
	Key      string `json:"key,omitempty"`
}

func (i LLMInput) access() llm.Access {
	return llm.Access{Provider: i.Provider, BaseURL: i.BaseURL, Key: i.Key, Model: i.Model}
}

// AIInput is the Kazami AI step.
type AIInput struct {
	Enabled bool `json:"enabled"`
	LLMInput
}

// plan is a validated and normalized Input.
type plan struct {
	org       OrgInput
	owner     OwnerInput
	sso       *sso.OIDC // nil when off, as below
	domains   string    // JSON
	jit       bool
	role      string
	mail      *mail.Server
	metrics   int64
	logs      int64
	starters  bool
	storage   *objstore.Target
	storageKV string // JSON
	ai        *llm.Access
}

func section(f apperr.Fields, name string, check func(apperr.Fields)) {
	inner := apperr.Fields{}
	check(inner)
	for field, m := range inner {
		f[name+"."+field] = m
	}
}

// validate repeats every check of the UI. Field names are "<step>.<field>".
func (in Input) validate() (plan, error) {
	p := plan{org: in.Org, owner: in.Owner, role: authz.Viewer, domains: "[]"}
	f := apperr.Fields{}
	section(f, "org", func(f apperr.Fields) {
		p.org.Name = strings.TrimSpace(p.org.Name)
		if !valid.Text(p.org.Name, 2, 60) {
			f.Add("name", "setup.org.nameErr")
		}
		if !valid.Slug(p.org.Slug) {
			f.Add("slug", "setup.org.slugErr")
		}
		if !valid.Timezone(p.org.Timezone) {
			f.Add("timezone", "err.value")
		}
		if p.org.TimeFormat != "24" && p.org.TimeFormat != "12" {
			f.Add("timeFormat", "err.value")
		}
	})
	section(f, "owner", func(f apperr.Fields) {
		p.owner.Name, p.owner.Email = strings.TrimSpace(p.owner.Name), valid.NormEmail(p.owner.Email)
		if !valid.Text(p.owner.Name, 1, 80) {
			f.Add("name", "setup.owner.nameErr")
		}
		if !valid.Email(p.owner.Email) {
			f.Add("email", "setup.owner.emailErr")
		}
		if !i18n.Valid(p.owner.Lang) {
			f.Add("lang", "err.value")
		}
		auth.AddPasswordProblem(f, "password", p.owner.Password, valid.PasswordMin)
	})
	if in.Signin.SSO {
		section(f, "signin", func(f apperr.Fields) {
			o := in.Signin.oidc()
			o.Validate(f)
			p.sso, p.jit = &o, in.Signin.JIT
			domains, ok := sso.Domains(in.Signin.Domains)
			if !ok {
				f.Add("domains", "err.domains")
			}
			raw, _ := json.Marshal(append([]string{}, domains...)) // strings always encode
			p.domains = string(raw)
			switch p.role = in.Signin.DefaultRole; p.role {
			case authz.Admin, authz.Editor, authz.Viewer:
			default:
				f.Add("defaultRole", "err.value")
			}
		})
	}
	if in.Mail.Enabled {
		section(f, "mail", func(f apperr.Fields) {
			s := in.Mail.server()
			s.Validate(f)
			p.mail = &s
		})
	}
	section(f, "data", func(f apperr.Fields) {
		p.metrics, p.logs, p.starters = in.Data.Retention.Metrics, in.Data.Retention.Logs, in.Data.Starters == nil || *in.Data.Starters
		if p.metrics < 1 || p.metrics > maxRetentionDays {
			f.Add("metrics", "err.range", "min", 1, "max", maxRetentionDays)
		}
		if p.logs < 1 || p.logs > maxRetentionDays {
			f.Add("logs", "err.range", "min", 1, "max", maxRetentionDays)
		}
		if in.Data.Backups {
			t := in.Data.Storage.target()
			t.Validate(f)
			p.storage = &t
			raw, _ := json.Marshal(map[string]objstore.Target{t.Provider: t}) // plain fields always encode
			p.storageKV = string(raw)
		}
	})
	if in.AI.Enabled {
		section(f, "ai", func(f apperr.Fields) {
			a := in.AI.access()
			a.Validate(f)
			p.ai = &a
		})
	}
	return p, f.Err()
}
