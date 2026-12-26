// Package ai is Kazami AI: it answers questions about the fleet with the help of a language model
// that reads metrics, logs and events through tools of the hub.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/checks"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/search"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Options are the parts of the hub that the model may look into.
type Options struct {
	Telemetry *telemetry.Service
	Hosts     *hosts.Service
	Alerts    *alerts.Service
	Checks    *checks.Service
	Search    *search.Service
	// Endpoint replaces the addresses of the providers. For tests.
	Endpoint string
}

// Service keeps the settings of Kazami AI, chats and running answers.
type Service struct {
	*core.Core
	o Options

	mu   sync.Mutex
	runs map[string]*run // by the id of the answer
	// lists are the models of servers of one's own, by the id of the provider row.
	lists map[string]localList
}

type localList struct {
	version int64
	at      time.Time
	models  []llm.Model
}

// New makes the service.
func New(c *core.Core, o Options) *Service {
	return &Service{Core: c, o: o, runs: map[string]*run{}, lists: map[string]localList{}}
}

// Prepare closes the answers that the previous run of the hub has left unfinished.
func (s *Service) Prepare(ctx context.Context) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.InterruptAIMessages(ctx, db.InterruptAIMessagesParams{Error: problem(apperr.M("ai.interrupted")), FinishedAt: core.Ptr(s.Now().UnixMilli())})
	})
}

type storedMsg struct {
	Key    string         `json:"key"`
	Params map[string]any `json:"params,omitempty"`
}

func problem(m apperr.Msg) *string {
	raw, _ := json.Marshal(storedMsg(m)) // plain values always encode
	return core.Ptr(string(raw))
}

func problemOf(raw *string) *apperr.Msg {
	var m storedMsg
	if raw == nil || json.Unmarshal([]byte(*raw), &m) != nil {
		return nil
	}
	return core.Ptr(apperr.Msg(m))
}

// access opens the key of a provider.
func (s *Service) access(p db.AiProvider, model string) (llm.Access, error) {
	a := llm.Access{Provider: p.Provider, BaseURL: p.BaseUrl, Model: model}
	if p.Provider != llm.Local {
		a.Endpoint = s.o.Endpoint
	}
	if p.ApiKey.IsZero() {
		return a, nil
	}
	var err error
	a.Key, err = s.Keys.Open(crypto.AAD("ai_providers", "api_key", p.ID), p.ApiKey)
	return a, err
}

// setup is what an answer needs to know about the organization.
type setup struct {
	settings   db.AiSetting
	main, fast llm.Access
}

var errOff = apperr.New(409, "ai_off", "ai.off")

// setupOf reads the settings and opens the keys. Kazami AI has to be on and to have a model.
func (s *Service) setupOf(ctx context.Context, org string) (out setup, err error) {
	q := s.Store.Read()
	if out.settings, err = q.GetAISettings(ctx, org); err != nil {
		return out, err
	}
	if !out.settings.Enabled {
		return out, errOff
	}
	open := func(provider, model string) (llm.Access, error) {
		p, err := q.GetAIProvider(ctx, db.GetAIProviderParams{OrgID: org, Provider: provider})
		if meta.NotFound(err) || model == "" {
			return llm.Access{}, apperr.New(409, "ai_no_model", "ai.noModel")
		}
		if err != nil {
			return llm.Access{}, err
		}
		return s.access(p, model)
	}
	if out.main, err = open(out.settings.ModelProvider, out.settings.ModelID); err != nil {
		return out, err
	}
	if out.fast, err = open(out.settings.FastProvider, out.settings.FastModelID); err != nil {
		var none *apperr.Error
		if !errors.As(err, &none) {
			return out, err
		}
		out.fast = out.main
	}
	return out, nil
}
