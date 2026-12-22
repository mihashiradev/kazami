// Package llm talks to language models of several providers in the same way and knows what they
// can do and cost.
package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Providers.
const (
	Anthropic = "anthropic"
	OpenAI    = "openai"
	Google    = "google"
	Local     = "local" // Ollama, vLLM and others with an OpenAI-compatible API
)

const (
	timeout = 15 * time.Second
	maxBody = 4 << 20
	minKey  = 20
)

type provider struct {
	name, keyPrefix, baseURL string
}

// The names and prefixes repeat src/data/llm.js. Keys of Google have no common prefix any more.
var providers = map[string]provider{
	Anthropic: {"Anthropic", "sk-ant-", "https://api.anthropic.com"},
	OpenAI:    {"OpenAI", "sk-", "https://api.openai.com"},
	Google:    {"Google", "", "https://generativelanguage.googleapis.com"},
	Local:     {},
}

// Providers lists the ids in the order of the UI.
var Providers = []string{Anthropic, OpenAI, Google, Local}

var (
	reModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
	reURL   = regexp.MustCompile(`^https?://\S+$`)
)

// Access is a provider account with the chosen model.
type Access struct {
	Provider string
	BaseURL  string // only for local servers
	Key      string
	Model    string
	// Endpoint is used instead of the address of a provider. For tests.
	Endpoint string
}

func (a Access) endpoint() string {
	if a.Endpoint != "" {
		return a.Endpoint
	}
	if a.Provider == Local {
		return strings.TrimSuffix(a.BaseURL, "/v1") // people copy it with and without
	}
	return providers[a.Provider].baseURL
}

// FastModel is the default model for small tasks. A local server may have only one model.
func (a Access) FastModel() string {
	for _, m := range Models(a.Provider) {
		if m.Fast {
			return m.ID
		}
	}
	return a.Model
}

// Validate normalizes the fields and reports problems with the texts of the UI.
func (a *Access) Validate(f apperr.Fields) {
	a.ValidateKey(f)
	if _, ok := providers[a.Provider]; !ok {
		return
	}
	if _, known := Known(a.Provider, a.Model); !known && (a.Provider != Local || !reModel.MatchString(a.Model)) {
		f.Add("model", "err.value")
	}
}

// ValidateKey is Validate without the model.
func (a *Access) ValidateKey(f apperr.Fields) {
	a.Key, a.BaseURL, a.Model = strings.TrimSpace(a.Key), strings.TrimRight(strings.TrimSpace(a.BaseURL), "/"), strings.TrimSpace(a.Model)
	p, ok := providers[a.Provider]
	if !ok {
		f.Add("provider", "err.value")
		return
	}
	if a.Provider == Local {
		if u, err := url.Parse(a.BaseURL); err != nil || u.Hostname() == "" || u.User != nil || !reURL.MatchString(a.BaseURL) {
			f.Add("baseUrl", "setup.ai.baseUrlErr")
		}
	} else {
		a.BaseURL = ""
	}
	switch {
	case a.Key == "":
		if a.Provider != Local {
			f.Add("key", "settings.ai.keyEmpty")
		}
	case strings.ContainsAny(a.Key, " \t\r\n"):
		f.Add("key", "settings.ai.keySpaces")
	case !strings.HasPrefix(a.Key, p.keyPrefix):
		f.Add("key", "settings.ai.keyPrefix", "provider", p.name, "prefix", p.keyPrefix)
	case len(a.Key) < minKey, len(a.Key) > 512:
		f.Add("key", "settings.ai.keyShort")
	}
}

// Check asks the provider for the chosen model, or for the list if there is none. It proves that
// the key works and the model is available, and it costs nothing, unlike a completion.
func (a Access) Check(ctx context.Context, n safenet.Net) check.Result {
	r, _ := a.Ask(ctx, n)
	return r
}

// List asks a server of one's own what models it has.
func (a Access) List(ctx context.Context, n safenet.Net) ([]string, check.Result) {
	a.Model = ""
	r, list := a.Ask(ctx, n)
	return list, r
}

// Ask is Check that also tells what models a server of one's own has.
func (a Access) Ask(ctx context.Context, n safenet.Net) (r check.Result, models []string) {
	base, header := a.endpoint(), http.Header{}
	path := strings.TrimSuffix("/v1/models/"+url.PathEscape(a.Model), "/")
	switch a.Provider {
	case Anthropic:
		header.Set("X-Api-Key", a.Key)
		header.Set("Anthropic-Version", "2023-06-01")
	case OpenAI:
		header.Set("Authorization", "Bearer "+a.Key)
	case Google:
		header.Set("X-Goog-Api-Key", a.Key)
		path = strings.TrimSuffix("/v1beta/models/"+url.PathEscape(a.Model), "/")
	case Local:
		// Ollama and vLLM differ in how they answer about one model, but both have a list.
		path = "/v1/models"
		if a.Key != "" {
			header.Set("Authorization", "Bearer "+a.Key)
		}
	}
	n.Timeout = timeout
	var body []byte
	r.Do("key", func() *apperr.Msg {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return check.Fail("setup.ai.baseUrlErr")
		}
		req.Header = header
		resp, err := n.Direct().Do(req)
		if err != nil {
			return check.Network(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody)); err != nil {
			return check.Network(err)
		}
		switch {
		case resp.StatusCode == http.StatusOK:
			return nil
		case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden,
			a.Provider == Google && resp.StatusCode == http.StatusBadRequest: // "API key not valid"
			return check.Fail("llm.fail.key")
		case resp.StatusCode == http.StatusNotFound && a.Provider != Local:
			return check.Fail("llm.fail.model", "model", a.Model)
		case resp.StatusCode == http.StatusTooManyRequests:
			return check.Fail("llm.fail.limit")
		}
		return check.Fail("llm.fail.status", "status", resp.StatusCode)
	})
	if a.Provider != Local {
		return r, nil
	}
	r.Do("model", func() *apperr.Msg {
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &list); err != nil {
			return check.Fail("llm.fail.api")
		}
		found := a.Model == ""
		for _, m := range list.Data {
			if Chats(m.ID) {
				models = append(models, m.ID)
			}
			found = found || m.ID == a.Model || strings.TrimSuffix(m.ID, ":latest") == a.Model
		}
		if !found {
			return check.Fail("llm.fail.model", "model", a.Model)
		}
		return nil
	})
	return r, models
}
