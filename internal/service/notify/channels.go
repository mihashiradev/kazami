package notify

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxChannels = 50
	maxRoutes   = 100
	nameMax     = 80

	// DefaultRoute is the id of the route for alerts that no other route has taken.
	DefaultRoute = "default"

	defaultWait   = 30 * time.Second
	defaultRepeat = 4 * time.Hour
	maxWait       = time.Hour
	minRepeat     = 5 * time.Minute
	maxRepeat     = 7 * 24 * time.Hour
)

// Channel is a channel without its secret.
type Channel struct {
	ID           string      `json:"id"`
	Type         string      `json:"type" enum:"telegram,slack,discord,teams,mattermost,matrix,ntfy,gotify,pushover,email,webhook,pagerduty,incidentio"`
	Name         string      `json:"name"`
	Config       send.Config `json:"config"`
	HasSecret    bool        `json:"hasSecret"`
	SecretLast4  string      `json:"secretLast4" description:"The end of the secret; empty if it is short"`
	Enabled      bool        `json:"enabled"`
	SendResolved bool        `json:"sendResolved"`
	Lang         string      `json:"lang" enum:"ru,uk,en,cs,de,es,fr,hu,it,nl,pl,pt,ro,sk,sv"`
	CreatedAt    time.Time   `json:"createdAt"`
	Version      int64       `json:"version"`
	LastAt       *time.Time  `json:"lastAt" description:"The last attempt to deliver"`
	LastError    string      `json:"lastError" description:"Empty if the last delivery was good"`
	Sent         int64       `json:"sent" description:"Messages in the last 30 days"`
	Failed       int64       `json:"failed"`
	Silenced     int64       `json:"silenced"`
}

func chatText(chat int64) string { return strconv.FormatInt(chat, 10) }

func secretAAD(channel string) string { return crypto.AAD("channels", "secret", channel) }

// channelOf opens the secret of a channel.
func (s *Service) channelOf(r db.Channel) (send.Channel, error) {
	c := send.Channel{Type: r.Type, Lang: i18n.Lang(r.Lang)}
	if err := json.Unmarshal([]byte(r.Config), &c.Config); err != nil {
		return c, err
	}
	if r.Secret.IsZero() {
		return c, nil
	}
	var err error
	c.Secret, err = s.Keys.Open(secretAAD(r.ID), r.Secret)
	return c, err
}

func view(r db.Channel) (Channel, error) {
	c := Channel{
		ID: r.ID, Type: r.Type, Name: r.Name, HasSecret: !r.Secret.IsZero(), SecretLast4: r.SecretLast4, Enabled: r.Enabled, SendResolved: r.SendResolved,
		Lang: r.Lang, CreatedAt: core.Millis(r.CreatedAt), Version: r.Version, LastAt: core.MillisPtr(r.LastAt), LastError: r.LastError,
	}
	return c, json.Unmarshal([]byte(r.Config), &c.Config)
}

// Channels lists the channels of an organization.
func (s *Service) Channels(ctx context.Context, m *core.Membership) ([]Channel, error) {
	q := s.Store.Read()
	rows, err := q.ListChannels(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	counts, err := q.CountDeliveries(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Channel{}
	for _, r := range rows {
		c, err := view(r)
		if err != nil {
			return nil, err
		}
		for _, n := range counts {
			switch {
			case n.Target != c.ID:
			case n.Status == statusOK:
				c.Sent = n.N
			case n.Status == statusError:
				c.Failed = n.N
			case n.Status == alerting.Silenced:
				c.Silenced = n.N
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// ChannelInput is the form of a channel.
type ChannelInput struct {
	Type         string      `json:"type" enum:"telegram,slack,discord,teams,mattermost,matrix,ntfy,gotify,pushover,email,webhook,pagerduty,incidentio" description:"Cannot be changed later"`
	Name         string      `json:"name" maxLength:"80"`
	Config       send.Config `json:"config"`
	Secret       string      `json:"secret,omitempty" description:"Token, key or address of the service. Without a value the saved one stays"`
	Enabled      bool        `json:"enabled"`
	SendResolved bool        `json:"sendResolved" description:"Tell when an alert is over"`
	Lang         string      `json:"lang" enum:"ru,uk,en,cs,de,es,fr,hu,it,nl,pl,pt,ro,sk,sv" description:"Language of the messages"`
}

// check validates the form. old is the saved channel, if any.
func (s *Service) check(in *ChannelInput, old *db.Channel) (send.Channel, error) {
	f := apperr.Fields{}
	if in.Name = strings.Join(strings.Fields(in.Name), " "); !valid.Text(in.Name, 1, nameMax) {
		f.Add("name", "err.name", "n", nameMax)
	}
	return s.checkAddress(in, old, f)
}

func (s *Service) checkAddress(in *ChannelInput, old *db.Channel, f apperr.Fields) (send.Channel, error) {
	c := send.Channel{Type: in.Type, Config: in.Config, Secret: in.Secret, Lang: i18n.Lang(in.Lang)}
	if !slices.Contains(i18n.Langs, c.Lang) {
		f.Add("lang", "err.value")
	}
	if old != nil {
		if in.Type != old.Type {
			f.Add("type", "err.value")
		}
		if strings.TrimSpace(c.Secret) == "" {
			saved, err := s.channelOf(*old)
			if err != nil {
				return c, err
			}
			c.Secret = saved.Secret
		}
	}
	c.Validate(f)
	return c, f.Err()
}

func (s *Service) auditOf(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action, kind, id, name string, diff map[string]audit.Change) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: kind, TargetID: id, TargetName: name, Diff: diff,
	})
}

// CreateChannel adds a channel.
func (s *Service) CreateChannel(ctx context.Context, who *core.Identity, m *core.Membership, in ChannelInput) (Channel, error) {
	c, err := s.check(&in, nil)
	if err != nil {
		return Channel{}, err
	}
	config, err := json.Marshal(c.Config)
	if err != nil {
		return Channel{}, err
	}
	now := s.Now().UnixMilli()
	row := db.CreateChannelParams{
		OrgID: m.Org.ID, ID: id.New(), Type: c.Type, Name: in.Name, Config: string(config), Enabled: in.Enabled, SendResolved: in.SendResolved,
		Lang: in.Lang, CreatedAt: now, UpdatedAt: now,
	}
	if c.Secret != "" {
		row.Secret, row.SecretLast4 = s.Keys.Seal(secretAAD(row.ID), c.Secret), crypto.Last4(c.Secret)
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		list, err := q.ListChannels(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if len(list) >= maxChannels {
			return apperr.Field("name", "err.tooMany", "n", maxChannels)
		}
		if err := q.CreateChannel(ctx, row); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.CreateChannel, "channel", row.ID, in.Name, nil)
	}); err != nil {
		return Channel{}, err
	}
	s.changed(m.Org.ID)
	return s.channel(ctx, m, row.ID)
}

func (s *Service) channel(ctx context.Context, m *core.Membership, channelID string) (Channel, error) {
	r, err := s.Store.Read().GetChannel(ctx, db.GetChannelParams{OrgID: m.Org.ID, ID: channelID})
	if meta.NotFound(err) {
		return Channel{}, apperr.NotFound()
	}
	if err != nil {
		return Channel{}, err
	}
	return view(r)
}

// UpdateChannel changes a channel.
func (s *Service) UpdateChannel(ctx context.Context, who *core.Identity, m *core.Membership, version int64, channelID string, in ChannelInput) (Channel, error) {
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		old, err := q.GetChannel(ctx, db.GetChannelParams{OrgID: m.Org.ID, ID: channelID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if version != 0 && version != old.Version {
			return apperr.Stale()
		}
		c, err := s.check(&in, &old)
		if err != nil {
			return err
		}
		config, err := json.Marshal(c.Config)
		if err != nil {
			return err
		}
		set := db.UpdateChannelParams{
			OrgID: old.OrgID, ID: old.ID, Name: in.Name, Config: string(config), Secret: old.Secret, SecretLast4: old.SecretLast4,
			Enabled: in.Enabled, SendResolved: in.SendResolved, Lang: in.Lang, UpdatedAt: s.Now().UnixMilli(),
		}
		diff := map[string]audit.Change{}
		if strings.TrimSpace(in.Secret) != "" && c.Secret != "" {
			set.Secret, set.SecretLast4 = s.Keys.Seal(secretAAD(old.ID), c.Secret), crypto.Last4(c.Secret)
			diff["secret"] = audit.Change{To: "***"}
		}
		for name, v := range map[string][2]any{
			"name": {old.Name, in.Name}, "enabled": {old.Enabled, in.Enabled}, "sendResolved": {old.SendResolved, in.SendResolved}, "lang": {old.Lang, in.Lang},
			"config": {old.Config, set.Config},
		} {
			if v[0] != v[1] {
				diff[name] = audit.Change{From: v[0], To: v[1]}
			}
		}
		if len(diff) == 0 {
			return nil
		}
		if err := q.UpdateChannel(ctx, set); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.UpdateChannel, "channel", old.ID, in.Name, diff)
	}); err != nil {
		return Channel{}, err
	}
	s.changed(m.Org.ID)
	return s.channel(ctx, m, channelID)
}

// DeleteChannel removes a channel, also from the routes.
func (s *Service) DeleteChannel(ctx context.Context, who *core.Identity, m *core.Membership, channelID string) error {
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		old, err := q.GetChannel(ctx, db.GetChannelParams{OrgID: m.Org.ID, ID: channelID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		routes, err := q.ListRoutes(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		for _, r := range routes {
			var list []string
			if err := json.Unmarshal([]byte(r.Channels), &list); err != nil {
				return err
			}
			if !slices.Contains(list, channelID) {
				continue
			}
			raw, _ := json.Marshal(slices.DeleteFunc(list, func(c string) bool { return c == channelID })) // texts always encode
			if err := q.SetRouteChannels(ctx, db.SetRouteChannelsParams{Channels: string(raw), UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID, ID: r.ID}); err != nil {
				return err
			}
		}
		if err := errors.Join(
			q.DropQueued(ctx, db.DropQueuedParams{OrgID: m.Org.ID, Target: channelID}),
			q.DeleteChannel(ctx, db.DeleteChannelParams{OrgID: m.Org.ID, ID: channelID}),
		); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.RemoveChannel, "channel", old.ID, old.Name, nil)
	})
	if err == nil {
		s.changed(m.Org.ID)
	}
	return err
}

// GiveInput chooses channels for an agent.
type GiveInput struct {
	Channels []string `json:"channels" description:"Ids of channels that are on; not of mail"`
}

// Given are channels in the form for an agent.
type Given struct {
	Value string `json:"value" description:"For KAZAMI_WATCH_CHANNELS. It has the secrets of the channels"`
}

// Give opens channels for an agent that will tell people if the hub itself is down. This is the only way
// secrets leave the hub, so the audit log has it.
func (s *Service) Give(ctx context.Context, who *core.Identity, m *core.Membership, in GiveInput) (Given, error) {
	var out []agentproto.WatchChannel
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListChannels(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if !slices.Contains(in.Channels, r.ID) || !r.Enabled || !slices.Contains(agentproto.WatchTypes, r.Type) {
				continue
			}
			c, err := s.channelOf(r)
			if err != nil {
				return err
			}
			out = append(out, agentproto.WatchChannel{
				ID: r.ID, Type: r.Type, Secret: c.Secret, Lang: r.Lang, Resolved: r.SendResolved,
				Chat: c.Config.Chat, URL: c.Config.URL, Source: c.Config.Source, Topic: c.Config.Topic, User: c.Config.User, Room: c.Config.Room,
			})
			if err := s.auditOf(ctx, q, who, m, audit.GiveChannel, "channel", r.ID, r.Name, nil); err != nil {
				return err
			}
		}
		if len(out) == 0 || len(out) != len(in.Channels) {
			return apperr.Field("channels", "err.value")
		}
		return nil
	})
	if err != nil {
		return Given{}, err
	}
	return Given{agentproto.EncodeWatch(out)}, nil
}

// TestInput is a channel to check: a saved one, a form, or both.
type TestInput struct {
	ID     string      `json:"id,omitempty" description:"A saved channel; its secret is used if the form has none"`
	Type   string      `json:"type" enum:"telegram,slack,discord,teams,mattermost,matrix,ntfy,gotify,pushover,email,webhook,pagerduty,incidentio"`
	Config send.Config `json:"config"`
	Secret string      `json:"secret,omitempty"`
	Lang   string      `json:"lang" enum:"ru,uk,en,cs,de,es,fr,hu,it,nl,pl,pt,ro,sk,sv"`
}

// TestResult tells whether a test message has arrived.
type TestResult struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error"`
}

// Test sends a test message at once.
func (s *Service) Test(ctx context.Context, m *core.Membership, in TestInput) (TestResult, error) {
	var old *db.Channel
	if in.ID != "" {
		r, err := s.Store.Read().GetChannel(ctx, db.GetChannelParams{OrgID: m.Org.ID, ID: in.ID})
		if meta.NotFound(err) {
			return TestResult{}, apperr.NotFound()
		}
		if err != nil {
			return TestResult{}, err
		}
		old = &r
	}
	c, err := s.checkAddress(&ChannelInput{Type: in.Type, Config: in.Config, Secret: in.Secret, Lang: in.Lang}, old, apperr.Fields{})
	if err != nil {
		return TestResult{}, err
	}
	if after, ok := s.tests.Take(m.Org.ID); !ok {
		return TestResult{}, apperr.TooMany(after)
	}
	post, err := s.post(ctx, m.Org.ID, c.Type)
	if err != nil {
		return TestResult{}, err
	}
	now := s.Now()
	sample := send.Sample(c.Lang, now)
	started := time.Now()
	err = s.Sender.Send(ctx, c, send.Message{Kind: send.KindTest, Org: m.Org.Slug, Alerts: []alerting.Alert{sample}, At: now, Hub: s.PublicURL.String()}, post)
	res := TestResult{OK: err == nil, LatencyMs: time.Since(started).Milliseconds()}
	status := statusOK
	if err != nil {
		var e *send.Error
		if !errors.As(err, &e) {
			return res, err
		}
		res.Error, status = e.Text, statusError
	}
	if old == nil {
		return res, nil
	}
	alerts, err := json.Marshal([]alerting.Alert{sample})
	if err != nil {
		return res, err
	}
	at := now.UnixMilli()
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		return errors.Join(
			q.AddDelivery(ctx, db.AddDeliveryParams{
				ID: id.New(), OrgID: m.Org.ID, At: at, Kind: send.KindTest, Target: old.ID, Alerts: string(alerts), Status: status, Error: res.Error, LatencyMs: res.LatencyMs, Attempts: 1, NextAt: at,
			}),
			q.SetChannelResult(ctx, db.SetChannelResultParams{LastAt: &at, LastError: res.Error, OrgID: m.Org.ID, ID: old.ID}),
		)
	})
	s.changed(m.Org.ID)
	return res, err
}

// ——— Routes ———

// Route decides which channels get an alert.
type Route struct {
	ID       string            `json:"id" description:"\"default\" for the route that takes what the others have left"`
	Name     string            `json:"name"`
	Matchers alerting.Matchers `json:"matchers"`
	Channels []string          `json:"channels" description:"Ids of channels"`
	Continue bool              `json:"continue" description:"The routes below may take the alert too"`
	GroupBy  []string          `json:"groupBy" description:"Labels: alerts with the same values come in one message"`
	WaitMs   int64             `json:"waitMs" description:"How long the first message waits for other alerts"`
	RepeatMs int64             `json:"repeatMs" description:"How often to remind about an alert that is still on"`
	Enabled  bool              `json:"enabled"`
	Version  int64             `json:"version"`
}

func defaultRoute() Route {
	return Route{
		ID: DefaultRoute, Matchers: alerting.Matchers{}, Channels: []string{}, GroupBy: []string{alerting.LabelName}, Enabled: true,
		WaitMs: defaultWait.Milliseconds(), RepeatMs: defaultRepeat.Milliseconds(),
	}
}

func routeOf(r db.Route) (Route, error) {
	out := Route{ID: r.ID, Name: r.Name, Continue: r.Continues, WaitMs: r.WaitMs, RepeatMs: r.RepeatMs, Enabled: r.Enabled, Version: r.Version}
	return out, errors.Join(
		json.Unmarshal([]byte(r.Matchers), &out.Matchers), json.Unmarshal([]byte(r.Channels), &out.Channels), json.Unmarshal([]byte(r.GroupBy), &out.GroupBy))
}

// listOf adds the default route if it was never changed.
func listOf(rows []db.Route) ([]Route, error) {
	out := make([]Route, 0, len(rows)+1)
	for _, r := range rows {
		one, err := routeOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	if len(out) == 0 || out[len(out)-1].ID != DefaultRoute {
		out = append(out, defaultRoute())
	}
	return out, nil
}

// routesOf returns the working routes for the logic of alerts.
func routesOf(rows []db.Route) ([]alerting.Route, error) {
	list, err := listOf(rows)
	if err != nil {
		return nil, err
	}
	var out []alerting.Route
	for _, r := range list {
		if r.Enabled {
			out = append(out, alerting.Route{
				ID: r.ID, Matchers: r.Matchers, Targets: r.Channels, Continue: r.Continue, GroupBy: r.GroupBy,
				Wait: time.Duration(r.WaitMs) * time.Millisecond, Repeat: time.Duration(r.RepeatMs) * time.Millisecond,
			})
		}
	}
	return out, nil
}

// Routes lists the routes in their order, the default one is the last.
func (s *Service) Routes(ctx context.Context, m *core.Membership) ([]Route, error) {
	rows, err := s.Store.Read().ListRoutes(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	return listOf(rows)
}

// RouteInput is the form of a route.
type RouteInput struct {
	Name     string            `json:"name" maxLength:"80"`
	Matchers alerting.Matchers `json:"matchers"`
	Channels []string          `json:"channels"`
	Continue bool              `json:"continue"`
	GroupBy  []string          `json:"groupBy"`
	WaitMs   int64             `json:"waitMs"`
	RepeatMs int64             `json:"repeatMs"`
	Enabled  bool              `json:"enabled"`
}

func (in *RouteInput) check(ctx context.Context, q *db.Queries, org string, isDefault bool) error {
	f := apperr.Fields{}
	if in.Name = strings.Join(strings.Fields(in.Name), " "); !isDefault && !valid.Text(in.Name, 1, nameMax) {
		f.Add("name", "err.name", "n", nameMax)
	}
	var err error
	if in.Matchers, err = in.Matchers.Check(); err != nil {
		f.Add("matchers", "err.matcher")
	}
	if isDefault {
		in.Name, in.Matchers, in.Continue, in.Enabled = "", alerting.Matchers{}, false, true
	}
	rows, err := q.ListChannels(ctx, org)
	if err != nil {
		return err
	}
	list := []string{}
	for _, c := range in.Channels {
		if !slices.Contains(list, c) {
			list = append(list, c)
		}
	}
	in.Channels = list
	for _, c := range in.Channels {
		if !slices.ContainsFunc(rows, func(r db.Channel) bool { return r.ID == c }) {
			f.Add("channels", "err.value")
		}
	}
	for _, name := range in.GroupBy {
		if !slices.Contains(alerting.GroupLabels, name) {
			f.Add("groupBy", "err.value")
		}
	}
	if in.WaitMs < 0 || in.WaitMs > maxWait.Milliseconds() {
		f.Add("waitMs", "err.value")
	}
	if in.RepeatMs < minRepeat.Milliseconds() || in.RepeatMs > maxRepeat.Milliseconds() {
		f.Add("repeatMs", "err.value")
	}
	return f.Err()
}

// SaveRoute creates a route when routeID is empty, or changes one.
func (s *Service) SaveRoute(ctx context.Context, who *core.Identity, m *core.Membership, version int64, routeID string, in RouteInput) (Route, error) {
	var out Route
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := in.check(ctx, q, m.Org.ID, routeID == DefaultRoute); err != nil {
			return err
		}
		rows, err := q.ListRoutes(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(rows, func(r db.Route) bool { return r.ID == routeID })
		action := audit.UpdateRoute
		if i < 0 && routeID != DefaultRoute {
			if routeID != "" {
				return apperr.NotFound()
			}
			if len(rows) >= maxRoutes {
				return apperr.Field("name", "err.tooMany", "n", maxRoutes)
			}
			routeID, action = id.New(), audit.CreateRoute
		}
		if i >= 0 && version != 0 && version != rows[i].Version {
			return apperr.Stale()
		}
		now := s.Now().UnixMilli()
		raw := func(v any) string { b, _ := json.Marshal(v); return string(b) } // plain fields always encode
		if in.GroupBy == nil {
			in.GroupBy = []string{}
		}
		if err := q.PutRoute(ctx, db.PutRouteParams{
			OrgID: m.Org.ID, ID: routeID, IsDefault: routeID == DefaultRoute, Position: int64(len(rows)), Name: in.Name, Matchers: raw(in.Matchers), Channels: raw(in.Channels),
			Continues: in.Continue, GroupBy: raw(in.GroupBy), WaitMs: in.WaitMs, RepeatMs: in.RepeatMs, Enabled: in.Enabled, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		row, err := q.GetRoute(ctx, db.GetRouteParams{OrgID: m.Org.ID, ID: routeID})
		if err != nil {
			return err
		}
		if out, err = routeOf(row); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, action, "route", routeID, in.Name, nil)
	})
	if err == nil {
		s.changed(m.Org.ID)
	}
	return out, err
}

// DeleteRoute removes a route. The default one stays.
func (s *Service) DeleteRoute(ctx context.Context, who *core.Identity, m *core.Membership, routeID string) error {
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := q.GetRoute(ctx, db.GetRouteParams{OrgID: m.Org.ID, ID: routeID})
		if meta.NotFound(err) || err == nil && r.IsDefault {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if err := q.DeleteRoute(ctx, db.DeleteRouteParams{OrgID: m.Org.ID, ID: routeID}); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.RemoveRoute, "route", r.ID, r.Name, nil)
	})
	if err == nil {
		s.changed(m.Org.ID)
	}
	return err
}

// ReorderRoutes sets the order of the routes. The list has all of them except the default one.
func (s *Service) ReorderRoutes(ctx context.Context, who *core.Identity, m *core.Membership, ids []string) ([]Route, error) {
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListRoutes(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		var have []string
		for _, r := range rows {
			if !r.IsDefault {
				have = append(have, r.ID)
			}
		}
		if !slices.Equal(slices.Sorted(slices.Values(have)), slices.Sorted(slices.Values(ids))) {
			return apperr.Stale() // somebody has added or deleted a route
		}
		for i, routeID := range ids {
			if err := q.MoveRoute(ctx, db.MoveRouteParams{Position: int64(i), OrgID: m.Org.ID, ID: routeID}); err != nil {
				return err
			}
		}
		return s.auditOf(ctx, q, who, m, audit.MoveRoutes, "org", m.Org.ID, m.Org.Name, nil)
	})
	if err != nil {
		return nil, err
	}
	s.changed(m.Org.ID)
	return s.Routes(ctx, m)
}

// Way is where an alert goes.
type Way struct {
	Routes   []string `json:"routes"`
	Channels []string `json:"channels"`
}

// Ways returns a function that tells where an alert with some labels goes.
func (s *Service) Ways(ctx context.Context, org string) (func(labels map[string]string) Way, error) {
	rows, err := s.Store.Read().ListRoutes(ctx, org)
	if err != nil {
		return nil, err
	}
	routes, err := routesOf(rows)
	if err != nil {
		return nil, err
	}
	return func(labels map[string]string) Way {
		out := Way{Routes: []string{}, Channels: []string{}}
		for _, r := range alerting.Pick(routes, labels) {
			out.Routes = append(out.Routes, r.ID)
			for _, c := range r.Targets {
				if !slices.Contains(out.Channels, c) {
					out.Channels = append(out.Channels, c)
				}
			}
		}
		return out
	}, nil
}

// ——— Log ———

// DeliveryAlert is an alert in the log of deliveries.
type DeliveryAlert struct {
	ID       string            `json:"id"`
	Rule     string            `json:"rule"`
	Name     string            `json:"name"`
	Severity string            `json:"severity"`
	Labels   map[string]string `json:"labels"`
}

// Delivery is a message to a channel.
type Delivery struct {
	ID        string          `json:"id"`
	At        time.Time       `json:"at"`
	Kind      string          `json:"kind" enum:"fired,repeated,resolved,test"`
	Channel   string          `json:"channel"`
	Route     string          `json:"route"`
	Alerts    []DeliveryAlert `json:"alerts"`
	Status    string          `json:"status" enum:"queued,ok,error,silenced,skipped"`
	Error     string          `json:"error" description:"Of the last attempt"`
	LatencyMs int64           `json:"latencyMs"`
	Attempts  int64           `json:"attempts"`
	NextAt    *time.Time      `json:"nextAt" description:"When a queued message is tried again"`
}

// DeliveryPage is a part of the log, the newest messages first.
type DeliveryPage struct {
	Items      []Delivery `json:"items"`
	NextCursor string     `json:"nextCursor" description:"Empty on the last page"`
}

// DeliveryFilter selects messages. Empty fields select everything.
type DeliveryFilter struct {
	Channel, Status, Alert, Cursor string
	Limit                          int64
}

// Deliveries reads the log of the last 30 days.
func (s *Service) Deliveries(ctx context.Context, m *core.Membership, f DeliveryFilter) (DeliveryPage, error) {
	limit := f.Limit
	rows, err := s.Store.Read().ListDeliveries(ctx, db.ListDeliveriesParams{
		OrgID: m.Org.ID, Before: cmp.Or(f.Cursor, id.Max), Target: f.Channel, Status: f.Status, Alert: f.Alert, Limit: limit + 1,
	})
	if err != nil {
		return DeliveryPage{}, err
	}
	out := DeliveryPage{Items: []Delivery{}}
	if int64(len(rows)) > limit {
		rows = rows[:limit]
		out.NextCursor = rows[len(rows)-1].ID
	}
	for _, r := range rows {
		d := Delivery{
			ID: r.ID, At: core.Millis(r.At), Kind: r.Kind, Channel: r.Target, Route: r.RouteID, Alerts: []DeliveryAlert{}, Status: r.Status, Error: r.Error,
			LatencyMs: r.LatencyMs, Attempts: r.Attempts,
		}
		if r.Status == statusQueued {
			d.NextAt = core.MillisPtr(&r.NextAt)
		}
		if err := json.Unmarshal([]byte(r.Alerts), &d.Alerts); err != nil {
			return out, err
		}
		out.Items = append(out.Items, d)
	}
	return out, nil
}

// Copy gives a new organization the channels and routes of another one. Secrets are not copied, so
// the channels that need them are off.
func Copy(ctx context.Context, q *db.Queries, from, to string, now int64) error {
	channels, err := q.ListChannels(ctx, from)
	if err != nil {
		return err
	}
	ids := map[string]string{}
	for _, c := range channels {
		ids[c.ID] = id.New()
		if err := q.CreateChannel(ctx, db.CreateChannelParams{
			OrgID: to, ID: ids[c.ID], Type: c.Type, Name: c.Name, Config: c.Config, Enabled: c.Enabled && c.Secret.IsZero(), SendResolved: c.SendResolved, Lang: c.Lang, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
	}
	routes, err := q.ListRoutes(ctx, from)
	if err != nil {
		return err
	}
	for _, r := range routes {
		var list []string
		if err := json.Unmarshal([]byte(r.Channels), &list); err != nil {
			return err
		}
		for i, c := range list {
			list[i] = ids[c]
		}
		raw, _ := json.Marshal(list) // texts always encode
		routeID := id.New()
		if r.IsDefault {
			routeID = DefaultRoute
		}
		if err := q.PutRoute(ctx, db.PutRouteParams{
			OrgID: to, ID: routeID, IsDefault: r.IsDefault, Position: r.Position, Name: r.Name, Matchers: r.Matchers, Channels: string(raw), Continues: r.Continues,
			GroupBy: r.GroupBy, WaitMs: r.WaitMs, RepeatMs: r.RepeatMs, Enabled: r.Enabled, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
	}
	return nil
}
