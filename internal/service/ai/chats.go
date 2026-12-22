package ai

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	roleUser      = "user"
	roleAssistant = "assistant"

	statusRunning   = "running" // only in the database
	statusThinking  = "thinking"
	statusAnswering = "answering"
	statusDone      = "done"
	statusStopped   = "stopped"
	statusError     = "error"

	maxChats    = 200
	maxQuestion = 4000
	maxRuns     = 3 // answers of one person at a time
	maxTitle    = 60
)

// Chat is a conversation of one person.
type Chat struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" description:"When the last question was asked"`
}

// Message is a question or an answer.
type Message struct {
	ID         string     `json:"id"`
	Role       string     `json:"role" enum:"user,assistant"`
	Status     string     `json:"status" enum:"thinking,answering,done,stopped,error"`
	Text       string     `json:"text" description:"Of a question"`
	Reasoning  string     `json:"reasoning"`
	Steps      []Step     `json:"steps"`
	Blocks     []Block    `json:"blocks"`
	Model      string     `json:"model"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Error      string     `json:"error,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

// Thread is a chat with its messages, the old ones first.
type Thread struct {
	Chat
	Messages []Message `json:"messages"`
}

type stored = db.AiMessage

func chatOf(c db.AiChat) Chat {
	return Chat{ID: c.ID, Title: c.Title, CreatedAt: core.Millis(c.CreatedAt), UpdatedAt: core.Millis(c.UpdatedAt)}
}

func messageOf(r stored) (Message, error) {
	m := Message{
		ID: r.ID, Role: r.Role, Status: r.Status, Reasoning: r.Reasoning, Model: r.Model, CreatedAt: core.Millis(r.CreatedAt),
		FinishedAt: core.MillisPtr(r.FinishedAt), Problem: problemOf(r.Error), Steps: []Step{}, Blocks: []Block{},
	}
	if r.Role == roleUser {
		m.Text = r.Text
	}
	if r.Status == statusRunning {
		m.Status = statusThinking
	}
	if err := json.Unmarshal([]byte(r.Steps), &m.Steps); err != nil {
		return m, err
	}
	return m, json.Unmarshal([]byte(r.Blocks), &m.Blocks)
}

func (s *Service) stored(ctx context.Context, chat string) ([]stored, error) {
	return s.Store.Read().ListAIMessages(ctx, chat)
}

// Chats lists the chats of a person, the newest first.
func (s *Service) Chats(ctx context.Context, who *core.Identity, m *core.Membership) ([]Chat, error) {
	rows, err := s.Store.Read().ListAIChats(ctx, db.ListAIChatsParams{OrgID: m.Org.ID, UserID: who.User.ID, Limit: maxChats})
	if err != nil {
		return nil, err
	}
	out := make([]Chat, 0, len(rows))
	for _, r := range rows {
		out = append(out, chatOf(r))
	}
	return out, nil
}

func (s *Service) chat(ctx context.Context, who *core.Identity, m *core.Membership, chat string) (db.AiChat, error) {
	row, err := s.Store.Read().GetAIChat(ctx, db.GetAIChatParams{ID: chat, OrgID: m.Org.ID, UserID: who.User.ID})
	if meta.NotFound(err) {
		return row, apperr.NotFound()
	}
	return row, err
}

// Read returns a chat. An answer that is still on its way is in its present state.
func (s *Service) Read(ctx context.Context, who *core.Identity, m *core.Membership, chat string) (Thread, error) {
	row, err := s.chat(ctx, who, m, chat)
	if err != nil {
		return Thread{}, err
	}
	out := Thread{Chat: chatOf(row), Messages: []Message{}}
	running := map[string]*run{}
	s.mu.Lock()
	for id, r := range s.runs {
		if r.chat == chat {
			running[id] = r
		}
	}
	s.mu.Unlock()
	rows, err := s.stored(ctx, chat)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		one, err := messageOf(r)
		if err != nil {
			return out, err
		}
		if live := running[r.ID]; live != nil && r.Status == statusRunning {
			one, _, _ = live.look()
		}
		out.Messages = append(out.Messages, one)
	}
	return out, nil
}

// Rename gives a chat another title.
func (s *Service) Rename(ctx context.Context, who *core.Identity, m *core.Membership, chat, title string) error {
	title = clipTitle(title)
	if title == "" {
		return apperr.Field("title", "err.required")
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.RenameAIChat(ctx, db.RenameAIChatParams{Title: title, ID: chat, OrgID: m.Org.ID, UserID: who.User.ID})
		if err == nil && n == 0 {
			return apperr.NotFound()
		}
		return err
	})
}

// Delete removes a chat for good.
func (s *Service) Delete(ctx context.Context, who *core.Identity, m *core.Membership, chat string) error {
	if _, err := s.chat(ctx, who, m, chat); err != nil {
		return err
	}
	if err := s.halt(ctx, func(r *run) bool { return r.chat == chat }); err != nil {
		return err
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		_, err := q.DeleteAIChat(ctx, db.DeleteAIChatParams{ID: chat, OrgID: m.Org.ID, UserID: who.User.ID})
		return err
	})
}

// halt stops answers and waits until they are saved.
func (s *Service) halt(ctx context.Context, which func(r *run) bool) error {
	var list []*run
	s.mu.Lock()
	for _, r := range s.runs {
		if which(r) {
			list = append(list, r)
		}
	}
	s.mu.Unlock()
	for _, r := range list {
		r.stop(errStopped)
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Stop ends an answer. What is already written stays.
func (s *Service) Stop(ctx context.Context, who *core.Identity, m *core.Membership, chat string) error {
	if _, err := s.chat(ctx, who, m, chat); err != nil {
		return err
	}
	return s.halt(ctx, func(r *run) bool { return r.chat == chat })
}

// Question is what a person asks.
type Question struct {
	Chat   string `json:"chat,omitempty" description:"Empty for a new chat"`
	Text   string `json:"text" maxLength:"4000" description:"@name mentions a host, a container or a service"`
	Period string `json:"period,omitempty" enum:",1h,6h,24h,7d" description:"What time to look at"`
}

// Asked is a question that is being answered.
type Asked struct {
	Chat     Chat    `json:"chat"`
	Question Message `json:"question"`
	Answer   Message `json:"answer"`
}

// clipTitle makes one short line of a text.
func clipTitle(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if utf8.RuneCountInString(text) <= maxTitle {
		return text
	}
	cut := string([]rune(text)[:maxTitle-1])
	if i := strings.LastIndexByte(cut, ' '); i > maxTitle/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// Ask takes a question and begins to answer it in the background. An answer in the same chat that
// is still on its way is stopped.
func (s *Service) Ask(ctx context.Context, who *core.Identity, m *core.Membership, in Question) (out Asked, err error) {
	in.Text = strings.TrimSpace(in.Text)
	switch n := utf8.RuneCountInString(in.Text); {
	case n == 0:
		return out, apperr.Field("text", "err.required")
	case n > maxQuestion:
		return out, apperr.Field("text", "err.long", "n", maxQuestion)
	}
	set, err := s.setupOf(ctx, m.Org.ID)
	if err != nil {
		return out, err
	}
	now := s.Now()
	ms := now.UnixMilli()
	chat := db.AiChat{ID: id.New(), OrgID: m.Org.ID, UserID: who.User.ID, Title: clipTitle(in.Text), CreatedAt: ms}
	isNew := in.Chat == ""
	if !isNew {
		if chat, err = s.chat(ctx, who, m, in.Chat); err != nil {
			return out, err
		}
		if err := s.halt(ctx, func(r *run) bool { return r.chat == chat.ID }); err != nil {
			return out, err
		}
	}
	chat.UpdatedAt = ms
	question := Message{ID: id.New(), Role: roleUser, Status: statusDone, Text: in.Text, CreatedAt: core.Millis(ms), FinishedAt: core.Ptr(core.Millis(ms)), Steps: []Step{}, Blocks: []Block{}}
	answer := Message{ID: id.New(), Role: roleAssistant, Status: statusThinking, Model: set.main.Model, CreatedAt: core.Millis(ms), Steps: []Step{}, Blocks: []Block{}}
	r := &run{
		who: who, m: m, setup: set, chat: chat.ID, title: chat.Title, question: in.Text, period: in.Period, limits: limitsOf(set.main.Provider), started: time.Now(),
		links: linker{now: now, loc: zone(m)}, mask: newMasker(true, false, nil), stop: func(error) {}, done: make(chan struct{}), msg: answer, changed: make(chan struct{}),
	}
	var live context.Context
	live, r.stop = context.WithCancelCause(context.Background())

	// The place is taken before the money is counted: two questions at once must not get around
	// the limit.
	s.mu.Lock()
	n, twice := 0, false
	for _, other := range s.runs {
		if other.who.User.ID == who.User.ID {
			n++
		}
		twice = twice || other.chat == chat.ID
	}
	if n >= maxRuns || twice {
		s.mu.Unlock()
		return out, apperr.New(409, "ai_busy", "ai.busy", "n", maxRuns)
	}
	s.runs[answer.ID] = r
	s.mu.Unlock()
	drop := func() {
		s.mu.Lock()
		delete(s.runs, answer.ID)
		s.mu.Unlock()
		close(r.done)
	}

	if err := s.take(ctx, who, m, set.settings); err != nil {
		drop()
		return out, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if isNew {
			if err := q.CreateAIChat(ctx, db.CreateAIChatParams(chat)); err != nil {
				return err
			}
		} else if err := q.TouchAIChat(ctx, db.TouchAIChatParams{UpdatedAt: ms, ID: chat.ID}); err != nil {
			return err
		}
		if err := q.AddAIMessage(ctx, db.AddAIMessageParams{ID: question.ID, ChatID: chat.ID, Role: roleUser, Status: statusDone, Text: in.Text, CreatedAt: ms, FinishedAt: &ms}); err != nil {
			return err
		}
		return q.AddAIMessage(ctx, db.AddAIMessageParams{ID: answer.ID, ChatID: chat.ID, Role: roleAssistant, Status: statusRunning, Model: answer.Model, CreatedAt: ms})
	})
	if err != nil {
		drop()
		return out, err
	}
	s.Go("answer", func(hub context.Context) error {
		defer context.AfterFunc(hub, func() { r.stop(context.Canceled) })()
		s.answer(live, r)
		return nil
	})
	return Asked{Chat: chatOf(chat), Question: question, Answer: answer}, nil
}

// Update is what has changed in an answer since the previous update.
type Update struct {
	First     bool          `json:"first,omitempty" description:"It holds everything so far: whatever the page had is out of date"`
	Status    string        `json:"status" enum:"thinking,answering,done,stopped,error"`
	Title     string        `json:"title,omitempty" description:"New title of the chat"`
	Model     string        `json:"model"`
	Reasoning string        `json:"reasoning,omitempty" description:"To add at the end"`
	Steps     []Step        `json:"steps,omitempty" description:"To add at the end"`
	Blocks    []BlockUpdate `json:"blocks,omitempty"`
	Total     int           `json:"total" description:"How many blocks there are now, the rest has to go"`
	Error     string        `json:"error,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

// BlockUpdate is a new or changed block.
type BlockUpdate struct {
	Index int   `json:"index"`
	Block Block `json:"block"`
}

// Watch sends the state of an answer and then its changes until it is ready. send returns false
// when nobody listens any more.
func (s *Service) Watch(ctx context.Context, who *core.Identity, m *core.Membership, chat, message string, every time.Duration, alive func() bool, send func(Update) bool) error {
	thread, err := s.Read(ctx, who, m, chat)
	if err != nil {
		return err
	}
	var last *Message
	for i := range thread.Messages {
		if thread.Messages[i].ID == message && thread.Messages[i].Role == roleAssistant {
			last = &thread.Messages[i]
		}
	}
	if last == nil {
		return apperr.NotFound()
	}
	s.mu.Lock()
	r := s.runs[message]
	s.mu.Unlock()
	if r == nil { // it is ready, perhaps since a moment
		if thread, err = s.Read(ctx, who, m, chat); err != nil {
			return err
		}
		for _, one := range thread.Messages {
			if one.ID == message {
				var seen view
				u := seen.diff(one, "")
				u.First = true
				send(u)
			}
		}
		return nil
	}
	ping := time.NewTicker(every)
	defer ping.Stop()
	var seen view
	for first := true; ; first = false {
		msg, title, changed := r.look()
		u := seen.diff(msg, title)
		u.First = first
		if !send(u) || final(msg.Status) {
			return nil
		}
		for waiting := true; waiting; {
			select {
			case <-changed:
				waiting = false
			case <-ping.C:
				if !alive() {
					return nil
				}
			case <-ctx.Done():
				return nil
			}
		}
		// Models speak in very small pieces.
		select {
		case <-time.After(renderEach / 2):
		case <-ctx.Done():
			return nil
		}
	}
}

func final(status string) bool {
	return status == statusDone || status == statusStopped || status == statusError
}

// view is what a page has already got.
type view struct {
	reasoning, steps int
	blocks           []string
	title            string
}

func (v *view) diff(m Message, title string) Update {
	u := Update{Status: m.Status, Model: m.Model, Problem: m.Problem, Reasoning: m.Reasoning[v.reasoning:], Steps: m.Steps[v.steps:], Total: len(m.Blocks)}
	v.reasoning, v.steps = len(m.Reasoning), len(m.Steps)
	if title != v.title {
		u.Title, v.title = title, title
	}
	now := make([]string, len(m.Blocks))
	for i, b := range m.Blocks {
		now[i] = encode(b, "")
		if i >= len(v.blocks) || v.blocks[i] != now[i] {
			u.Blocks = append(u.Blocks, BlockUpdate{i, b})
		}
	}
	v.blocks = now
	return u
}
