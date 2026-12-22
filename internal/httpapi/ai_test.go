package httpapi

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/llm/llmtest"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const claudeKey = "sk-ant-test-0000000000000000"

// withAI connects an imitation of a provider.
func withAI(b *client) {
	b.h.t.Helper()
	b.ok("PUT", "/orgs/acme/settings/ai/providers/anthropic", m{"key": llmtest.Key})
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"enabled": true})
}

// ask asks a question and waits for the answer.
func ask(b *client, chat, text string) (id string, answer m) {
	b.h.t.Helper()
	id = b.ok("POST", "/orgs/acme/ai/messages", m{"chat": chat, "text": text}).at("chat", "id").(string)
	b.h.jobs.Wait()
	list := b.ok("GET", "/orgs/acme/ai/chats/"+id, nil).at("messages").([]any)
	return id, list[len(list)-1].(m)
}

// broken makes a host whose container runs out of memory.
func broken(h *hub, b *client) (key string) {
	h.t.Helper()
	_, key = newAgentKey(b, "agent", nil)
	say := func(c *agentproto.Container) {
		h.wait(30 * time.Second)
		h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "worker-01", Facts: &agentproto.HostFacts{DockerVersion: "29", Ips: []string{"10.1.2.3"}}, Containers: []*agentproto.Container{c}})
	}
	say(box("api", "running", 1000))
	say(box("api", "running", 1000))
	say(box("api", "exited", 1000, func(c *agentproto.Container) {
		c.ExitCode, c.FinishedAtMs, c.OomKilled, c.LastLine = 137, h.now().UnixMilli(), true, "allocating 200 MB"
	}))
	now := h.now()
	for i := range 5 {
		h.metrics(key, "h1", sample(now.Add(time.Duration(i-5)*30*time.Second), float64(100+i*90), "__name__", "container_memory_rss_bytes", "container", "api"))
	}
	require.Equal(h.t, 200, h.agentLogs(key, "b1", now.Add(-time.Minute), "api", "connected to postgres://app:hunter2@10.1.2.3/shop", "ERROR out of memory").code)
	h.flushLogs()
	return key
}

func TestAIAnswer(t *testing.T) {
	h, b := ready(t)
	broken(h, b)
	b.do("POST", "/orgs/acme/ai/messages", m{"text": "hello"}).fails(409, "ai_off")
	withAI(b)
	h.llm.Questions()
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		switch {
		case strings.Contains(q.System, "You sort questions"):
			return llmtest.Answer{Text: "title: Restarts of api\nkind: deep"}
		case len(q.Results()) == 0:
			return llmtest.Answer{Reasoning: "Events first.", Text: "Let me look.", Calls: []llmtest.Call{
				{Name: "container_events", Args: `{"host":"worker-01","name":"api"}`},
				{Name: "logs_search", Args: `{"name":["api"],"from":"-1h"}`},
				{Name: "logs_histogram", Args: `{"name":"api"}`},
				{Name: "make_chart", Args: `{"title":"Memory","query":"container_memory_rss_bytes{host=\"worker-01\"}","from":"-10m","threshold":512}`},
				{Name: "promql_query", Args: `{"query":"sum("}`},
				{Name: "rm_rf", Args: `{}`},
			}}
		}
		return llmtest.Answer{Text: "It is **killed** for lack of memory on addr-worker-01.\n\n```next\n[{\"label\":\"Logs\",\"link\":\"logs:name=api\"}]\n```"}
	})
	id, answer := ask(b, "", "Почему перезапускается @worker-01?")
	require.Equal(t, "done", answer["status"], answer)
	require.Equal(t, "claude-sonnet-5-6", answer["model"])
	require.Equal(t, "Events first.Let me look.\n\n", answer["reasoning"])
	steps := []string{}
	for _, s := range answer["steps"].([]any) {
		steps = append(steps, s.(m)["kind"].(string))
	}
	require.Equal(t, []string{"events", "logs", "histogram", "chart", "metrics"}, steps)
	blocks := answer["blocks"].([]any)
	require.Len(t, blocks, 3)
	chart := blocks[0].(m)["charts"].([]any)[0].(m)
	require.Equal(t, "Memory", chart["title"])
	require.Equal(t, 512.0, chart["threshold"])
	require.NotEmpty(t, chart["series"])
	require.Equal(t, "It is **killed** for lack of memory on 10.1.2.3.", blocks[1].(m)["text"], "addresses come back")
	require.Equal(t, "/logs", blocks[2].(m)["next"].([]any)[0].(m)["link"].(m)["path"])
	require.Equal(t, "Restarts of api", b.ok("GET", "/orgs/acme/ai/chats", nil).at("items").([]any)[0].(m)["title"])

	asked := h.llm.Questions()
	require.Len(t, asked, 3)
	require.Equal(t, "claude-haiku-5-5", asked[0].Model)
	first, second := asked[1], asked[2]
	require.Contains(t, first.Last(), "@worker-01 is a host.")
	require.Contains(t, first.Last(), "Language of the interface")
	results := second.Results()
	require.Len(t, results, 6)
	require.Contains(t, results[0], "exit code 137")
	require.Contains(t, results[1], "postgres://app:***@addr-worker-01/shop")
	require.Contains(t, results[1], "ERROR")
	require.Contains(t, results[2], "1 errors")
	require.Contains(t, results[3], "The chart is shown")
	require.Contains(t, results[4], "wrong")
	require.Contains(t, results[5], "no such tool")
	raw, err := json.Marshal([]any{first.Raw, second.Raw})
	require.NoError(t, err)
	require.NotContains(t, string(raw), "hunter2")
	require.NotContains(t, string(raw), "10.1.2.3")

	// The next question goes with the old ones but without their tools.
	_, answer = ask(b, id, "И что делать?")
	require.Equal(t, "done", answer["status"])
	asked = h.llm.Questions()
	said := asked[1].Said
	require.Len(t, said, 3)
	require.Equal(t, "Почему перезапускается @worker-01?", said[0].Text)
	require.Contains(t, said[1].Text, "It is **killed**")
	require.Contains(t, said[2].Text, "Looked at for the previous answer: events worker-01/api")

	usage := b.ok("GET", "/orgs/acme/settings/ai", nil).at("usage").(m)
	require.Equal(t, 2.0, usage["requests"])
	require.Positive(t, usage["monthUsd"])
	require.NotEmpty(t, usage["topUser"])

	// Without the permission to send logs their texts do not leave the hub.
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"sendLogs": false})
	_, answer = ask(b, "", "Why does api restart?")
	require.Equal(t, "done", answer["status"])
	asked = h.llm.Questions()
	require.NotContains(t, asked[1].Tools, "logs_search")
	results = asked[2].Results()
	require.Contains(t, results[0], "exit code 137")
	require.NotContains(t, results[0], "allocating")
	require.Contains(t, results[1], "no such tool")

	// Chats are nobody's business.
	other := invite(h, b, "ed@example.com", "viewer")
	require.Empty(t, other.ok("GET", "/orgs/acme/ai/chats", nil).at("items"))
	other.do("GET", "/orgs/acme/ai/chats/"+id, nil).fails(404, "not_found")
	other.do("POST", "/orgs/acme/ai/messages", m{"chat": id, "text": "x"}).fails(404, "not_found")
	other.do("DELETE", "/orgs/acme/ai/chats/"+id, nil).fails(404, "not_found")

	b.ok("PATCH", "/orgs/acme/ai/chats/"+id, m{"title": "  Память  "})
	require.Equal(t, "Память", b.ok("GET", "/orgs/acme/ai/chats/"+id, nil).at("title"))
	b.ok("DELETE", "/orgs/acme/ai/chats/"+id, nil)
	b.do("GET", "/orgs/acme/ai/chats/"+id, nil).fails(404, "not_found")
	h.wait(91 * 24 * time.Hour)
	require.NoError(t, h.deps.Auth.Clean(t.Context()))
	b = h.client().login(ownerEmail, ownerPassword)
	require.Empty(t, b.ok("GET", "/orgs/acme/ai/chats", nil).at("items"))
}

func TestAISimpleQuestion(t *testing.T) {
	h, b := ready(t)
	withAI(b)
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if strings.Contains(q.System, "You sort questions") {
			return llmtest.Answer{Text: "title: \"Hosts.\"\nkind: simple"}
		}
		return llmtest.Answer{Text: "None."}
	})
	id, answer := ask(b, "", "How many hosts?")
	require.Equal(t, "claude-haiku-5-5", answer["model"], "the fast model answers itself")
	require.Equal(t, "Hosts", b.ok("GET", "/orgs/acme/ai/chats/"+id, nil).at("title"))

	// The fast model fails: the main one goes on.
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if strings.Contains(q.System, "You sort questions") {
			return llmtest.Answer{Status: 400, Error: "no"}
		}
		return llmtest.Answer{Text: "None."}
	})
	id, answer = ask(b, "", "How many hosts are there in the fleet?")
	require.Equal(t, "claude-sonnet-5-6", answer["model"])
	require.Equal(t, "How many hosts are there in the fleet?", b.ok("GET", "/orgs/acme/ai/chats/"+id, nil).at("title"))
}

func TestAIFailures(t *testing.T) {
	h, b := ready(t)
	withAI(b)
	for _, c := range []struct {
		say  llmtest.Answer
		want string
	}{
		{llmtest.Answer{Refuse: true}, "declined"},
		{llmtest.Answer{Text: "Half", Cut: true}, "cut off"},
		{llmtest.Answer{Text: " "}, "said nothing"},
		{llmtest.Answer{Status: 401, Error: "bad key"}, "didn’t accept the key"},
	} {
		h.llm.Think(func(q llmtest.Question) llmtest.Answer {
			if strings.Contains(q.System, "You sort questions") {
				return llmtest.Answer{Text: "title: x\nkind: deep"}
			}
			return c.say
		})
		_, answer := ask(b, "", "hello")
		require.Equal(t, "error", answer["status"])
		require.Contains(t, answer["error"], c.want)
	}
	p := b.ok("GET", "/orgs/acme/settings/ai", nil).at("providers").([]any)[0].(m)
	require.Equal(t, false, p["ok"], "the settings show that the key is bad")
	require.Contains(t, p["error"], "key")

	// A model that never stops calling tools has to answer in the end.
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if q.Final {
			return llmtest.Answer{Text: "That is all."}
		}
		return llmtest.Answer{Calls: []llmtest.Call{{Name: "list_hosts", Args: `{}`}}}
	})
	_, answer := ask(b, "", "loop")
	require.Equal(t, "done", answer["status"], answer)
	require.Len(t, answer["steps"], 11)
}

func TestAIStreamAndStop(t *testing.T) {
	h, b := ready(t)
	withAI(b)
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if strings.Contains(q.System, "You sort questions") {
			return llmtest.Answer{Text: "title: Long\nkind: deep"}
		}
		return llmtest.Answer{Text: strings.Repeat("Word after word. ", 2000), Pause: 5 * time.Millisecond}
	})
	srv := httptest.NewServer(h.h)
	defer srv.Close()
	res := b.ok("POST", "/orgs/acme/ai/messages", m{"text": "Tell me"})
	chat, answer := res.at("chat", "id").(string), res.at("answer", "id").(string)
	watch := func() (func() m, func()) {
		req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/api/v1/orgs/acme/ai/chats/"+chat+"/messages/"+answer+"/events", nil)
		require.NoError(t, err)
		for _, k := range b.cookies {
			req.AddCookie(k)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))
		in := bufio.NewScanner(res.Body)
		in.Buffer(nil, 1<<20)
		return func() (out m) {
			for in.Scan() {
				if text, ok := strings.CutPrefix(in.Text(), "data: "); ok {
					require.NoError(t, json.Unmarshal([]byte(text), &out))
					return out
				}
			}
			return nil
		}, func() { _ = res.Body.Close() }
	}
	next, leave := watch()
	e := next()
	require.Equal(t, true, e["first"])
	title := ""
	for e["status"] != "answering" {
		if v, ok := e["title"].(string); ok {
			title = v
		}
		e = next()
	}
	require.Equal(t, "Long", title)
	leave() // the page is closed, the answer goes on
	next, leave = watch()
	defer leave()
	e = next()
	require.Equal(t, true, e["first"])
	require.Equal(t, "answering", e["status"])
	require.NotEmpty(t, e["blocks"])

	b.ok("POST", "/orgs/acme/ai/chats/"+chat+"/stop", nil)
	for e != nil && e["status"] == "answering" {
		e = next()
	}
	require.Equal(t, "stopped", e["status"])
	require.Nil(t, next(), "the stream is over")
	list := b.ok("GET", "/orgs/acme/ai/chats/"+chat, nil).at("messages").([]any)
	require.Equal(t, "stopped", list[1].(m)["status"])
	require.NotEmpty(t, list[1].(m)["blocks"], "what is written stays")

	// A page that is opened between the tools and the text gets empty lists, not null.
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if len(q.Results()) == 0 {
			return llmtest.Answer{Calls: []llmtest.Call{{Name: "list_alerts", Args: "{}"}}}
		}
		return llmtest.Answer{Reasoning: strings.Repeat("Hm. ", 2000), Pause: 5 * time.Millisecond}
	})
	early := b.ok("POST", "/orgs/acme/ai/messages", m{"chat": chat, "text": "Tell me"}).at("answer", "id")
	require.Eventually(t, func() bool {
		list = b.ok("GET", "/orgs/acme/ai/chats/"+chat, nil).at("messages").([]any)
		last := list[len(list)-1].(m)
		require.Equal(t, early, last["id"])
		require.NotNil(t, last["blocks"])
		require.NotNil(t, last["steps"])
		return len(last["steps"].([]any)) == 1 && last["reasoning"] != ""
	}, 10*time.Second, 10*time.Millisecond)
	b.ok("POST", "/orgs/acme/ai/chats/"+chat+"/stop", nil)
	h.llm.Think(func(llmtest.Question) llmtest.Answer {
		return llmtest.Answer{Text: strings.Repeat("Word after word. ", 2000), Pause: 5 * time.Millisecond}
	})

	// No more than three at once, and a new question in the same chat stops the old one.
	var chats []string
	for range 3 {
		chats = append(chats, b.ok("POST", "/orgs/acme/ai/messages", m{"text": "Tell me"}).at("chat", "id").(string))
	}
	b.do("POST", "/orgs/acme/ai/messages", m{"text": "Tell me"}).fails(409, "ai_busy")
	b.ok("POST", "/orgs/acme/ai/messages", m{"chat": chats[0], "text": "Tell me more"})
	list = b.ok("GET", "/orgs/acme/ai/chats/"+chats[0], nil).at("messages").([]any)
	require.Len(t, list, 4)
	require.Equal(t, "stopped", list[1].(m)["status"])
	for _, id := range chats {
		b.ok("DELETE", "/orgs/acme/ai/chats/"+id, nil)
	}
	h.jobs.Wait()
}

func TestAILimits(t *testing.T) {
	h, b := ready(t)
	withAI(b)
	h.llm.Think(func(llmtest.Question) llmtest.Answer { return llmtest.Answer{Text: "title: x\nkind: deep"} })
	viewer := invite(h, b, "ed@example.com", "viewer")
	require.Equal(t, 50.0, viewer.ok("GET", "/orgs/acme/ai", nil).at("left"))
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"perUserDaily": 2})
	ask(viewer, "", "one")
	ask(viewer, "", "two")
	res := viewer.do("POST", "/orgs/acme/ai/messages", m{"text": "three"}).fails(429, "ai_limit")
	require.Contains(t, res.at("error", "message"), "2")
	require.Equal(t, 0.0, viewer.ok("GET", "/orgs/acme/ai", nil).at("left"))
	h.wait(24 * time.Hour)
	b, viewer = h.client().login(ownerEmail, ownerPassword), h.client().login("ed@example.com", guestPassword)
	ask(viewer, "", "three")

	// The money is over: owners and administrators may still ask.
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"monthlyUsd": 0})
	require.Equal(t, false, viewer.ok("GET", "/orgs/acme/ai", nil).at("budget"))
	res = viewer.do("POST", "/orgs/acme/ai/messages", m{"text": "four"}).fails(429, "ai_limit")
	require.Contains(t, res.at("error", "message"), "$0")
	require.Equal(t, true, b.ok("GET", "/orgs/acme/ai", nil).at("budget"))
	_, answer := ask(b, "", "four")
	require.Equal(t, "done", answer["status"])

	nobody := invite(h, b, "no@example.com", newRole(b, "Nobody", nil))
	nobody.do("GET", "/orgs/acme/ai", nil).fails(403, "forbidden")
	nobody.do("POST", "/orgs/acme/ai/messages", m{"text": "x"}).fails(403, "forbidden")
	viewer.do("GET", "/orgs/acme/settings/ai", nil).fails(403, "forbidden")
}

func TestAISettings(t *testing.T) {
	h, b := ready(t)
	get := func() m { return b.ok("GET", "/orgs/acme/settings/ai", nil).json() }
	one := get()
	require.Equal(t, false, one["enabled"])
	require.Nil(t, one["model"])
	require.Equal(t, m{"monthlyUsd": 50.0, "perUserDaily": 50.0}, one["limits"])
	require.Equal(t, m{"sendLogs": true, "maskSecrets": true, "sendIps": false}, one["data"])

	b.do("PUT", "/orgs/acme/settings/ai/providers/anthropic", m{"key": claudeKey}).fails(422, "validation_failed")
	require.Empty(t, get()["providers"], "a key that is not accepted is not saved")
	b.do("PUT", "/orgs/acme/settings/ai/providers/other", m{"key": claudeKey}).fails(404, "not_found")
	b.do("PATCH", "/orgs/acme/settings/ai", m{"model": m{"provider": "openai", "id": "gpt-6.2-sol"}}).fails(422, "validation_failed")

	res := b.ok("PUT", "/orgs/acme/settings/ai/providers/anthropic", m{"key": llmtest.Key})
	require.NotContains(t, res.text, llmtest.Key)
	require.Equal(t, m{"provider": "anthropic", "id": "claude-sonnet-5-6"}, res.at("model"))
	require.Equal(t, m{"provider": "anthropic", "id": "claude-haiku-5-5"}, res.at("fastModel"))
	p := res.at("providers").([]any)[0].(m)
	require.Equal(t, true, p["ok"])
	require.Equal(t, llmtest.Key[len(llmtest.Key)-4:], p["key"].(m)["last4"])

	b.do("PATCH", "/orgs/acme/settings/ai", m{"model": m{"provider": "anthropic", "id": "claude-9"}}).fails(422, "validation_failed")
	b.do("PATCH", "/orgs/acme/settings/ai", m{"monthlyUsd": -1}).fails(422, "validation_failed")
	version := fmt.Sprintf("\"%v\"", get()["version"])
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"enabled": true, "model": m{"provider": "anthropic", "id": "claude-opus-5-6"}}, "If-Match", version)
	b.do("PATCH", "/orgs/acme/settings/ai", m{"enabled": false}, "If-Match", version).fails(412, "version_mismatch")
	require.Equal(t, true, b.ok("GET", "/me", nil).at("org", "ai"))

	// A server of one's own.
	res = b.ok("PUT", "/orgs/acme/settings/ai/providers/local", m{"baseUrl": h.llm.URL, "key": llmtest.Key})
	require.Equal(t, "claude-opus-5-6", res.at("model").(m)["id"], "the choice stays")
	b.do("PUT", "/orgs/acme/settings/ai/providers/local", m{"baseUrl": h.llm.URL + "/else"}).fails(422, "validation_failed")
	b.ok("PUT", "/orgs/acme/settings/ai/providers/local", m{"baseUrl": h.llm.URL})
	names := []string{}
	for _, one := range b.ok("GET", "/orgs/acme/settings/ai/models", nil).at("items").([]any) {
		if one.(m)["provider"] == "local" {
			names = append(names, one.(m)["id"].(string))
		}
	}
	require.Equal(t, []string{"qwen3:32b", "llama3.1:8b"}, names, "only those that can chat")
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"model": m{"provider": "local", "id": "qwen3:32b"}, "fastModel": m{"provider": "local", "id": "qwen3:32b"}})
	h.llm.Think(func(q llmtest.Question) llmtest.Answer {
		if strings.Contains(q.System, "You sort questions") {
			return llmtest.Answer{Text: "title: Own\nkind: simple"}
		}
		return llmtest.Answer{Text: "Hello."}
	})
	id, answer := ask(b, "", "Hi")
	require.Equal(t, "done", answer["status"], answer)
	require.Equal(t, "qwen3:32b", answer["model"])
	require.Equal(t, "Own", b.ok("GET", "/orgs/acme/ai/chats/"+id, nil).at("title"))

	require.Equal(t, true, b.ok("POST", "/orgs/acme/settings/ai/providers/anthropic/check", nil).at("providers").([]any)[0].(m)["ok"])
	res = b.ok("DELETE", "/orgs/acme/settings/ai/providers/local", nil)
	require.Nil(t, res.at("model"))
	b.do("POST", "/orgs/acme/ai/messages", m{"text": "x"}).fails(409, "ai_no_model")

	actions := map[string]bool{}
	for _, one := range b.ok("GET", "/orgs/acme/audit?limit=100", nil).at("items").([]any) {
		actions[one.(m)["action"].(string)] = true
	}
	for _, a := range []string{"addLlmKey", "removeLlmKey", "setModel", "setFastModel", "aiChanged"} {
		require.True(t, actions[a], a)
	}
}
