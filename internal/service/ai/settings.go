package ai

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// ModelRef names a model.
type ModelRef struct {
	Provider string `json:"provider" enum:"anthropic,openai,google,local"`
	ID       string `json:"id" maxLength:"200"`
}

// ProviderState is a connected provider.
type ProviderState struct {
	ID        string         `json:"id" enum:"anthropic,openai,google,local"`
	BaseURL   string         `json:"baseUrl" description:"Only for a server of your own"`
	Key       core.SecretSet `json:"key"`
	AddedBy   string         `json:"addedBy" description:"Empty if the person is gone"`
	AddedAt   time.Time      `json:"addedAt"`
	OK        bool           `json:"ok" description:"The last check went well"`
	CheckedAt *time.Time     `json:"checkedAt"`
	Error     string         `json:"error,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

// Data says what the models may see.
type Data struct {
	SendLogs    bool `json:"sendLogs"`
	MaskSecrets bool `json:"maskSecrets"`
	SendIPs     bool `json:"sendIps"`
}

// Limits hold the spending.
type Limits struct {
	MonthlyUSD   int64 `json:"monthlyUsd" description:"When it is spent, only owners and administrators may ask"`
	PerUserDaily int64 `json:"perUserDaily" description:"Questions of one person a day"`
}

// Spent is the use of the current month.
type Spent struct {
	MonthUSD float64 `json:"monthUsd"`
	Requests int64   `json:"requests"`
	TopUser  string  `json:"topUser" description:"Who asks the most, may be empty"`
}

// Settings of Kazami AI.
type Settings struct {
	Version   int64           `json:"version"`
	Enabled   bool            `json:"enabled"`
	Model     *ModelRef       `json:"model"`
	FastModel *ModelRef       `json:"fastModel" description:"For titles of chats and simple questions"`
	Providers []ProviderState `json:"providers" description:"Only connected ones"`
	Data      Data            `json:"data"`
	Limits    Limits          `json:"limits"`
	Usage     Spent           `json:"usage"`
}

func refOf(provider, model string) *ModelRef {
	if model == "" {
		return nil
	}
	return &ModelRef{provider, model}
}

// Settings reads the settings.
func (s *Service) Settings(ctx context.Context, m *core.Membership) (Settings, error) {
	return s.read(ctx, s.Store.Read(), m)
}

func (s *Service) read(ctx context.Context, q *db.Queries, m *core.Membership) (Settings, error) {
	row, err := q.GetAISettings(ctx, m.Org.ID)
	if err != nil {
		return Settings{}, err
	}
	out := Settings{
		Version: row.Version, Enabled: row.Enabled, Model: refOf(row.ModelProvider, row.ModelID), FastModel: refOf(row.FastProvider, row.FastModelID),
		Providers: []ProviderState{}, Data: Data{row.SendLogs, row.MaskSecrets, row.SendIps}, Limits: Limits{row.MonthlyUsd, row.PerUserDaily},
	}
	list, err := q.ListAIProviders(ctx, m.Org.ID)
	if err != nil {
		return out, err
	}
	for _, p := range list {
		out.Providers = append(out.Providers, ProviderState{
			ID: p.Provider, BaseURL: p.BaseUrl, Key: core.SecretSet{Last4: p.ApiKeyLast4, SetAt: core.MillisPtr(p.ApiKeySetAt)}, AddedBy: p.AddedByName,
			AddedAt: core.Millis(p.UpdatedAt), OK: p.Error == nil, CheckedAt: core.MillisPtr(p.CheckedAt), Problem: problemOf(p.Error),
		})
	}
	slices.SortFunc(out.Providers, func(a, b ProviderState) int {
		return slices.Index(llm.Providers, a.ID) - slices.Index(llm.Providers, b.ID)
	})
	from := monthStart(s.today(m))
	month, err := q.GetAIMonth(ctx, db.GetAIMonthParams{OrgID: m.Org.ID, FromDay: from})
	if err != nil {
		return out, err
	}
	out.Usage = Spent{MonthUSD: month.Usd, Requests: month.Requests}
	top, err := q.GetAITopUser(ctx, db.GetAITopUserParams{OrgID: m.Org.ID, FromDay: from})
	if err != nil && !meta.NotFound(err) {
		return out, err
	}
	out.Usage.TopUser = top.Name
	return out, nil
}

// Patch changes the settings; nil keeps the old value.
type Patch struct {
	Enabled      *bool     `json:"enabled,omitempty"`
	Model        *ModelRef `json:"model,omitempty"`
	FastModel    *ModelRef `json:"fastModel,omitempty"`
	SendLogs     *bool     `json:"sendLogs,omitempty"`
	MaskSecrets  *bool     `json:"maskSecrets,omitempty"`
	SendIPs      *bool     `json:"sendIps,omitempty"`
	MonthlyUSD   *int64    `json:"monthlyUsd,omitempty" minimum:"0" maximum:"1000000"`
	PerUserDaily *int64    `json:"perUserDaily,omitempty" minimum:"1" maximum:"100000"`
}

const (
	maxMonthly = 1_000_000
	maxDaily   = 100_000
)

func set[T comparable](diff map[string]audit.Change, name string, field, next *T) {
	if next == nil || *next == *field {
		return
	}
	diff[name] = audit.Change{From: *field, To: *next}
	*field = *next
}

// SetSettings changes the settings.
func (s *Service) SetSettings(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in Patch) (out Settings, err error) {
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetAISettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		diff, f := map[string]audit.Change{}, apperr.Fields{}
		set(diff, "enabled", &row.Enabled, in.Enabled)
		set(diff, "sendLogs", &row.SendLogs, in.SendLogs)
		set(diff, "maskSecrets", &row.MaskSecrets, in.MaskSecrets)
		set(diff, "sendIps", &row.SendIps, in.SendIPs)
		if v := in.MonthlyUSD; v != nil && (*v < 0 || *v > maxMonthly) {
			f.Add("monthlyUsd", "err.range", "min", 0, "max", maxMonthly)
		}
		if v := in.PerUserDaily; v != nil && (*v < 1 || *v > maxDaily) {
			f.Add("perUserDaily", "err.range", "min", 1, "max", maxDaily)
		}
		set(diff, "monthlyUsd", &row.MonthlyUsd, in.MonthlyUSD)
		set(diff, "perUserDaily", &row.PerUserDaily, in.PerUserDaily)
		choose := func(field string, provider, model *string, next *ModelRef) error {
			if next == nil || next.Provider == *provider && next.ID == *model {
				return nil
			}
			_, err := q.GetAIProvider(ctx, db.GetAIProviderParams{OrgID: m.Org.ID, Provider: next.Provider})
			if meta.NotFound(err) {
				f.Add(field, "ai.notConnected")
				return nil
			}
			if err != nil {
				return err
			}
			a := llm.Access{Provider: next.Provider, BaseURL: "http://local", Model: next.ID, Key: "sk-ant-" + strings.Repeat("0", 20)}
			bad := apperr.Fields{}
			if a.Validate(bad); len(bad) > 0 {
				f.Add(field, "err.value")
				return nil
			}
			diff[field] = audit.Change{From: *model, To: next.ID}
			*provider, *model = next.Provider, next.ID
			return nil
		}
		if err := choose("model", &row.ModelProvider, &row.ModelID, in.Model); err != nil {
			return err
		}
		if err := choose("fastModel", &row.FastProvider, &row.FastModelID, in.FastModel); err != nil {
			return err
		}
		if err := f.Err(); err != nil {
			return err
		}
		if len(diff) > 0 {
			if err := s.save(ctx, q, row); err != nil {
				return err
			}
			if err := recordChange(ctx, q, s.Now(), who, m, diff); err != nil {
				return err
			}
		}
		out, err = s.read(ctx, q, m)
		return err
	})
	return out, err
}

func (s *Service) save(ctx context.Context, q *db.Queries, row db.AiSetting) error {
	return q.UpdateAISettings(ctx, db.UpdateAISettingsParams{
		Enabled: row.Enabled, ModelProvider: row.ModelProvider, ModelID: row.ModelID, FastProvider: row.FastProvider, FastModelID: row.FastModelID,
		SendLogs: row.SendLogs, MaskSecrets: row.MaskSecrets, SendIps: row.SendIps, MonthlyUsd: row.MonthlyUsd, PerUserDaily: row.PerUserDaily,
		UpdatedAt: s.Now().UnixMilli(), OrgID: row.OrgID,
	})
}

// recordChange writes the choice of models apart: the log has its own words for it.
func recordChange(ctx context.Context, q *db.Queries, now time.Time, who *core.Identity, m *core.Membership, diff map[string]audit.Change) error {
	e := audit.Entry{OrgID: m.Org.ID, Actor: who.Actor()}
	for field, action := range map[string]string{"model": audit.SetModel, "fastModel": audit.SetFastModel} {
		c, ok := diff[field]
		if !ok {
			continue
		}
		delete(diff, field)
		e.Action, e.TargetName, e.Diff = action, c.To.(string), map[string]audit.Change{field: c}
		if err := audit.Record(ctx, q, now, e); err != nil {
			return err
		}
	}
	if len(diff) == 0 {
		return nil
	}
	e.Action, e.TargetName, e.Diff = audit.AIChanged, "", diff
	return audit.Record(ctx, q, now, e)
}

// KeyInput connects a provider.
type KeyInput struct {
	BaseURL string  `json:"baseUrl,omitempty" maxLength:"500" description:"Only for a server of your own"`
	Key     *string `json:"key,omitempty" maxLength:"500" description:"Never returned. Without it the old key stays, unless the address changes"`
}

// Connect checks a key and saves it. A key that the provider does not accept is not saved; with
// other failures it is, because the provider may be down.
func (s *Service) Connect(ctx context.Context, who *core.Identity, m *core.Membership, provider string, in KeyInput) (out Settings, err error) {
	if !slices.Contains(llm.Providers, provider) {
		return out, apperr.NotFound()
	}
	old, err := s.Store.Read().GetAIProvider(ctx, db.GetAIProviderParams{OrgID: m.Org.ID, Provider: provider})
	found := err == nil
	if err != nil && !meta.NotFound(err) {
		return out, err
	}
	a, f := llm.Access{Provider: provider, BaseURL: in.BaseURL}, apperr.Fields{}
	switch {
	case in.Key != nil:
		a.Key = *in.Key
	case found:
		if a, err = s.access(old, ""); err != nil {
			return out, err
		}
		if a.BaseURL = in.BaseURL; provider != llm.Local {
			a.BaseURL = ""
		}
	}
	a.ValidateKey(f)
	// Whoever does not know the key must not be able to have it sent to a server of their own.
	if in.Key == nil && a.Key != "" && a.BaseURL != old.BaseUrl {
		f.Add("key", "ai.keyAgain")
	}
	if err := f.Err(); err != nil {
		return out, err
	}
	if provider != llm.Local {
		a.Endpoint = s.o.Endpoint
	}
	models, result := a.List(ctx, s.Net)
	if result.Err != nil && result.Err.Key == "llm.fail.key" {
		return out, apperr.Field("key", result.Err.Key)
	}
	now := s.Now().UnixMilli()
	row := db.SaveAIProviderParams{ID: old.ID, OrgID: m.Org.ID, Provider: provider, BaseUrl: a.BaseURL, AddedBy: &who.User.ID, UpdatedAt: now, CheckedAt: &now}
	if who.Token != nil {
		row.AddedBy = nil
	}
	if !found {
		row.ID = id.New()
	}
	if a.Key != "" {
		row.ApiKey, row.ApiKeyLast4, row.ApiKeySetAt = s.Keys.Seal(crypto.AAD("ai_providers", "api_key", row.ID), a.Key), crypto.Last4(a.Key), &now
	}
	if result.Err != nil {
		row.Error = problem(*result.Err)
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.SaveAIProvider(ctx, row); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.AddLLMKey, TargetName: provider}); err != nil {
			return err
		}
		settings, err := q.GetAISettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		// The first provider brings its models with it.
		diff := map[string]audit.Change{}
		main, fast := firstModels(provider, models)
		if settings.ModelID == "" && main != "" {
			diff["model"] = audit.Change{From: "", To: main}
			settings.ModelProvider, settings.ModelID = provider, main
		}
		if settings.FastModelID == "" && fast != "" {
			diff["fastModel"] = audit.Change{From: "", To: fast}
			settings.FastProvider, settings.FastModelID = provider, fast
		}
		if len(diff) > 0 {
			if err := s.save(ctx, q, settings); err != nil {
				return err
			}
			if err := recordChange(ctx, q, s.Now(), who, m, diff); err != nil {
				return err
			}
		}
		out, err = s.read(ctx, q, m)
		return err
	})
	return out, err
}

// firstModels picks the models of a provider that work best.
func firstModels(provider string, own []string) (main, fast string) {
	for _, m := range llm.Models(provider) {
		if m.Recommended {
			main = m.ID
		}
		if m.Fast {
			fast = m.ID
		}
	}
	if provider == llm.Local && len(own) > 0 {
		main = own[0]
		for _, id := range own { // a big one rather than a small one
			if llm.LocalModel(id).Quality != llm.Low {
				main = id
				break
			}
		}
		fast = main
	}
	return main, fast
}

// CheckKey asks the provider whether the stored key still works.
func (s *Service) CheckKey(ctx context.Context, m *core.Membership, provider string) (Settings, error) {
	p, err := s.Store.Read().GetAIProvider(ctx, db.GetAIProviderParams{OrgID: m.Org.ID, Provider: provider})
	if meta.NotFound(err) {
		return Settings{}, apperr.NotFound()
	}
	if err != nil {
		return Settings{}, err
	}
	a, err := s.access(p, "")
	if err != nil {
		return Settings{}, err
	}
	_, result := a.List(ctx, s.Net)
	if err := s.setCheck(ctx, p, result.Err); err != nil {
		return Settings{}, err
	}
	return s.Settings(ctx, m)
}

func (s *Service) setCheck(ctx context.Context, p db.AiProvider, bad *apperr.Msg) error {
	row := db.SetAIProviderCheckParams{CheckedAt: core.Ptr(s.Now().UnixMilli()), ID: p.ID, Version: p.Version}
	if bad != nil {
		row.Error = problem(*bad)
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error { return q.SetAIProviderCheck(ctx, row) })
}

// Disconnect deletes a key. The models of the provider are not chosen any more.
func (s *Service) Disconnect(ctx context.Context, who *core.Identity, m *core.Membership, provider string) (out Settings, err error) {
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.DeleteAIProvider(ctx, db.DeleteAIProviderParams{OrgID: m.Org.ID, Provider: provider})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.NotFound()
		}
		row, err := q.GetAISettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		changed := false
		if row.ModelProvider == provider {
			row.ModelProvider, row.ModelID, changed = "", "", true
		}
		if row.FastProvider == provider {
			row.FastProvider, row.FastModelID, changed = "", "", true
		}
		if changed {
			if err := s.save(ctx, q, row); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.RemoveLLMKey, TargetName: provider}); err != nil {
			return err
		}
		out, err = s.read(ctx, q, m)
		return err
	})
	return out, err
}

const localListLife = time.Minute

// Models lists the models that can be chosen: the known ones of all cloud providers, connected or
// not, and those of the server of the organization.
func (s *Service) Models(ctx context.Context, m *core.Membership) ([]llm.Model, error) {
	out := []llm.Model{}
	for _, p := range llm.Providers {
		out = append(out, llm.Models(p)...)
	}
	p, err := s.Store.Read().GetAIProvider(ctx, db.GetAIProviderParams{OrgID: m.Org.ID, Provider: llm.Local})
	if meta.NotFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	list, ok := s.lists[p.ID]
	s.mu.Unlock()
	if !ok || list.version != p.Version || s.Now().Sub(list.at) > localListLife {
		a, err := s.access(p, "")
		if err != nil {
			return nil, err
		}
		names, result := a.List(ctx, s.Net)
		if err := s.setCheck(ctx, p, result.Err); err != nil {
			return nil, err
		}
		list = localList{version: p.Version, at: s.Now(), models: nil}
		for _, name := range names {
			list.models = append(list.models, llm.LocalModel(name))
		}
		if result.Err == nil {
			s.mu.Lock()
			s.lists[p.ID] = list
			s.mu.Unlock()
		}
	}
	return append(out, list.models...), nil
}
