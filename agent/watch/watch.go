// Package watch tells people that the hub is down. The hub sends all other alerts, so nobody would
// hear about its own end: an agent on another machine does it instead.
package watch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// Every is how often the hub is asked.
	Every = 20 * time.Second
	// minFails keeps a machine that has just woken up from taking its sleep for silence of the hub.
	minFails = 3
	// askLimit is how long one question or message may take.
	askLimit = 10 * time.Second
)

// Config is what the owner of the machine has chosen.
type Config struct {
	// After is how long the hub has to be silent.
	After time.Duration
	Lang  string // one of Langs
	// Token of a bot and the chat, both empty without Telegram.
	TelegramToken, TelegramChat string
	Webhook                     string
	// Channels were chosen on the hub.
	Channels []agentproto.WatchChannel
}

// On reports whether there is somebody to tell.
func (c Config) On() bool { return c.TelegramToken != "" || c.Webhook != "" || len(c.Channels) > 0 }

// Event is news about the hub.
type Event struct {
	Kind   string // Down, Up or Test
	Host   string // that has noticed it
	Hub    string // address
	Since  time.Time
	At     time.Time
	Reason string // why there is no answer
}

// Kinds of events.
const (
	Down = "fired"
	Up   = "resolved"
	Test = "test"
)

type channel interface {
	name() string
	send(ctx context.Context, e Event) error
}

// Options are what a watcher works with.
type Options struct {
	Config
	Host, Hub string
	// File keeps what people were told, so that a restart of the agent does not repeat it.
	File string
	// Alive asks the hub and returns nil if it works.
	Alive func(ctx context.Context) error
	Log   *slog.Logger
}

// state is what must survive a restart. Told are the channels that know about the silence and have
// not heard about its end.
type state struct {
	Since time.Time `json:"since"`
	Until time.Time `json:"until,omitzero"`
	Told  []string  `json:"told"`
}

// Watcher asks the hub all the time.
type Watcher struct {
	o        Options
	channels []channel
	state    state
	fails    int
	failed   map[string]string // the last error of a channel, so that the log has it once
}

// New makes a watcher.
func New(o Options) *Watcher {
	w := &Watcher{o: o, channels: channels(o.Config), failed: map[string]string{}}
	raw, err := os.ReadFile(o.File)
	if err == nil {
		err = json.Unmarshal(raw, &w.state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		o.Log.Warn("what was told about the hub is not known", "error", err)
		w.state = state{}
	}
	return w
}

// Run works until ctx is done.
func (w *Watcher) Run(ctx context.Context) error {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		w.look(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

func (w *Watcher) ask(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	return w.o.Alive(ctx)
}

func (w *Watcher) look(ctx context.Context) {
	err := w.ask(ctx)
	if ctx.Err() != nil {
		return // the agent stops, this says nothing about the hub
	}
	now := time.Now()
	if err == nil {
		w.back(ctx, now)
		return
	}
	w.fails++
	if w.state.Since.IsZero() || !w.state.Until.IsZero() { // it may go down again before everybody hears that it was back
		w.state.Since, w.state.Until = now, time.Time{}
	}
	if w.fails < minFails || now.Sub(w.state.Since) < w.o.After || len(w.state.Told) == len(w.channels) {
		return
	}
	// The network of this machine may have come back since the question: then the hub answers too.
	if err = w.ask(ctx); err == nil || ctx.Err() != nil {
		return
	}
	e := Event{Kind: Down, Host: w.o.Host, Hub: w.o.Hub, Since: w.state.Since, At: now, Reason: err.Error()}
	for _, c := range w.channels {
		if !slices.Contains(w.state.Told, c.name()) && w.tell(ctx, c, e) {
			w.state.Told = append(w.state.Told, c.name())
			w.save()
		}
	}
}

// back is called while the hub answers. Only those who know about the silence hear about its end.
func (w *Watcher) back(ctx context.Context, now time.Time) {
	w.fails = 0
	if len(w.state.Told) == 0 {
		w.state = state{}
		return
	}
	if w.state.Until.IsZero() {
		w.state.Until = now
	}
	e := Event{Kind: Up, Host: w.o.Host, Hub: w.o.Hub, Since: w.state.Since, At: w.state.Until}
	var left []string
	for _, c := range w.channels {
		if slices.Contains(w.state.Told, c.name()) && !w.tell(ctx, c, e) {
			left = append(left, c.name())
		}
	}
	if w.state.Told = left; len(left) == 0 {
		w.state = state{}
	}
	w.save()
}

func (w *Watcher) tell(ctx context.Context, c channel, e Event) bool {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	if err := c.send(ctx, e); err != nil {
		if text := err.Error(); w.failed[c.name()] != text {
			w.failed[c.name()] = text
			w.o.Log.Warn("a message about the hub is not delivered, it will be repeated", "channel", c.name(), "error", err)
		}
		return false
	}
	delete(w.failed, c.name())
	w.o.Log.Info("people are told about the hub", "channel", c.name(), "kind", e.Kind)
	return true
}

func (w *Watcher) save() {
	var err error
	if len(w.state.Told) == 0 {
		if err = os.Remove(w.o.File); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	} else {
		var raw []byte
		if raw, err = json.Marshal(w.state); err == nil {
			tmp := w.o.File + ".tmp"
			if err = os.WriteFile(tmp, raw, 0o600); err == nil {
				err = os.Rename(tmp, w.o.File)
			}
		}
	}
	if err != nil {
		w.o.Log.Warn("after a restart people may be told about the hub again", "error", err)
	}
}

// Try sends a test message to every channel.
func Try(ctx context.Context, c Config, host, hub string) error {
	now := time.Now()
	var errs []error
	for _, one := range channels(c) {
		limited, cancel := context.WithTimeout(ctx, askLimit)
		if err := one.send(limited, Event{Kind: Test, Host: host, Hub: hub, Since: now, At: now}); err != nil {
			errs = append(errs, errors.New(one.name()+": "+err.Error()))
		}
		cancel()
	}
	return errors.Join(errs...)
}
