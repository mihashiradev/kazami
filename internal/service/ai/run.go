package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/meter"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	maxSteps   = 12 // requests to the model for one answer
	maxCalls   = 8  // of tools in one turn
	renderEach = 100 * time.Millisecond
	// Models like to say what they are going to do before they call a tool. A text shorter than
	// this waits until it is clear that it is the answer.
	doubtful = 160
	saveTime = 10 * time.Second
)

var (
	errStopped = errors.New("stopped by the person")
	errSlow    = &llm.Error{Msg: apperr.M("ai.slow"), Err: errors.New("the answer took too long")}
)

// run is an answer on its way. It does not depend on the page that has asked.
type run struct {
	who      *core.Identity
	m        *core.Membership
	setup    setup
	chat     string
	title    string // of the chat before the answer
	question string
	period   string
	limits   limits
	started  time.Time

	// Only the goroutine of the answer uses these.
	mask     *masker
	links    linker
	charts   []Chart
	raw      string // the answer as the model writes it
	tokens   llm.Tokens
	usd      float64
	rendered time.Time

	stop context.CancelCauseFunc
	done chan struct{}

	mu       sync.Mutex
	msg      Message
	newTitle string
	changed  chan struct{} // closed with the next change
}

// change updates what pages see.
func (r *run) change(fn func(m *Message)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.msg)
	close(r.changed)
	r.changed = make(chan struct{})
}

// look returns the present state and a channel that is closed when it changes.
func (r *run) look() (m Message, title string, changed <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.msg, r.newTitle, r.changed
}

// render shows the charts and a text as blocks.
func (r *run) render(text string) {
	blocks := []Block{} // never null for the page
	if len(r.charts) > 0 {
		blocks = append(blocks, Block{Type: "charts", Charts: append([]Chart{}, r.charts...)})
	}
	blocks = append(blocks, parse(r.mask.show(text), r.links)...)
	r.rendered = time.Now()
	r.change(func(m *Message) {
		m.Blocks = blocks
		m.Status = statusThinking
		if text != "" {
			m.Status = statusAnswering
		}
	})
}

func (r *run) reason(text string) {
	if text == "" {
		return
	}
	r.change(func(m *Message) { m.Reasoning += r.mask.show(text) })
}

// answer does the whole work and saves the result.
func (s *Service) answer(ctx context.Context, r *run) {
	defer close(r.done)
	defer r.stop(nil)
	err := s.converse(ctx, r)
	status, bad := statusDone, (*apperr.Msg)(nil)
	var known *llm.Error
	switch {
	case err == nil:
	case errors.Is(err, errStopped):
		status = statusStopped
	case errors.As(err, &known):
		status, bad = statusError, &known.Msg
		s.Log.InfoContext(ctx, "an answer of Kazami AI failed", "org", r.m.Org.Slug, "model", r.setup.main.Model, "error", err)
	case ctx.Err() != nil: // the hub stops
		status, bad = statusError, core.Ptr(apperr.M("ai.interrupted"))
	default:
		status, bad = statusError, core.Ptr(apperr.M("ai.failed"))
		s.Log.ErrorContext(ctx, "an answer of Kazami AI failed", "org", r.m.Org.Slug, "error", err)
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTime)
	defer cancel()
	now := s.Now()
	m, _, _ := r.look()
	row := db.FinishAIMessageParams{
		ID: m.ID, Status: status, Text: r.mask.show(r.raw), Reasoning: m.Reasoning, Model: m.Model, FinishedAt: core.Ptr(now.UnixMilli()),
		Steps: encode(m.Steps, "[]"), Blocks: encode(m.Blocks, "[]"), Usage: encode(usage{r.tokens, r.usd}, "{}"),
	}
	if bad != nil {
		row.Error = problem(*bad)
	}
	if err := s.Store.Tx(save, func(q *db.Queries) error { return q.FinishAIMessage(save, row) }); err != nil {
		s.Log.ErrorContext(save, "cannot save an answer of Kazami AI", "org", r.m.Org.Slug, "error", err)
	}
	r.change(func(m *Message) { m.Status, m.Problem, m.FinishedAt = status, bad, core.Ptr(now.UTC()) })
	s.mu.Lock()
	delete(s.runs, m.ID)
	s.mu.Unlock()
}

type usage struct {
	llm.Tokens
	USD float64 `json:"usd"`
}

func encode(v any, empty string) string {
	raw, err := json.Marshal(v)
	if err != nil || string(raw) == "null" {
		return empty
	}
	return string(raw)
}

// converse talks to the model until there is an answer.
func (s *Service) converse(ctx context.Context, r *run) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	ctx, cancel := context.WithTimeoutCause(ctx, r.limits.hard, errSlow)
	defer cancel()
	fleet, err := s.o.Hosts.List(ctx, r.m)
	if err != nil {
		var no *apperr.Error
		if !errors.As(err, &no) {
			return cause(ctx, err)
		}
		fleet = []hosts.Host{} // the person may not see hosts
	}
	set := r.setup.settings
	r.mask = newMasker(set.MaskSecrets, !set.SendIps, fleet)
	chat, err := s.stored(ctx, r.chat)
	if err != nil {
		return cause(ctx, err)
	}
	chat = chat[:max(0, len(chat)-2)] // the last two are this question and this answer
	messages, before := r.old(chat)
	messages = append(messages, llm.Message{Text: s.ask(ctx, r, fleet, before)})

	use := r.setup.main
	if fast := r.setup.fast; fast.Provider != use.Provider || fast.Model != use.Model {
		title, simple, err := s.sort(ctx, r, fast.Open(s.Net))
		if err != nil && ctx.Err() == nil {
			s.Log.InfoContext(ctx, "the fast model of Kazami AI did not answer", "org", r.m.Org.Slug, "model", fast.Model, "error", err)
		}
		if err == nil && simple {
			use = fast
		}
		if len(chat) == 0 {
			s.retitle(ctx, r, title)
		}
	} else if len(chat) == 0 {
		// The title must not hold the answer up.
		named := make(chan struct{})
		go func() {
			defer close(named)
			if title, _, err := s.sort(ctx, r, fast.Open(s.Net)); err == nil {
				s.retitle(ctx, r, title)
			}
		}()
		defer func() { <-named }()
	}
	r.change(func(m *Message) { m.Model = use.Model })
	return s.loop(ctx, r, use, messages)
}

func (s *Service) loop(ctx context.Context, r *run, use llm.Access, messages []llm.Message) error {
	p := use.Open(s.Net)
	req := llm.Request{System: instructions, Tools: toolsFor(r.setup.settings.SendLogs, s.Traces.On(), s.Checks.On(), s.Clusters.On()), Messages: messages, MaxTokens: r.limits.tokens}
	for step := 1; ; step++ {
		if step > 1 && (step >= maxSteps || time.Since(r.started) > r.limits.soft) {
			req.Final = true
			last := &req.Messages[len(req.Messages)-1]
			last.Text = "There is no more time for tools. Answer now with what you have found, and say what is left to check."
		}
		turn, err := s.turn(ctx, r, p, req)
		if err != nil {
			s.noteFailure(ctx, r, use, err)
			return cause(ctx, err)
		}
		switch {
		case turn.Stop == llm.StopRefusal:
			return &llm.Error{Msg: apperr.M("ai.refused"), Err: errors.New("the model declined to answer")}
		case turn.Stop == llm.StopLength:
			return &llm.Error{Msg: apperr.M("ai.tooLong"), Err: errors.New("the answer did not fit")}
		case len(turn.Calls) == 0 || req.Final:
			if strings.TrimSpace(turn.Text) == "" {
				return &llm.Error{Msg: apperr.M("ai.empty"), Err: errors.New("the model said nothing")}
			}
			return nil
		}
		results := make([]llm.Result, 0, len(turn.Calls))
		for i, call := range turn.Calls {
			if i >= maxCalls {
				results = append(results, llm.Result{ID: call.ID, Name: call.Name, Text: "too many calls at once, repeat this one if it is still needed", Error: true})
				continue
			}
			results = append(results, s.use(ctx, r, call))
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
		}
		req.Messages = append(req.Messages, llm.Message{Turn: turn}, llm.Message{Results: results})
	}
}

// turn makes one request to the model and shows what comes.
func (s *Service) turn(ctx context.Context, r *run, p llm.Provider, req llm.Request) (*llm.Turn, error) {
	var text strings.Builder
	defer func() { r.raw = text.String() }()
	for e, err := range p.Stream(ctx, req) {
		if err != nil {
			if text.Len() > 0 {
				r.render(text.String())
			}
			return nil, err
		}
		switch e.Kind {
		case llm.Reasoning:
			r.reason(e.Text)
		case llm.Text:
			text.WriteString(e.Text)
			if (req.Final || text.Len() > doubtful) && time.Since(r.rendered) > renderEach {
				r.render(text.String())
			}
		case llm.End:
			r.tokens.Add(e.Tokens)
			for kind, n := range map[string]int64{"input": e.Tokens.Input, "cached": e.Tokens.Cached, "write": e.Tokens.Write, "output": e.Tokens.Output} {
				meter.Tokens(r.setup.main.Provider, kind, n)
			}
			r.usd += e.USD
			if err := s.spend(context.WithoutCancel(ctx), r, e.USD); err != nil {
				return nil, err
			}
			if e.Turn.Stop == llm.StopCalls && !req.Final {
				said := strings.TrimSpace(text.String())
				text.Reset()
				r.render("")
				if said != "" {
					said += "\n\n"
				}
				r.reason(said)
				return e.Turn, nil
			}
			r.render(text.String())
			return e.Turn, nil
		}
	}
	return nil, context.Cause(ctx)
}

// cause prefers the reason why the work was stopped to its consequences.
func cause(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// noteFailure shows in the settings that the key does not work any more.
func (s *Service) noteFailure(ctx context.Context, r *run, use llm.Access, err error) {
	var bad *llm.Error
	if !errors.As(err, &bad) || bad.Msg.Key != "llm.fail.key" && bad.Msg.Key != "llm.fail.credits" {
		return
	}
	p, err := s.Store.Read().GetAIProvider(ctx, db.GetAIProviderParams{OrgID: r.m.Org.ID, Provider: use.Provider})
	if err == nil {
		err = s.setCheck(ctx, p, &bad.Msg)
	}
	if err != nil {
		s.Log.WarnContext(ctx, "cannot save the state of a model provider", "org", r.m.Org.Slug, "error", err)
	}
}

func (s *Service) retitle(ctx context.Context, r *run, title string) {
	if title == "" {
		return
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetAIChatTitle(ctx, db.SetAIChatTitleParams{Title: title, ID: r.chat, Old: r.title})
	}); err != nil {
		s.Log.WarnContext(ctx, "cannot save the title of a chat", "org", r.m.Org.Slug, "error", err)
		return
	}
	r.mu.Lock()
	r.newTitle = title
	r.mu.Unlock()
	r.change(func(*Message) {})
}
