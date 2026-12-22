// Package notify decides who learns about alerts and delivers the messages: channels, routes,
// the queue and personal notifications.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/meter"
	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	planEvery  = 5 * time.Second
	queueEvery = time.Second
	history    = 30 * 24 * time.Hour
	cleanEvery = time.Hour

	atOnce        = 16 // deliveries
	personalWait  = 30 * time.Second
	testsPerHour  = 60
	statusQueued  = "queued"
	statusOK      = "ok"
	statusError   = "error"
	statusSkipped = "skipped"

	personal    = "user:"
	wayEmail    = ":email"
	wayTelegram = ":telegram"
	wayPush     = ":push:" // and the id of the device

	// RuleChannel is the rule of the hub about channels that do not deliver. Its label names the
	// channel, which does not get the news about itself.
	RuleChannel = send.BuiltIn + "channel"
	// LabelOfChannelID is that label.
	LabelOfChannelID = "channel_id"
)

// Pauses between attempts. After the last one the delivery fails.
var pauses = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// Service delivers messages.
type Service struct {
	*core.Core
	// Sender is replaced in tests.
	Sender send.Sender

	bus   *live.Bus
	tests *limiter.Limiter
	wake  chan struct{}

	mu    sync.Mutex
	orgs  map[string]*orgState
	busy  map[string]bool // targets that a message is being sent to
	speed map[string]*rate.Limiter
	links map[string]*link // by code
	polls map[string]bool  // bots that are being listened to
}

// orgState holds the alerts of an organization that are on now.
type orgState struct {
	mu     sync.Mutex
	known  bool // false until the first evaluation after the start of the hub
	alerts []alerting.Alert
}

// New makes the service.
func New(c *core.Core, bus *live.Bus) *Service {
	return &Service{
		Core: c, Sender: send.NewSender(c.Net), bus: bus, tests: limiter.New(testsPerHour, time.Hour, c.Now), wake: make(chan struct{}, 1),
		orgs: map[string]*orgState{}, busy: map[string]bool{}, speed: map[string]*rate.Limiter{}, links: map[string]*link{}, polls: map[string]bool{},
	}
}

func (s *Service) org(id string) *orgState {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.orgs[id]
	if o == nil {
		o = &orgState{}
		s.orgs[id] = o
	}
	return o
}

// Update takes the firing alerts of an organization and queues the messages that are due.
func (s *Service) Update(ctx context.Context, org string, alerts []alerting.Alert) error {
	o := s.org(org)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.known, o.alerts = true, alerts
	return s.plan(ctx, org, o, nil)
}

// Forget drops the alerts of rules that were deleted or turned off. Nobody is told that they are
// over: the trouble may still be there.
func (s *Service) Forget(ctx context.Context, org string, rules ...string) error {
	o := s.org(org)
	o.mu.Lock()
	defer o.mu.Unlock()
	gone := func(rule string) bool { return slices.Contains(rules, rule) }
	o.alerts = slices.DeleteFunc(slices.Clone(o.alerts), func(a alerting.Alert) bool { return gone(a.Rule) })
	if !o.known {
		return nil
	}
	return s.plan(ctx, org, o, gone)
}

// RunPlans looks for messages that have become due until ctx is done.
func (s *Service) RunPlans(ctx context.Context) error {
	tick := time.NewTicker(planEvery)
	defer tick.Stop()
	var cleaned time.Time
	for {
		s.PlanAll(ctx)
		if now := s.Now(); now.Sub(cleaned) >= cleanEvery {
			cleaned = now
			if err := s.Store.Tx(ctx, func(q *db.Queries) error { return q.DeleteOldDeliveries(ctx, now.Add(-history).UnixMilli()) }); err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "old deliveries are not deleted", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// PlanAll looks at all organizations once.
func (s *Service) PlanAll(ctx context.Context) {
	s.mu.Lock()
	ids := make([]string, 0, len(s.orgs))
	for id := range s.orgs {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		o := s.org(id)
		o.mu.Lock()
		var err error
		if o.known {
			err = s.plan(ctx, id, o, nil)
		}
		o.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "messages about alerts are not planned", "org_id", id, "error", err)
		}
	}
}

// Silenced returns a check for the silences that work now.
func Silenced(ctx context.Context, q *db.Queries, org string, now time.Time) (func(map[string]string) string, error) {
	rows, err := q.ListActiveSilences(ctx, db.ListActiveSilencesParams{OrgID: org, Now: now.UnixMilli()})
	if err != nil {
		return nil, err
	}
	type one struct {
		id string
		ms alerting.Matchers
	}
	list := make([]one, 0, len(rows))
	for _, r := range rows {
		var ms alerting.Matchers
		if err := json.Unmarshal([]byte(r.Matchers), &ms); err != nil {
			return nil, err
		}
		list = append(list, one{r.ID, ms})
	}
	return func(labels map[string]string) string {
		for _, s := range list {
			if s.ms.Match(labels) {
				return s.id
			}
		}
		return ""
	}, nil
}

// plan runs under the lock of the organization. gone names rules to forget.
func (s *Service) plan(ctx context.Context, org string, o *orgState, gone func(string) bool) error {
	q, now := s.Store.Read(), s.Now()
	raw, err := q.GetNotifyState(ctx, org)
	if err != nil && !meta.NotFound(err) {
		return err
	}
	if raw == "" && len(o.alerts) == 0 {
		return nil
	}
	state := alerting.NewState()
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), state); err != nil {
			return err
		}
	}
	if gone != nil {
		state.Forget(gone)
	}
	silenced, err := Silenced(ctx, q, org, now)
	if err != nil {
		return err
	}
	rows, err := q.ListRoutes(ctx, org)
	if err != nil {
		return err
	}
	routes, err := routesOf(rows)
	if err != nil {
		return err
	}
	targets := map[string]alerting.Target{}
	channels, err := q.ListChannels(ctx, org)
	if err != nil {
		return err
	}
	for _, c := range channels {
		targets[c.ID] = alerting.Target{Off: !c.Enabled, SkipResolved: !c.SendResolved, Not: func(a alerting.Alert) bool {
			return a.Rule == RuleChannel && a.Labels[LabelOfChannelID] == c.ID
		}}
	}
	people, err := s.people(ctx, q, org, now, targets)
	if err != nil {
		return err
	}
	due := state.Plan(now, o.alerts, append(routes, people...), targets, func(l map[string]string) bool { return silenced(l) != "" })
	next, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if len(due) == 0 && string(next) == raw {
		return nil
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		for _, d := range due {
			alerts, err := json.Marshal(d.Alerts)
			if err != nil {
				return err
			}
			status := statusQueued
			if d.Reason != "" {
				status = d.Reason
			}
			if err := q.AddDelivery(ctx, db.AddDeliveryParams{
				ID: id.New(), OrgID: org, At: now.UnixMilli(), Kind: d.Kind, Target: d.Target, RouteID: d.Route, Alerts: string(alerts), Status: status, NextAt: now.UnixMilli(),
			}); err != nil {
				return err
			}
		}
		return q.SetNotifyState(ctx, db.SetNotifyStateParams{OrgID: org, State: string(next)})
	}); err != nil {
		return err
	}
	if len(due) > 0 {
		s.wakeUp()
		s.changed(org)
	}
	return nil
}

func (s *Service) wakeUp() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) changed(org string) { s.bus.Publish(org, live.Event{Topic: live.Notifications}) }

// settings are the personal ones, see account.Notify.
type settings struct {
	Email     bool   `json:"email"`
	Telegram  bool   `json:"telegram"`
	OnlyMine  bool   `json:"onlyMine"`
	Quiet     bool   `json:"quiet"`
	QuietFrom string `json:"quietFrom"`
	QuietTo   string `json:"quietTo"`
}

// people adds a route and targets for everybody who wants personal messages.
func (s *Service) people(ctx context.Context, q *db.Queries, org string, now time.Time, targets map[string]alerting.Target) ([]alerting.Route, error) {
	rows, err := q.ListPeopleToNotify(ctx, org)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	members, err := q.ListProjectMembers(ctx, org)
	if err != nil {
		return nil, err
	}
	devices, err := q.ListPushDevicesOfOrg(ctx, org)
	if err != nil {
		return nil, err
	}
	_, mail, err := s.MailServer(ctx, org)
	if err != nil {
		return nil, err
	}
	var out []alerting.Route
	for _, r := range rows {
		want := settings{OnlyMine: true} // those who have only turned a device on
		if r.Notify != nil {
			if err := json.Unmarshal([]byte(*r.Notify), &want); err != nil {
				return nil, err
			}
		}
		route := alerting.Route{ID: personal + r.User.ID, Personal: true, GroupBy: []string{alerting.LabelName, alerting.LabelProject}, Wait: personalWait}
		if want.Email && mail {
			route.Targets = append(route.Targets, route.ID+wayEmail)
		}
		if want.Telegram && r.ChatID != nil {
			route.Targets = append(route.Targets, route.ID+wayTelegram)
		}
		for _, d := range devices {
			if d.UserID == r.User.ID {
				route.Targets = append(route.Targets, route.ID+wayPush+d.ID)
			}
		}
		if len(route.Targets) == 0 {
			continue
		}
		perms, err := core.RolePerms(r.Role)
		if err != nil {
			return nil, err
		}
		projects := map[string]string{}
		for _, m := range members {
			if m.ProjectMember.UserID == r.User.ID {
				projects[m.ProjectMember.ProjectID] = m.ProjectMember.Role
			}
		}
		quiet, err := s.quiet(ctx, q, org, r.User.ID, want, now)
		if err != nil {
			return nil, err
		}
		t := alerting.Target{
			Not: func(a alerting.Alert) bool {
				role, mine := projects[a.Project]
				if want.OnlyMine && !mine {
					return true
				}
				allowed := perms.With(authz.ProjectRole(role))
				return !allowed.Allow(authz.Alerts, authz.Read) || a.Line != nil && !allowed.Allow(authz.Telemetry, authz.Read)
			},
			Wait: func(a alerting.Alert) bool { return quiet && a.Severity != alerting.Critical },
		}
		for _, name := range route.Targets {
			targets[name] = t
		}
		out = append(out, route)
	}
	return out, nil
}

// quiet reports whether a person has quiet hours now, by their own clock.
func (s *Service) quiet(ctx context.Context, q *db.Queries, org, user string, want settings, now time.Time) (bool, error) {
	if !want.Quiet {
		return false, nil
	}
	zone := ""
	raw, err := q.GetUserPref(ctx, db.GetUserPrefParams{UserID: user, Key: "timezone"})
	if err != nil && !meta.NotFound(err) {
		return false, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &zone) // checked when it was saved
	}
	if zone == "" || zone == "org" {
		o, err := q.GetOrg(ctx, org)
		if err != nil {
			return false, err
		}
		zone = o.Timezone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return within(now.In(loc).Format("15:04"), want.QuietFrom, want.QuietTo), nil
}

// within reports whether a time of the day is in a period, which may go over midnight.
func within(at, from, to string) bool {
	if from <= to {
		return at >= from && at < to
	}
	return at >= from || at < to
}

// ——— Queue ———

// RunQueue sends queued messages until ctx is done.
func (s *Service) RunQueue(ctx context.Context) error {
	tick := time.NewTicker(queueEvery)
	defer tick.Stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		if err := s.SendDue(ctx, &wg); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "messages are not sent", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case <-s.wake:
		}
	}
}

// SendDue starts to send what is due. Messages to one target go one after another in their order:
// "resolved" must not come before "firing".
func (s *Service) SendDue(ctx context.Context, wg *sync.WaitGroup) error {
	rows, err := s.Store.Read().ListQueue(ctx)
	if err != nil {
		return err
	}
	now := s.Now()
	seen := map[string]bool{}
	for _, r := range rows {
		key := r.OrgID + "/" + r.Target
		if seen[key] {
			continue
		}
		seen[key] = true
		if r.NextAt > now.UnixMilli() || !s.take(key, r.Target, now) {
			continue
		}
		wg.Go(func() {
			// A message that is on its way is finished even if the hub stops: otherwise it would come twice.
			err := s.deliver(context.WithoutCancel(ctx), r)
			s.mu.Lock()
			delete(s.busy, key)
			s.mu.Unlock()
			if err != nil {
				s.Log.ErrorContext(ctx, "the result of a delivery is not saved", "error", err)
				return
			}
			s.wakeUp()
		})
	}
	return nil
}

// take marks a target as busy. Services limit how often one chat gets messages.
func (s *Service) take(key, target string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[key] || len(s.busy) >= atOnce {
		return false
	}
	l := s.speed[key]
	if l == nil {
		l = rate.NewLimiter(1, 1)
		if len(s.speed) > 10_000 {
			clear(s.speed)
		}
		s.speed[key] = l
	}
	if !strings.HasSuffix(target, wayEmail) && !l.AllowN(now, 1) {
		return false
	}
	s.busy[key] = true
	return true
}

var errGone = errors.New("the channel does not exist any more")

// address finds where a message goes.
func (s *Service) address(ctx context.Context, org, target string) (c send.Channel, err error) {
	q := s.Store.Read()
	name, ok := strings.CutPrefix(target, personal)
	if !ok {
		row, err := q.GetChannel(ctx, db.GetChannelParams{OrgID: org, ID: target})
		if meta.NotFound(err) || err == nil && !row.Enabled {
			return c, errGone
		}
		if err != nil {
			return c, err
		}
		return s.channelOf(row)
	}
	user, way, _ := strings.Cut(name, ":")
	people, err := q.ListPeopleToNotify(ctx, org)
	if err != nil {
		return c, err
	}
	i := slices.IndexFunc(people, func(p db.ListPeopleToNotifyRow) bool { return p.User.ID == user })
	if i < 0 {
		return c, errGone
	}
	p := people[i]
	if ":"+way == wayEmail {
		return send.Channel{Type: send.Email, Config: send.Config{To: p.User.Email}, Lang: i18n.Lang(p.User.Lang)}, nil
	}
	if device, ok := strings.CutPrefix(":"+way, wayPush); ok {
		return s.deviceOf(ctx, user, device, i18n.Lang(p.User.Lang))
	}
	if p.ChatID == nil || p.ChannelID == nil {
		return c, errGone
	}
	row, err := q.GetChannel(ctx, db.GetChannelParams{OrgID: org, ID: *p.ChannelID})
	if meta.NotFound(err) {
		return c, errGone
	}
	if err != nil {
		return c, err
	}
	if c, err = s.channelOf(row); err != nil {
		return c, err
	}
	c.Config.Chat, c.Lang = chatText(*p.ChatID), i18n.Lang(p.User.Lang)
	return c, nil
}

func (s *Service) post(ctx context.Context, org, kind string) (send.Post, error) {
	if kind != send.Email {
		return nil, nil //nolint:nilnil // mail is not needed
	}
	server, on, err := s.MailServer(ctx, org)
	if err != nil || !on {
		return nil, err
	}
	return &server, nil
}

func (s *Service) deliver(ctx context.Context, r db.Delivery) error {
	set := db.SetDeliveryResultParams{ID: r.ID, Attempts: r.Attempts + 1, NextAt: r.NextAt}
	c, err := s.address(ctx, r.OrgID, r.Target)
	if errors.Is(err, errGone) {
		set.Status, set.Attempts = statusSkipped, r.Attempts
		return s.Store.Tx(ctx, func(q *db.Queries) error { return q.SetDeliveryResult(ctx, set) })
	}
	started := time.Now()
	if err == nil {
		err = s.sendTo(ctx, c, r)
		meter.Delivery(c.Type, err == nil)
	}
	set.LatencyMs = time.Since(started).Milliseconds()
	now := s.Now()
	set.Status, set.Error = statusOK, ""
	_, device, push := strings.Cut(r.Target, wayPush)
	if err != nil {
		var e *send.Error
		if !errors.As(err, &e) {
			s.Log.ErrorContext(ctx, "message is not sent", "error", err)
			e = &send.Error{Text: "internal error"}
		}
		if push && e.Gone {
			// The person has forbidden the messages or removed the site from the phone.
			set.Status = statusSkipped
			return s.Store.Tx(ctx, func(q *db.Queries) error {
				return errors.Join(q.SetDeliveryResult(ctx, set), q.DeletePush(ctx, device))
			})
		}
		set.Status, set.Error = statusError, e.Text
		if n := int(r.Attempts); !e.Final && n < len(pauses) {
			set.Status, set.NextAt = statusQueued, now.Add(max(pauses[n], e.After)).UnixMilli()
		}
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		at := now.UnixMilli()
		if err := q.SetDeliveryResult(ctx, set); err != nil {
			return err
		}
		if push {
			return q.SetPushResult(ctx, db.SetPushResultParams{LastAt: &at, LastError: set.Error, ID: device})
		}
		if strings.HasPrefix(r.Target, personal) {
			return nil
		}
		return q.SetChannelResult(ctx, db.SetChannelResultParams{LastAt: &at, LastError: set.Error, OrgID: r.OrgID, ID: r.Target})
	})
	s.changed(r.OrgID)
	return err
}

func (s *Service) sendTo(ctx context.Context, c send.Channel, r db.Delivery) error {
	var alerts []alerting.Alert
	if err := json.Unmarshal([]byte(r.Alerts), &alerts); err != nil {
		return err
	}
	org, err := s.Store.Read().GetOrg(ctx, r.OrgID)
	if err != nil {
		return err
	}
	post, err := s.post(ctx, r.OrgID, c.Type)
	if err != nil {
		return err
	}
	return s.Sender.Send(ctx, c, send.Message{Kind: r.Kind, Org: org.Slug, Alerts: alerts, At: core.Millis(r.At), Hub: s.PublicURL.String()}, post)
}
