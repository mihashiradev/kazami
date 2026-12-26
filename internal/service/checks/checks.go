// Package checks asks sites and other addresses whether they answer, keeps the history of their
// answers, and shows it on public pages.
package checks

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/probe"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxChecks = 500
	maxName   = 100

	// Queries forget a series without points in five minutes, so a check may not be rarer.
	minInterval, maxInterval = 15, 180
	defaultInterval          = 30

	listDays, pageDays = 30, 90
	pageIncidents      = 50

	testsPerMinute = 30
)

// States of a check.
const (
	Fresh   = "new" // there has been no result yet
	Up      = "up"
	Down    = "down"
	Unknown = "unknown" // the results have stopped coming
	Paused  = "paused"
)

// Reasons why an agent does not check.
const (
	hostGone   = "host_gone"
	hostSilent = "host_silent"
	hostOff    = "host_off"
	hostOld    = "host_old"
)

// Service keeps the checks.
type Service struct {
	*core.Core
	bus     *live.Bus
	alarm   func(org string)
	runner  *probe.Runner
	wake    chan struct{}
	tests   *limiter.Limiter
	started time.Time

	mu    sync.Mutex
	shown map[string]shown // status pages by their address
}

// New makes the service. alarm is called when a check begins to fail or recovers: alerts must not wait.
func New(c *core.Core, bus *live.Bus, alarm func(org string)) *Service {
	s := &Service{
		Core: c, bus: bus, alarm: alarm, wake: make(chan struct{}, 1), started: c.Now(), shown: map[string]shown{},
		tests: limiter.New(testsPerMinute, time.Minute, c.Now),
	}
	s.runner = &probe.Runner{Way: s.way(), AtOnce: hubAtOnce, Done: s.done}
	return s
}

// Cert is the term of a certificate.
type Cert struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Day counts the results of a day.
type Day struct {
	Day   string `json:"day" description:"2026-12-26 by the clock of the organization"`
	Good  int64  `json:"good"`
	Total int64  `json:"total"`
	Ms    int64  `json:"ms" description:"Average time of good answers"`
}

// Incident is a time when an address did not answer.
type Incident struct {
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	Code      string     `json:"code"`
	Detail    string     `json:"detail"`
}

// Check is an address that is asked again and again.
type Check struct {
	ID        string        `json:"id"`
	Project   *string       `json:"project"`
	Name      string        `json:"name" description:"The label check of its metrics"`
	Kind      string        `json:"kind" enum:"http,tcp,ping,dns"`
	Target    string        `json:"target" description:"A url, host:port, a host or a name"`
	Options   probe.Options `json:"options"`
	IntervalS int64         `json:"intervalS"`
	Host      string        `json:"host" description:"Whose agent asks; empty for the hub itself"`
	State     string        `json:"state" enum:"new,up,down,unknown,paused"`
	Problem   string        `json:"problem" enum:",host_gone,host_silent,host_off,host_old" description:"Why the agent does not check"`
	Since     *time.Time    `json:"since" description:"When it began to answer or to fail"`
	LastAt    *time.Time    `json:"lastAt"`
	Ms        float64       `json:"ms" description:"How long the last answer took"`
	Code      string        `json:"code" description:"What went wrong the last time: dns, refused, timeout, tls, cert, http, text, record, redirects, forbidden, no_ping or failed"`
	Detail    string        `json:"detail" description:"The status of HTTP; expired, name or unknown for a certificate; missing, found or other for a text and a record"`
	Status    int64         `json:"status" description:"Of HTTP, 0 if there was none"`
	Cert      *Cert         `json:"cert"`
	Days      []Day         `json:"days" description:"30 days in the list, 90 for one check; days without results are left out"`
	Incidents []Incident    `json:"incidents" description:"Only for one check, the last ones first"`
	CreatedAt time.Time     `json:"createdAt"`
	Version   int64         `json:"version"`
}

func mayIn(m *core.Membership, project *string, area authz.Area, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(area, need)
	}
	return m.InProject(*project).Allow(area, need)
}

func sees(m *core.Membership, project *string) bool {
	return mayIn(m, project, authz.Hosts, authz.Read)
}

// changes reports whether the caller may ask addresses for a project. It is the right on sources: both
// make the hub and the agents go where the caller says.
func changes(m *core.Membership, project *string) error {
	if !mayIn(m, project, authz.Sources, authz.Write) {
		return apperr.Forbidden("sources:write")
	}
	return nil
}

// working refuses to change what nobody would check.
func (s *Service) working() error {
	if !s.Checks.On() {
		return apperr.New(http.StatusConflict, "checks_off", "checks.err.off")
	}
	return nil
}

// Switched starts and stops the checks of all organizations after the switch of the hub.
func (s *Service) Switched(ctx context.Context) error {
	rows, err := s.Store.Read().ListAllChecks(ctx)
	if err != nil {
		return err
	}
	orgs := map[string]bool{}
	for _, r := range rows {
		orgs[r.OrgID] = true
		if !s.Checks.On() {
			s.EndSeries(ctx, r.OrgID, r.ProjectID, checkLabel, r.ID)
		}
	}
	for org := range orgs {
		s.changed(org)
	}
	return nil
}

func (s *Service) location(zone string) *time.Location {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// firstDay is the first of the last n days.
func (s *Service) firstDay(zone string, n int) string {
	return s.Now().In(s.location(zone)).AddDate(0, 0, 1-n).Format(time.DateOnly)
}

// stateOf tells what is known about a check now.
func (s *Service) stateOf(c db.Check) string {
	switch {
	case c.PausedAt != nil || !s.Checks.On():
		return Paused
	case c.LastAt == nil:
		return Fresh
	}
	last := time.UnixMilli(*c.LastAt)
	if last.Before(s.started) {
		last = s.started // the hub was away itself
	}
	if s.Now().Sub(last) > 3*time.Duration(c.IntervalS)*time.Second+time.Minute {
		return Unknown
	}
	return c.State
}

func (s *Service) checkOf(r db.ListChecksRow) (Check, error) {
	c := r.Check
	out := Check{
		ID: c.ID, Project: c.ProjectID, Name: c.Name, Kind: c.Kind, Target: c.Target, IntervalS: c.IntervalS, Host: r.HostName, State: s.stateOf(c),
		Since: core.MillisPtr(c.Since), LastAt: core.MillisPtr(c.LastAt), Ms: float64(c.TookUs) / 1000, Code: c.Code, Detail: c.Detail, Status: c.Status,
		Days: []Day{}, Incidents: []Incident{}, CreatedAt: core.Millis(c.CreatedAt), Version: c.VersionN,
	}
	if c.CertFrom != nil && c.CertTo != nil {
		out.Cert = &Cert{core.Millis(*c.CertFrom), core.Millis(*c.CertTo)}
	}
	if c.HostID != nil && (out.State == Fresh || out.State == Unknown) {
		switch {
		case r.HostName == "":
			out.Problem = hostGone
		case r.HostOnline == 0:
			out.Problem = hostSilent
		case r.HostChecks == agentproto.ChecksOff:
			out.Problem = hostOff
		case r.HostChecks == "":
			out.Problem = hostOld
		}
	}
	return out, json.Unmarshal([]byte(c.Options), &out.Options)
}

func dayOf(d db.CheckDay) Day {
	out := Day{Day: d.Day, Good: d.Good, Total: d.Total}
	if d.Good > 0 {
		out.Ms = d.TookUs / d.Good / 1000
	}
	return out
}

// List returns the checks that the caller may see.
func (s *Service) List(ctx context.Context, m *core.Membership) ([]Check, error) {
	allowed := sees(m, nil)
	for project := range m.Projects {
		allowed = allowed || sees(m, &project)
	}
	if !allowed {
		return nil, apperr.Forbidden("hosts:read")
	}
	rows, err := s.Store.Read().ListChecks(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	days, err := s.Store.Read().ListCheckDays(ctx, db.ListCheckDaysParams{OrgID: m.Org.ID, Day: s.firstDay(m.Org.Timezone, listDays)})
	if err != nil {
		return nil, err
	}
	of := map[string][]Day{}
	for _, d := range days {
		of[d.CheckID] = append(of[d.CheckID], dayOf(d))
	}
	out := []Check{}
	for _, r := range rows {
		if !sees(m, r.Check.ProjectID) {
			continue
		}
		c, err := s.checkOf(r)
		if err != nil {
			return nil, err
		}
		if list := of[c.ID]; list != nil {
			c.Days = list
		}
		out = append(out, c)
	}
	return out, nil
}

// Get returns a check with its history.
func (s *Service) Get(ctx context.Context, m *core.Membership, checkID string) (Check, error) {
	q := s.Store.Read()
	r, err := q.GetCheck(ctx, db.GetCheckParams{OrgID: m.Org.ID, ID: checkID})
	if meta.NotFound(err) || err == nil && !sees(m, r.Check.ProjectID) {
		return Check{}, apperr.NotFound()
	}
	if err != nil {
		return Check{}, err
	}
	out, err := s.checkOf(db.ListChecksRow(r))
	if err != nil {
		return Check{}, err
	}
	days, err := q.ListDaysOfCheck(ctx, db.ListDaysOfCheckParams{OrgID: m.Org.ID, CheckID: checkID, Day: s.firstDay(m.Org.Timezone, pageDays)})
	if err != nil {
		return Check{}, err
	}
	for _, d := range days {
		out.Days = append(out.Days, dayOf(d))
	}
	list, err := q.ListIncidents(ctx, db.ListIncidentsParams{OrgID: m.Org.ID, CheckID: checkID, Limit: pageIncidents})
	if err != nil {
		return Check{}, err
	}
	for _, i := range list {
		out.Incidents = append(out.Incidents, Incident{core.Millis(i.StartedAt), core.MillisPtr(i.EndedAt), i.Code, i.Detail})
	}
	return out, nil
}

// Input describes a check.
type Input struct {
	Project   *string       `json:"project"`
	Name      string        `json:"name" minLength:"1" maxLength:"100" description:"Its own in the organization"`
	Kind      string        `json:"kind" enum:"http,tcp,ping,dns"`
	Target    string        `json:"target" minLength:"1" maxLength:"2000" description:"A url, host:port for tcp, a host for ping, a name for dns"`
	Options   probe.Options `json:"options"`
	IntervalS int64         `json:"intervalS,omitempty" minimum:"15" maximum:"180" description:"30 by default"`
	Host      string        `json:"host,omitempty" description:"Name of the host whose agent asks; empty for the hub itself"`
	Paused    bool          `json:"paused,omitempty"`
}

func (in *Input) check(f apperr.Fields) probe.Check {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if !valid.Text(in.Name, 1, maxName) {
		f.Add("name", "err.name", "n", maxName)
	}
	if in.IntervalS == 0 {
		in.IntervalS = defaultInterval
	}
	if in.IntervalS < minInterval || in.IntervalS > maxInterval {
		f.Add("intervalS", "err.value")
	}
	return in.ask(f)
}

// ask checks what has to be asked.
func (in *Input) ask(f apperr.Fields) probe.Check {
	c := probe.Check{Kind: in.Kind, Target: in.Target, Options: in.Options}
	switch bad := c.Clean(); bad {
	case "":
		in.Target, in.Options = c.Target, c.Options
	case "target":
		if slices.Contains(probe.Kinds, in.Kind) {
			f.Add(bad, "checks.err.target."+in.Kind)
		} else {
			f.Add(bad, "err.value")
		}
	case "kind":
		f.Add(bad, "err.value")
	case "status":
		f.Add("options.status", "checks.err.status")
	default:
		f.Add("options."+bad, "err.value")
	}
	return c
}

// place checks the name, the project and the host of a check, and returns the id of the host.
func (s *Service) place(ctx context.Context, q *db.Queries, m *core.Membership, old db.Check, in Input) (*string, error) {
	if err := changes(m, in.Project); err != nil {
		return nil, err
	}
	if in.Project != nil {
		_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: *in.Project})
		if meta.NotFound(err) {
			return nil, apperr.Field("project", "err.value")
		}
		if err != nil {
			return nil, err
		}
	}
	other, err := q.FindCheckByName(ctx, db.FindCheckByNameParams{OrgID: m.Org.ID, Name: in.Name})
	if err != nil && !meta.NotFound(err) {
		return nil, err
	}
	if err == nil && other.ID != old.ID {
		return nil, apperr.Field("name", "checks.err.name")
	}
	if in.Host == "" {
		return nil, nil //nolint:nilnil // the hub asks itself
	}
	h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: m.Org.ID, Name: in.Host})
	if meta.NotFound(err) {
		return nil, apperr.Field("host", "err.value")
	}
	if err != nil {
		return nil, err
	}
	if old.HostID != nil && *old.HostID == h.ID {
		return &h.ID, nil
	}
	// The agent reaches what nobody outside of its network can.
	if err := changes(m, h.ProjectID); err != nil {
		return nil, err
	}
	switch h.Checks {
	case agentproto.ChecksOff:
		return nil, apperr.Field("host", "checks.err.hostOff")
	case "":
		return nil, apperr.Field("host", "checks.err.hostOld")
	}
	return &h.ID, nil
}

func encode(o probe.Options) string {
	raw, _ := json.Marshal(o) // plain values always encode
	return string(raw)
}

func (s *Service) audit(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, c db.Check, diff map[string]audit.Change) error {
	params := map[string]any{"kind": c.Kind, "target": c.Target}
	if c.ProjectID != nil {
		params["project"] = *c.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "check", TargetID: c.ID, TargetName: c.Name, Params: params, Diff: diff,
	})
}

func (s *Service) publish(org string) {
	s.mu.Lock()
	clear(s.shown)
	s.mu.Unlock()
	s.bus.Publish(org, live.Event{Topic: live.Checks})
}

// changed makes the hub ask by the new list.
func (s *Service) changed(org string) {
	select {
	case s.wake <- struct{}{}:
	default:
	}
	s.publish(org)
}

// Create adds a check.
func (s *Service) Create(ctx context.Context, who *core.Identity, m *core.Membership, in Input) (Check, error) {
	if err := s.working(); err != nil {
		return Check{}, err
	}
	if err := changes(m, in.Project); err != nil {
		return Check{}, err
	}
	f := apperr.Fields{}
	in.check(f)
	if err := f.Err(); err != nil {
		return Check{}, err
	}
	c := db.Check{ID: id.New(), Name: in.Name, Kind: in.Kind, Target: in.Target, ProjectID: in.Project}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.CountChecks(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if n >= maxChecks {
			return apperr.Field("name", "err.tooMany", "n", maxChecks)
		}
		host, err := s.place(ctx, q, m, db.Check{}, in)
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		if err := q.CreateCheck(ctx, db.CreateCheckParams{
			OrgID: m.Org.ID, ID: c.ID, ProjectID: in.Project, Name: in.Name, Kind: in.Kind, Target: in.Target, Options: encode(in.Options), IntervalS: in.IntervalS,
			HostID: host, CreatedBy: who.Actor().Name, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return s.audit(ctx, q, who, m, audit.CreateCheck, c, nil)
	})
	if err != nil {
		return Check{}, err
	}
	s.changed(m.Org.ID)
	return s.Get(ctx, m, c.ID)
}

// find reads a check that the caller may change.
func (s *Service) find(ctx context.Context, q *db.Queries, m *core.Membership, checkID string) (db.GetCheckRow, error) {
	r, err := q.GetCheck(ctx, db.GetCheckParams{OrgID: m.Org.ID, ID: checkID})
	if meta.NotFound(err) || err == nil && !sees(m, r.Check.ProjectID) {
		return r, apperr.NotFound()
	}
	if err != nil {
		return r, err
	}
	return r, changes(m, r.Check.ProjectID)
}

func textOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Update changes a check.
func (s *Service) Update(ctx context.Context, who *core.Identity, m *core.Membership, version int64, checkID string, in Input) (Check, error) {
	if err := s.working(); err != nil {
		return Check{}, err
	}
	var from *string
	ends := false
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := s.find(ctx, q, m, checkID)
		if err != nil {
			return err
		}
		old := r.Check
		if version != 0 && version != old.VersionN {
			return apperr.Stale()
		}
		f := apperr.Fields{}
		in.check(f)
		if err := f.Err(); err != nil {
			return err
		}
		host, err := s.place(ctx, q, m, old, in)
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		set := db.UpdateCheckParams{
			ProjectID: in.Project, Name: in.Name, Kind: in.Kind, Target: in.Target, Options: encode(in.Options), IntervalS: in.IntervalS, HostID: host,
			PausedAt: old.PausedAt, State: old.State, Since: old.Since, LastAt: old.LastAt, Code: old.Code, Detail: old.Detail, CertFrom: old.CertFrom, CertTo: old.CertTo,
			UpdatedAt: now, OrgID: old.OrgID, ID: old.ID,
		}
		diff := map[string]audit.Change{}
		change := func(name string, a, b any) {
			if a != b {
				diff[name] = audit.Change{From: a, To: b}
			}
		}
		change("name", old.Name, in.Name)
		change("project", textOf(old.ProjectID), textOf(in.Project))
		change("target", old.Target, in.Target)
		change("kind", old.Kind, in.Kind)
		change("options", old.Options, set.Options)
		change("interval", old.IntervalS, in.IntervalS)
		change("host", r.HostName, in.Host)
		change("paused", old.PausedAt != nil, in.Paused)
		if len(diff) == 0 {
			return nil
		}
		if old.PausedAt == nil && in.Paused {
			set.PausedAt = &now
		} else if !in.Paused {
			set.PausedAt = nil
		}
		// The old results tell nothing about another address.
		if slices.ContainsFunc([]string{"target", "kind", "options", "host", "paused"}, func(name string) bool { _, ok := diff[name]; return ok }) {
			set.State, set.Since, set.LastAt, set.Code, set.Detail, set.CertFrom, set.CertTo = "", nil, nil, "", "", nil, nil
			if err := q.EndIncidents(ctx, db.EndIncidentsParams{EndedAt: &now, OrgID: old.OrgID, CheckID: old.ID}); err != nil {
				return err
			}
		}
		if err := q.UpdateCheck(ctx, set); err != nil {
			return err
		}
		from, ends = old.ProjectID, true
		old.Name, old.Kind, old.Target, old.ProjectID = in.Name, in.Kind, in.Target, in.Project
		return s.audit(ctx, q, who, m, audit.UpdateCheck, old, diff)
	})
	if err != nil {
		return Check{}, err
	}
	if ends {
		s.EndSeries(ctx, m.Org.ID, from, checkLabel, checkID) // the labels may be others now
		s.changed(m.Org.ID)
		s.alarm(m.Org.ID)
	}
	return s.Get(ctx, m, checkID)
}

// Remove deletes a check with its history. Its metrics live until their retention ends.
func (s *Service) Remove(ctx context.Context, who *core.Identity, m *core.Membership, checkID string) error {
	var from *string
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := s.find(ctx, q, m, checkID)
		if err != nil {
			return err
		}
		from = r.Check.ProjectID
		if err := q.DeleteCheck(ctx, db.DeleteCheckParams{OrgID: m.Org.ID, ID: checkID}); err != nil {
			return err
		}
		return s.audit(ctx, q, who, m, audit.RemoveCheck, r.Check, nil)
	})
	if err != nil {
		return err
	}
	s.EndSeries(ctx, m.Org.ID, from, checkLabel, checkID)
	s.changed(m.Org.ID)
	s.alarm(m.Org.ID)
	return nil
}

// Phases are the parts of an HTTP request in milliseconds.
type Phases struct {
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	TLS     float64 `json:"tls"`
	Wait    float64 `json:"wait"`
	Read    float64 `json:"read"`
}

// Tried is what one try has given.
type Tried struct {
	OK     bool    `json:"ok"`
	Code   string  `json:"code"`
	Detail string  `json:"detail"`
	Status int     `json:"status"`
	Ms     float64 `json:"ms"`
	Phases Phases  `json:"phases" description:"Only for HTTP"`
	Cert   *Cert   `json:"cert"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Try asks an address once from the hub and saves nothing: the form shows whether it answers.
func (s *Service) Try(ctx context.Context, who *core.Identity, m *core.Membership, in Input) (Tried, error) {
	if err := s.working(); err != nil {
		return Tried{}, err
	}
	if err := changes(m, in.Project); err != nil {
		return Tried{}, err
	}
	f := apperr.Fields{}
	c := in.ask(f)
	if err := f.Err(); err != nil {
		return Tried{}, err
	}
	if retry, ok := s.tests.Take(who.User.ID); !ok {
		return Tried{}, apperr.TooMany(retry)
	}
	r := s.runner.Once(ctx, c)
	out := Tried{OK: r.OK(), Code: r.Code, Detail: r.Detail, Status: r.Status, Ms: ms(r.Took), Phases: Phases{ms(r.Phases.DNS), ms(r.Phases.Connect), ms(r.Phases.TLS), ms(r.Phases.Wait), ms(r.Phases.Read)}}
	if !r.CertTo.IsZero() {
		out.Cert = &Cert{r.CertFrom.UTC(), r.CertTo.UTC()}
	}
	return out, nil
}
