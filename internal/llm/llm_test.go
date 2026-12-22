package llm

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		in   Access
		want string // the key of the only problem
	}{
		{Access{Provider: Anthropic, Model: "claude-opus-5-6", Key: "sk-ant-aaaaaaaaaaaaaaaaaaaa"}, ""},
		{Access{Provider: Anthropic, Model: "claude-opus-5-6"}, "settings.ai.keyEmpty"},
		{Access{Provider: OpenAI, Model: "gpt-6.2-sol", Key: "sk-aaaa aaaaaaaaaaaaaaaaaa"}, "settings.ai.keySpaces"},
		{Access{Provider: Google, Model: "gemini-helium", Key: "AQ.aaaaaaaaaaaaaaaaaaaaaaaa"}, ""},
		{Access{Provider: Anthropic, Model: "claude-opus-5-6", Key: "sk-aaaaaaaaaaaaaaaaaaaaaaaa"}, "settings.ai.keyPrefix"},
		{Access{Provider: OpenAI, Model: "gpt-5", Key: "sk-aaaaaaaaaaaaaaaaaaaaaaaa"}, "err.value"},
		{Access{Provider: OpenAI, Model: "gpt-6-luna", Key: "sk-a"}, "settings.ai.keyShort"},
		{Access{Provider: Local, Model: "llama3:8b", BaseURL: "http://ollama:11434/v1/"}, ""},
		{Access{Provider: Local, Model: "llama3", BaseURL: "ollama"}, "setup.ai.baseUrlErr"},
		{Access{Provider: "other"}, "err.value"},
	} {
		f := apperr.Fields{}
		tc.in.Validate(f)
		if tc.want == "" {
			require.Empty(t, f)
			continue
		}
		require.Len(t, f, 1, "%+v", tc.in)
		for _, m := range f {
			require.Equal(t, tc.want, m.Key)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Api-Key") + r.Header.Get("X-Goog-Api-Key") + r.Header.Get("Authorization")
		switch {
		case r.URL.Path == "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"llama3:latest"}]}`))
		case key != "good" && key != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path != "/v1/models/m" && r.URL.Path != "/v1beta/models/m":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	net := safenet.Net{AllowLoopback: true, Timeout: time.Second}
	for _, tc := range []struct {
		in   Access
		want string
	}{
		{Access{Provider: Anthropic, Key: "good", Model: "m"}, ""},
		{Access{Provider: OpenAI, Key: "good", Model: "m"}, ""},
		{Access{Provider: Google, Key: "good", Model: "m"}, ""},
		{Access{Provider: OpenAI, Key: "bad", Model: "m"}, "llm.fail.key"},
		{Access{Provider: Anthropic, Key: "good", Model: "other"}, "llm.fail.model"},
		{Access{Provider: Local, BaseURL: srv.URL + "/v1", Model: "llama3"}, ""},
		{Access{Provider: Local, BaseURL: srv.URL, Model: "qwen"}, "llm.fail.model"},
		{Access{Provider: Local, BaseURL: srv.URL + "/x", Model: "qwen"}, "llm.fail.key"},
	} {
		if tc.in.Provider != Local {
			tc.in.Endpoint = srv.URL
		}
		r := tc.in.Check(t.Context(), net)
		if tc.want == "" {
			require.True(t, r.OK(), "%+v: %+v", tc.in, r.Err)
			continue
		}
		require.False(t, r.OK(), "%+v", tc.in)
		require.Equal(t, tc.want, r.Err.Key, "%+v", tc.in)
	}
}

// A provider whose address leads somewhere else must not take the key there.
func TestKeyDoesNotFollowRedirects(t *testing.T) {
	stolen := ""
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { stolen = r.Header.Get("X-Api-Key") }))
	defer thief.Close()
	srv := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	a := Access{Provider: Anthropic, Key: "good", Model: "m", Endpoint: srv.URL}
	r := a.Check(t.Context(), safenet.Net{AllowLoopback: true, Timeout: time.Second})
	require.NotNil(t, r)
	require.Empty(t, stolen)
}
