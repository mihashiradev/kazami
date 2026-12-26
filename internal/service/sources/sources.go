package sources

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/programs"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// Stale is how long a source may be silent before it has a problem.
	Stale = hosts.SourceSilence

	maxTags     = 8
	maxRules    = 50
	maxSenders  = 20
	maxManual   = 500
	maxFamilies = 200_000 // series that the page of a source looks through
	sourceName  = 80
)

// States of a source.
const (
	StateOK       = "ok"
	StateUnknown  = "unknown"
	StateStale    = "stale"
	StateError    = "error"
	StatePaused   = "paused"
	StateRevoked  = "revoked"
	StateRejected = "rejected"
)

// KeyRef is the ingest key of a source.
type KeyRef struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Prefix  string `json:"prefix"`
	Revoked bool   `json:"revoked"`
}

// Scrape tells where and how a target is read.
type Scrape struct {
	Host        string     `json:"host" description:"Name of the host whose agent reads the target, empty if the hub does it itself"`
	Container   string     `json:"container" description:"Name of a container of the host, or project/service for all containers of a service"`
	Labeled     bool       `json:"labeled" description:"Labels of the container decide what to read"`
	URL         string     `json:"url"`
	IntervalS   int64      `json:"intervalS" enum:"15,30,60"`
	TimeoutS    int64      `json:"timeoutS"`
	Auth        string     `json:"auth" enum:"none,basic,bearer"`
	Username    string     `json:"username"`
	Type        string     `json:"type" enum:",postgres,mysql,redis,nginx" description:"What the agent reads without an exporter; empty for an address with metrics"`
	TLS         bool       `json:"tls" description:"For a database: encrypt the connection"`
	SecretFile  string     `json:"secretFile" description:"Name of a file with the password in /etc/kazami/secrets of the host"`
	HasSecret   bool       `json:"hasSecret"`
	SecretLast4 string     `json:"secretLast4"`
	LastAt      *time.Time `json:"lastAt"`
	LastMs      int64      `json:"lastMs"`
	LastSamples int64      `json:"lastSamples"`
	LastCode    string     `json:"lastCode" enum:",gone,stopped,no_way,forbidden,dns,refused,timeout,tls,http,format,too_big,too_many,failed,host,password,grant,denied,database,full,secret,exporter" description:"Why the last reading of an agent failed; host means that the host was removed"`
	LastError   string     `json:"lastError" description:"Text of the last failure, or a detail of lastCode"`
}

// Source is a program that sends data, or a target that the hub reads.
type Source struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind" enum:"otlp,remote_write,scrape,syslog"`
	Name      string            `json:"name"`
	Project   *string           `json:"project" description:"null for an unknown source"`
	Tags      []string          `json:"tags"`
	Key       *KeyRef           `json:"key"`
	Transport string            `json:"transport"`
	Addr      string            `json:"addr" description:"Address of the sender or of the target"`
	Version   string            `json:"version" description:"The program, as it calls itself"`
	Resource  map[string]string `json:"resource" description:"Attributes of the resource, for OTLP"`
	Senders   []string          `json:"senders" description:"Syslog: networks whose lines belong to the source"`
	Signals   []string          `json:"signals" enum:"metrics,logs,traces"`
	Rules     []ingest.Rule     `json:"rules"`
	State     string            `json:"state" enum:"ok,unknown,stale,error,paused,revoked,rejected"`
	PausedAt  *time.Time        `json:"pausedAt"`
	FirstSeen *time.Time        `json:"firstSeen"`
	LastSeen  *time.Time        `json:"lastSeen"`
	Series    int               `json:"series" description:"Active series"`
	Scrape    *Scrape           `json:"scrape"`
	CreatedAt time.Time         `json:"createdAt"`
	Revision  int64             `json:"revision" description:"For If-Match"`
}

// mayIn reports whether the caller has a right on the sources of a project, or on unknown ones.
func mayIn(m *core.Membership, project *string, need authz.Level) bool {
	if project == nil {
		return m.Perms.Allow(authz.Sources, need)
	}
	return m.InProject(*project).Allow(authz.Sources, need)
}

func anywhere(m *core.Membership, need authz.Level) bool {
	if m.Perms.Allow(authz.Sources, need) {
		return true
	}
	for project := range m.Projects {
		if m.InProject(project).Allow(authz.Sources, need) {
			return true
		}
	}
	return false
}

func signalsOf(mask int64) []string {
	out := []string{}
	if mask&ingest.SignalMetrics != 0 {
		out = append(out, "metrics")
	}
	if mask&ingest.SignalLogs != 0 {
		out = append(out, "logs")
	}
	if mask&ingest.SignalTraces != 0 {
		out = append(out, "traces")
	}
	return out
}

// target is a target with the host that reads it.
type target struct {
	db.ScrapeTarget
	host *db.Host // nil for the hub itself
}

func readTarget(ctx context.Context, q *db.Queries, org, sourceID string) (*target, error) {
	t, err := q.GetScrapeTarget(ctx, db.GetScrapeTargetParams{OrgID: org, SourceID: sourceID})
	if meta.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &target{ScrapeTarget: t}
	if t.HostID != nil {
		h, err := q.GetHost(ctx, db.GetHostParams{OrgID: org, ID: *t.HostID})
		if err != nil {
			return nil, err
		}
		out.host = &h.Host
	}
	return out, nil
}

func (s *Service) view(r db.Source, key *KeyRef, target *target, series int) (Source, error) {
	out := Source{
		ID: r.ID, Kind: r.Kind, Name: r.Name, Project: r.ProjectID, Key: key, Transport: r.Transport, Addr: r.Addr, Version: r.Version, Signals: signalsOf(r.Signals),
		PausedAt: core.MillisPtr(r.PausedAt), FirstSeen: core.MillisPtr(r.FirstSeen), LastSeen: core.MillisPtr(r.LastSeen), Series: series,
		CreatedAt: core.Millis(r.CreatedAt), Revision: r.VersionN,
	}
	if err := errors.Join(json.Unmarshal([]byte(r.Tags), &out.Tags), json.Unmarshal([]byte(r.Resource), &out.Resource),
		json.Unmarshal([]byte(r.Senders), &out.Senders), json.Unmarshal([]byte(r.Rules), &out.Rules)); err != nil {
		return out, err
	}
	if target != nil {
		out.Scrape = &Scrape{
			URL: target.Url, IntervalS: target.IntervalS, TimeoutS: target.TimeoutS, Auth: target.Auth, Username: target.Username, HasSecret: !target.Secret.IsZero(),
			SecretLast4: target.SecretLast4, LastAt: core.MillisPtr(target.LastAt), LastMs: target.LastMs, LastSamples: target.LastSamples, LastError: target.LastError,
			Container: target.Container, Labeled: target.Labeled, LastCode: target.LastCode, Type: target.Type, TLS: target.Tls, SecretFile: target.SecretFile,
		}
		out.Addr, out.Resource = hostOf(target.Url), map[string]string{"job": r.Name}
		if target.Container == "" { // a service may have several containers, each with its own instance
			out.Resource["instance"] = out.Addr
		}
		if target.host != nil {
			out.Scrape.Host = target.host.Name
			if target.host.RemovedAt != nil {
				out.Scrape.LastCode, out.Scrape.LastError = codeHost, ""
			}
		}
	}
	now := s.Now()
	// While an agent says why it reads nothing, the reason is better than silence.
	explained := target != nil && target.host != nil && out.Scrape.LastCode != "" && (target.LastAt == nil || now.Sub(core.Millis(*target.LastAt)) <= Stale)
	switch {
	case r.RejectedAt != nil:
		out.State = StateRejected
	case r.PausedAt != nil:
		out.State = StatePaused
	case key != nil && key.Revoked:
		out.State = StateRevoked
	case explained:
		out.State = StateError
	case r.LastSeen == nil && r.Kind != ingest.KindScrape, r.LastSeen != nil && now.Sub(core.Millis(*r.LastSeen)) > Stale:
		out.State = StateStale
	case out.Scrape != nil && (out.Scrape.LastError != "" || out.Scrape.LastCode != ""):
		out.State = StateError
	case r.ProjectID == nil:
		out.State = StateUnknown
	default:
		out.State = StateOK
	}
	return out, nil
}

// counts tells how many active series every source has, from the stores that are open.
func (s *Service) counts(ctx context.Context, q *db.Queries, org string) (map[string]int, error) {
	projects, err := q.ListProjects(ctx, db.ListProjectsParams{OrgID: org, AllProjects: 1})
	if err != nil {
		return nil, err
	}
	stores := []string{manager.Unbound}
	for _, p := range projects {
		stores = append(stores, p.StoreID)
	}
	out := map[string]int{}
	for _, store := range stores {
		ref := s.Stores.Open(manager.Key{Org: org, Store: store})
		if ref == nil {
			continue
		}
		found, err := ref.CountByLabel(ctx, ingest.SourceLabel)
		ref.Release()
		if err != nil {
			return nil, err
		}
		for k, n := range found {
			out[k] += n
		}
	}
	return out, nil
}

// Sources returns the sources that the caller may see.
func (s *Service) Sources(ctx context.Context, m *core.Membership) ([]Source, error) {
	if !anywhere(m, authz.Read) {
		return nil, apperr.Forbidden("sources:read")
	}
	q := s.Store.Read()
	rows, err := q.ListSources(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	targets := map[string]*target{}
	for _, r := range rows {
		if r.Source.Kind == ingest.KindScrape {
			if targets[r.Source.ID], err = readTarget(ctx, q, m.Org.ID, r.Source.ID); err != nil {
				return nil, err
			}
		}
	}
	series, err := s.counts(ctx, q, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Source{}
	for _, r := range rows {
		if !mayIn(m, r.Source.ProjectID, authz.Read) {
			continue
		}
		var key *KeyRef
		if r.Source.IngestKey != nil {
			key = &KeyRef{ID: *r.Source.IngestKey, Name: r.KeyName, Prefix: r.KeyPrefix, Revoked: r.KeyRevokedAt != nil}
		}
		one, err := s.view(r.Source, key, targets[r.Source.ID], series[r.Source.ID])
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

// GetSource returns one source.
func (s *Service) GetSource(ctx context.Context, m *core.Membership, sourceID string) (Source, error) {
	list, err := s.Sources(ctx, m)
	if err != nil {
		return Source{}, err
	}
	i := slices.IndexFunc(list, func(x Source) bool { return x.ID == sourceID })
	if i < 0 {
		return Source{}, apperr.NotFound()
	}
	return list[i], nil
}

// Family is a metric of a source.
type Family struct {
	Name   string         `json:"name"`
	Type   string         `json:"type" description:"counter, gauge, histogram, summary or unknown"`
	Help   string         `json:"help"`
	Series int            `json:"series"`
	Labels map[string]int `json:"labels" description:"How many values every label has"`
}

// Families lists the metrics of a source from the active series of its stores.
func (s *Service) Families(ctx context.Context, m *core.Membership, sourceID string) (list []Family, cut bool, err error) {
	src, err := s.GetSource(ctx, m, sourceID)
	if err != nil {
		return nil, false, err
	}
	q := s.Store.Read()
	stores := []string{manager.Unbound}
	if src.Project != nil {
		p, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: *src.Project})
		if err != nil {
			return nil, false, err
		}
		stores = append(stores, p.StoreID)
	}
	merged := map[string]*Family{}
	for _, store := range stores {
		at := manager.Key{Org: m.Org.ID, Store: store}
		ref := s.Stores.Open(at)
		if ref == nil {
			continue
		}
		found, more, err := ref.Families(ctx, ingest.SourceLabel, sourceID, maxFamilies)
		ref.Release()
		if err != nil {
			return nil, false, err
		}
		cut = cut || more
		described, err := q.ListMetricMetadata(ctx, db.ListMetricMetadataParams{OrgID: m.Org.ID, StoreID: store})
		if err != nil {
			return nil, false, err
		}
		for name, f := range found {
			one := merged[name]
			if one == nil {
				one = &Family{Name: name, Type: "unknown", Labels: map[string]int{}}
				merged[name] = one
			}
			one.Series += f.Series
			for label, n := range f.Values {
				one.Labels[label] = max(one.Labels[label], n)
			}
			if i := slices.IndexFunc(described, func(d db.MetricMetadatum) bool { return d.Name == metricFamily(name) || d.Name == name }); i >= 0 {
				one.Type, one.Help = cmp.Or(described[i].Type, "unknown"), described[i].Help
			}
		}
	}
	list = []Family{}
	for _, f := range merged {
		list = append(list, *f)
	}
	slices.SortFunc(list, func(a, b Family) int { return cmp.Or(b.Series-a.Series, strings.Compare(a.Name, b.Name)) })
	return list, cut, nil
}

// metricFamily is the name of a histogram or a summary without its suffix.
func metricFamily(name string) string {
	for _, suffix := range []string{"_bucket", "_count", "_sum", "_total"} {
		if base, ok := strings.CutSuffix(name, suffix); ok {
			return base
		}
	}
	return name
}

// Patch changes a source. Fields without a value stay as they are.
type Patch struct {
	Project *string        `json:"project,omitempty" description:"Bind the source to a project; the data that has come before stays where it is"`
	Unbind  bool           `json:"unbind,omitempty" description:"Make the source unknown again"`
	Name    *string        `json:"name,omitempty" maxLength:"80"`
	Tags    *[]string      `json:"tags,omitempty"`
	Rules   *[]ingest.Rule `json:"rules,omitempty"`
	Paused  *bool          `json:"paused,omitempty"`
	Senders *[]string      `json:"senders,omitempty" description:"Syslog: addresses or networks of the senders"`
	Scrape  *ScrapeInput   `json:"scrape,omitempty"`
}

// ScrapeInput is where and how to read a target.
type ScrapeInput struct {
	URL       string `json:"url"`
	Host      string `json:"host,omitempty" description:"Name of the host whose agent reads the target; without it the hub does"`
	Container string `json:"container,omitempty" description:"Name of a container of this host: the url then tells only the port and the path. All containers of its service are read"`
	IntervalS int64  `json:"intervalS" enum:"15,30,60"`
	TimeoutS  int64  `json:"timeoutS,omitempty" description:"10 seconds by default, no longer than the interval"`
	Auth      string `json:"auth,omitempty" enum:"none,basic,bearer"`
	Username  string `json:"username,omitempty"`
	Secret    string `json:"secret,omitempty" description:"Password or token; without a value the saved one stays"`
	// The agent reads some programs itself.
	Type       string `json:"type,omitempty" enum:",postgres,mysql,redis,nginx" description:"The url is then like postgres://127.0.0.1:5432/database, mysql://…, redis://… or an address of stub_status. Only with a host"`
	TLS        bool   `json:"tls,omitempty" description:"Encrypt the connection to a database, its certificate is not checked"`
	SecretFile string `json:"secretFile,omitempty" description:"Name of a file in /etc/kazami/secrets of the host with the password, instead of secret"`
}

// codeHost is LastCode of a target whose host was removed.
const codeHost = "host"

func (in *ScrapeInput) check(f apperr.Fields) {
	u, err := url.Parse(strings.TrimSpace(in.URL))
	switch bad := err != nil || !in.fits(u) || u.Hostname() == "" || u.User != nil || len(in.URL) > 2000; {
	case !bad:
		in.URL = u.String()
	case in.Type == "":
		f.Add("scrape.url", "sources.err.url")
	default:
		f.Add("scrape.url", "sources.err.address", "example", exampleOf(in.Type))
	}
	if !slices.Contains([]int64{15, 30, 60}, in.IntervalS) {
		f.Add("scrape.intervalS", "err.value")
	}
	if in.TimeoutS == 0 {
		in.TimeoutS = min(10, in.IntervalS)
	}
	if in.TimeoutS < 1 || in.TimeoutS > in.IntervalS {
		f.Add("scrape.timeoutS", "err.value")
	}
	if in.Auth == "" {
		in.Auth = "none"
	}
	if !slices.Contains([]string{"none", "basic", "bearer"}, in.Auth) || len(in.Username) > 200 || len(in.Secret) > 2000 {
		f.Add("scrape.auth", "err.value")
	}
	if in.Container != "" && in.Host == "" {
		f.Add("scrape.container", "err.value")
	}
	known := programs.Find(in.Type)
	switch {
	case in.Type == "":
	case known == nil:
		f.Add("scrape.type", "err.value")
	case in.Host == "":
		f.Add("scrape.host", "err.value")
	}
	database := known != nil && in.Type != agentproto.TypeNginx
	if in.TLS && !database {
		f.Add("scrape.tls", "err.value")
	}
	if in.SecretFile != "" && (!database || in.Auth != "basic" || !agentproto.ValidSecretFile(in.SecretFile)) {
		f.Add("scrape.secretFile", "sources.err.secretFile")
	}
	if strings.ContainsAny(in.Username+in.Secret, "\r\n\x00") {
		f.Add("scrape.secret", "err.value")
	}
}

func exampleOf(kind string) string {
	switch kind {
	case agentproto.TypePostgres:
		return "postgres://127.0.0.1:5432/shop"
	case agentproto.TypeNginx:
		return "http://127.0.0.1:8080/stub_status"
	}
	t := programs.Find(kind)
	if t == nil {
		return "http://127.0.0.1:8080"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", t.Scheme, t.Port)
}

// fits checks that an address is of the type of the target. Nothing but a database may be told: an
// exporter would understand other parts of an address in its own way.
func (in *ScrapeInput) fits(u *url.URL) bool {
	if in.Type == "" || in.Type == agentproto.TypeNginx {
		return u.Scheme == "http" || u.Scheme == "https"
	}
	name := strings.TrimPrefix(u.Path, "/")
	return u.Scheme == in.Type && u.RawQuery == "" && u.Fragment == "" && !strings.ContainsAny(name, "/\x00\r\n") && len(name) <= 63 &&
		(name == "" || in.Type == agentproto.TypePostgres)
}

func checkSenders(list []string, f apperr.Fields) []string {
	out := []string{}
	for _, one := range list {
		one = strings.TrimSpace(one)
		if one == "" {
			continue
		}
		p, err := netip.ParsePrefix(one)
		if err != nil {
			a, err2 := netip.ParseAddr(one)
			if err2 != nil {
				f.Add("senders", "sources.err.senders")
				return out
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		if p = p.Masked(); !slices.Contains(out, p.String()) {
			out = append(out, p.String())
		}
	}
	if len(out) > maxSenders {
		f.Add("senders", "err.tooMany", "n", maxSenders)
	}
	return out
}

func checkRules(list []ingest.Rule, f apperr.Fields) []ingest.Rule {
	out := []ingest.Rule{}
	for _, r := range list {
		r.Pattern = strings.TrimSpace(r.Pattern)
		if r.Pattern == "" {
			continue
		}
		if r.Type != ingest.DropMetric && r.Type != ingest.DropLabel || len(r.Pattern) > 200 || r.Type == ingest.DropLabel && (r.Pattern == "__name__" || metrics.Hidden(r.Pattern)) {
			f.Add("rules", "err.value")
			return out
		}
		if r.ID == "" {
			r.ID = id.New()
		}
		out = append(out, r)
	}
	if len(out) > maxRules {
		f.Add("rules", "err.tooMany", "n", maxRules)
	}
	return out
}

func checkTags(list []string, f apperr.Fields) []string {
	out := []string{}
	for _, t := range list {
		if t = strings.TrimSpace(t); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) > maxTags || slices.ContainsFunc(out, func(t string) bool { return !valid.Text(t, 1, 64) }) {
		f.Add("tags", "err.value")
	}
	return out
}

func encode(v any) string {
	raw, _ := json.Marshal(v) // plain values always encode
	return string(raw)
}

func (s *Service) audit(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, r db.Source, diff map[string]audit.Change) error {
	params := map[string]any{"kind": r.Kind}
	if r.ProjectID != nil {
		params["project"] = *r.ProjectID
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "source", TargetID: r.ID, TargetName: r.Name, Params: params, Diff: diff,
	})
}

// findSource reads a source that the caller may change.
func findSource(ctx context.Context, q *db.Queries, m *core.Membership, sourceID string) (db.Source, error) {
	r, err := q.GetSource(ctx, db.GetSourceParams{OrgID: m.Org.ID, ID: sourceID})
	if meta.NotFound(err) || err == nil && !mayIn(m, r.ProjectID, authz.Read) {
		return r, apperr.NotFound()
	}
	if err == nil && !mayIn(m, r.ProjectID, authz.Write) {
		err = apperr.Forbidden("sources:write")
	}
	return r, err
}

func knownProject(ctx context.Context, q *db.Queries, org, project string) error {
	_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: org, ID: project})
	if meta.NotFound(err) {
		return apperr.Field("project", "err.value")
	}
	return err
}

func (s *Service) changed(org string, syslog, scrape bool) {
	s.gate.ForgetSources(org)
	if syslog {
		s.gate.ForgetSenders()
	}
	if scrape {
		s.gate.WakeScrapes()
	}
	s.publish(org)
}

// UpdateSource changes a source: binds it, renames, pauses, filters.
func (s *Service) UpdateSource(ctx context.Context, who *core.Identity, m *core.Membership, version int64, sourceID string, in Patch) (Source, error) {
	var kind string
	var from *string
	moved := false
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := findSource(ctx, q, m, sourceID)
		if err != nil {
			return err
		}
		if version != 0 && version != r.VersionN {
			return apperr.Stale()
		}
		kind = r.Kind
		set := db.UpdateSourceParams{
			ProjectID: r.ProjectID, Name: r.Name, Tags: r.Tags, Rules: r.Rules, Senders: r.Senders, PausedAt: r.PausedAt, UpdatedAt: s.Now().UnixMilli(), OrgID: r.OrgID, ID: r.ID,
		}
		diff := map[string]audit.Change{}
		f := apperr.Fields{}
		switch {
		case in.Unbind:
			if !mayIn(m, nil, authz.Write) {
				return apperr.Forbidden("sources:write")
			}
			set.ProjectID = nil
		case in.Project != nil:
			if err := knownProject(ctx, q, m.Org.ID, *in.Project); err != nil {
				return err
			}
			if !mayIn(m, in.Project, authz.Write) {
				return apperr.Forbidden("sources:write")
			}
			set.ProjectID = in.Project
		}
		if old, now := textOf(r.ProjectID), textOf(set.ProjectID); old != now {
			from, moved = r.ProjectID, true
			diff["project"] = audit.Change{From: old, To: now}
		}
		if in.Name != nil {
			name := strings.Join(strings.Fields(*in.Name), " ")
			if !valid.Text(name, 1, sourceName) {
				f.Add("name", "err.name", "n", sourceName)
			}
			if name != r.Name {
				diff["name"] = audit.Change{From: r.Name, To: name}
			}
			set.Name = name
		}
		if in.Tags != nil {
			set.Tags = encode(checkTags(*in.Tags, f))
		}
		if in.Rules != nil {
			set.Rules = encode(checkRules(*in.Rules, f))
			if set.Rules != r.Rules {
				diff["rules"] = audit.Change{From: r.Rules, To: set.Rules}
			}
		}
		if in.Senders != nil {
			if r.Kind != ingest.KindSyslog {
				f.Add("senders", "err.value")
			}
			set.Senders = encode(checkSenders(*in.Senders, f))
		}
		if in.Paused != nil && *in.Paused != (r.PausedAt != nil) {
			set.PausedAt = nil
			if *in.Paused {
				at := s.Now().UnixMilli()
				set.PausedAt = &at
			}
			diff["paused"] = audit.Change{From: r.PausedAt != nil, To: *in.Paused}
		}
		if in.Scrape != nil {
			if r.Kind != ingest.KindScrape {
				f.Add("scrape", "err.value")
			} else {
				in.Scrape.check(f)
			}
		}
		if err := f.Err(); err != nil {
			return err
		}
		if in.Scrape != nil {
			if err := s.putTarget(ctx, q, m, r.ID, in.Scrape); err != nil {
				return err
			}
			diff["scrape"] = audit.Change{To: in.Scrape.URL}
			if in.Scrape.Host != "" {
				diff["host"] = audit.Change{To: in.Scrape.Host}
			}
		}
		if r.Kind == ingest.KindSyslog && set.Senders != r.Senders {
			if err := s.maySend(ctx, q, who, m, r.ID, set.Senders); err != nil {
				return err
			}
		}
		if err := q.UpdateSource(ctx, set); err != nil {
			return err
		}
		if r.Kind == ingest.KindSyslog && set.Senders != r.Senders {
			if err := s.dropCovered(ctx, q, m.Org.ID, r.ID, set.Senders); err != nil {
				return err
			}
		}
		r.ProjectID, r.Name = set.ProjectID, set.Name
		return s.audit(ctx, q, who, m, audit.UpdateSource, r, diff)
	})
	if err != nil {
		return Source{}, err
	}
	s.changed(m.Org.ID, kind == ingest.KindSyslog, kind == ingest.KindScrape)
	if moved {
		s.EndSeries(ctx, m.Org.ID, from, ingest.SourceLabel, sourceID)
	}
	return s.GetSource(ctx, m, sourceID)
}

func textOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// onHost finds the host whose agent has to read a target, and the container on it.
func (s *Service) onHost(ctx context.Context, q *db.Queries, m *core.Membership, old db.ScrapeTarget, in *ScrapeInput) (*string, error) {
	h, err := q.GetHostByName(ctx, db.GetHostByNameParams{OrgID: m.Org.ID, Name: in.Host})
	if meta.NotFound(err) {
		return nil, apperr.Field("scrape.host", "err.value")
	}
	if err != nil {
		return nil, err
	}
	// The agent can reach what nobody outside of the host can. So the caller needs the right on
	// sources of the project of the host, not only of the source.
	if !mayIn(m, h.ProjectID, authz.Write) {
		return nil, apperr.Forbidden("sources:write")
	}
	same := textOf(old.HostID) == h.ID
	switch {
	case h.Scrape == agentproto.ScrapeOff && !same:
		return nil, apperr.Field("scrape.host", "sources.err.hostOff")
	case h.Scrape == "" && !same:
		return nil, apperr.Field("scrape.host", "sources.err.hostOld")
	case in.Type != "" && h.Programs == "" && !same:
		return nil, apperr.Field("scrape.host", "sources.err.hostOld")
	case in.Type != "" && !slices.Contains(strings.Split(h.Programs, ","), in.Type) && !same:
		return nil, apperr.Field("scrape.host", "sources.err.noExporter")
	case in.Container == "":
		return &h.ID, nil
	}
	if !same || in.Container != old.Container {
		list, err := q.ListHostContainers(ctx, db.ListHostContainersParams{OrgID: m.Org.ID, HostID: h.ID})
		if err != nil {
			return nil, err
		}
		group := ""
		for _, c := range list {
			own := agentproto.GroupOf(c.Name, c.ComposeProject, c.ComposeService)
			if c.RemovedAt == nil && (c.Name == in.Container || own == in.Container) {
				group = own
				break
			}
		}
		if group == "" {
			return nil, apperr.Field("scrape.container", "err.value")
		}
		in.Container = group
	}
	u, err := url.Parse(in.URL)
	if err != nil {
		return nil, apperr.Field("scrape.url", "sources.err.url")
	}
	u.Host = ingest.TargetHost(in.Container) + ":" + cmp.Or(u.Port(), programs.PortOf(u.Scheme))
	in.URL = u.String()
	return &h.ID, nil
}

// putTarget saves where a target is read. A secret without a value keeps the saved one.
func (s *Service) putTarget(ctx context.Context, q *db.Queries, m *core.Membership, sourceID string, in *ScrapeInput) error {
	org := m.Org.ID
	old, err := q.GetScrapeTarget(ctx, db.GetScrapeTargetParams{OrgID: org, SourceID: sourceID})
	if err != nil && !meta.NotFound(err) {
		return err
	}
	set := db.PutScrapeTargetParams{OrgID: org, SourceID: sourceID, IntervalS: in.IntervalS, TimeoutS: in.TimeoutS, Auth: in.Auth, Username: in.Username, Type: in.Type, Tls: in.TLS, SecretFile: in.SecretFile}
	switch {
	case old.Labeled: // the labels decide what to read, people only how
		set.HostID, set.Container, set.Labeled, in.URL = old.HostID, old.Container, true, old.Url
	case in.Host != "":
		if set.HostID, err = s.onHost(ctx, q, m, old, in); err != nil {
			return err
		}
		set.Container = in.Container
	}
	set.Url = in.URL
	switch {
	case in.Auth == "none":
		set.Username = ""
	case in.SecretFile != "":
	case in.Secret != "":
		set.Secret, set.SecretLast4 = s.Core.Keys.Seal(ingest.TargetAAD(sourceID), in.Secret), crypto.Last4(in.Secret)
	case !old.Secret.IsZero() && (!sameServer(old.Url, in.URL) || textOf(old.HostID) != textOf(set.HostID) || old.Container != set.Container || old.Tls && !set.Tls):
		// Somebody who may change the source but does not know the secret must not be able to have
		// it sent to a server of their own.
		return apperr.Field("scrape.secret", "sources.err.secretAgain")
	default:
		set.Secret, set.SecretLast4 = old.Secret, old.SecretLast4
	}
	return q.PutScrapeTarget(ctx, set)
}

func sameServer(a, b string) bool {
	x, err1 := url.Parse(a)
	y, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

// networks reads a stored list of senders.
func networks(raw string) (out []netip.Prefix, err error) {
	return out, json.Unmarshal([]byte(raw), &out)
}

// Networks wider than these belong to the whole organization, not to one project.
const wide4, wide6 = 24, 64

// maySend checks that the caller may have the lines of these senders. All organizations share one
// port, and syslog knows nothing but the address of the sender, so a new source could take the
// lines of others away.
func (s *Service) maySend(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, keep, senders string) error {
	nets, err := networks(senders)
	if err != nil {
		return err
	}
	hub, err := s.HubOwner(ctx, who)
	if err != nil {
		return err
	}
	first, err := q.FirstOrg(ctx)
	if err != nil {
		return err
	}
	if first != m.Org.ID && hub == nil {
		return apperr.Field("senders", "sources.err.sendersHub")
	}
	if !mayIn(m, nil, authz.Write) && slices.ContainsFunc(nets, func(p netip.Prefix) bool {
		return p.Addr().Is4() && p.Bits() < wide4 || p.Addr().Is6() && p.Bits() < wide6
	}) {
		return apperr.Field("senders", "sources.err.sendersWide")
	}
	rows, err := q.ListSyslogSenders(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID == keep || r.OrgID == m.Org.ID && mayIn(m, r.ProjectID, authz.Write) || r.OrgID != m.Org.ID && hub != nil {
			continue
		}
		theirs, err := networks(r.Senders)
		if err != nil {
			return err
		}
		if ip, err := netip.ParseAddr(strings.TrimPrefix(r.Identity, "ip:")); err == nil {
			theirs = append(theirs, netip.PrefixFrom(ip, ip.BitLen()))
		}
		for _, p := range theirs {
			if slices.ContainsFunc(nets, p.Overlaps) {
				return apperr.Field("senders", "sources.err.sendersTaken", "net", p.String())
			}
		}
	}
	return nil
}

// dropCovered deletes unknown syslog sources whose address now belongs to a source: their
// earlier lines stay where they are.
func (s *Service) dropCovered(ctx context.Context, q *db.Queries, org, keep, senders string) error {
	nets, err := networks(senders)
	if err != nil {
		return err
	}
	rows, err := q.ListSources(ctx, org)
	if err != nil {
		return err
	}
	for _, r := range rows {
		ip, ok := strings.CutPrefix(r.Source.Identity, "ip:")
		if r.Source.Kind != ingest.KindSyslog || r.Source.ID == keep || r.Source.ProjectID != nil || !ok {
			continue
		}
		a, err := netip.ParseAddr(ip)
		if err == nil && slices.ContainsFunc(nets, func(p netip.Prefix) bool { return p.Contains(a) }) {
			if err := q.DeleteSource(ctx, db.DeleteSourceParams{OrgID: org, ID: r.Source.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// SourceInput is a source that the hub or an agent reads (scrape) or a syslog sender with a known address.
type SourceInput struct {
	Kind    string       `json:"kind" enum:"scrape,syslog"`
	Name    string       `json:"name" maxLength:"80" description:"Scrape: the label job"`
	Project string       `json:"project"`
	Tags    []string     `json:"tags,omitempty"`
	Scrape  *ScrapeInput `json:"scrape,omitempty"`
	Senders []string     `json:"senders,omitempty" description:"Syslog: addresses or networks of the senders"`
}

// AddSource adds a source of scrape or syslog.
func (s *Service) AddSource(ctx context.Context, who *core.Identity, m *core.Membership, in SourceInput) (Source, error) {
	f := apperr.Fields{}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if !valid.Text(in.Name, 1, sourceName) {
		f.Add("name", "err.name", "n", sourceName)
	}
	tags := checkTags(in.Tags, f)
	senders := []string{}
	switch in.Kind {
	case ingest.KindScrape:
		if in.Scrape == nil {
			in.Scrape = &ScrapeInput{}
		}
		in.Scrape.check(f)
	case ingest.KindSyslog:
		if senders = checkSenders(in.Senders, f); len(senders) == 0 {
			f.Add("senders", "sources.err.senders")
		}
	default:
		f.Add("kind", "err.value")
	}
	if err := f.Err(); err != nil {
		return Source{}, err
	}
	if !mayIn(m, &in.Project, authz.Write) {
		return Source{}, apperr.Forbidden("sources:write")
	}
	sourceID, now := id.New(), s.Now().UnixMilli()
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		if n, err := q.CountManualSources(ctx, m.Org.ID); err != nil {
			return err
		} else if n >= maxManual {
			return apperr.Field("name", "err.tooMany", "n", maxManual)
		}
		if in.Kind == ingest.KindSyslog {
			if err := s.maySend(ctx, q, who, m, sourceID, encode(senders)); err != nil {
				return err
			}
		}
		row := db.CreateSourceParams{
			OrgID: m.Org.ID, ID: sourceID, ProjectID: &in.Project, Kind: in.Kind, Identity: "id:" + sourceID, Name: in.Name, Tags: encode(tags), Resource: "{}",
			Senders: encode(senders), CreatedAt: now, UpdatedAt: now, Transport: "UDP/TCP",
		}
		if in.Kind == ingest.KindScrape {
			row.Transport, row.Addr, row.Resource = transportOf(in.Scrape), hostOf(in.Scrape.URL), encode(map[string]string{"job": in.Name, "instance": hostOf(in.Scrape.URL)})
		}
		if err := q.CreateSource(ctx, row); err != nil {
			return err
		}
		if in.Kind == ingest.KindScrape {
			if err := s.putTarget(ctx, q, m, sourceID, in.Scrape); err != nil {
				return err
			}
		} else if err := s.dropCovered(ctx, q, m.Org.ID, sourceID, row.Senders); err != nil {
			return err
		}
		r, err := q.GetSource(ctx, db.GetSourceParams{OrgID: m.Org.ID, ID: sourceID})
		if err != nil {
			return err
		}
		return s.audit(ctx, q, who, m, audit.CreateSource, r, nil)
	})
	if err != nil {
		return Source{}, err
	}
	s.changed(m.Org.ID, in.Kind == ingest.KindSyslog, in.Kind == ingest.KindScrape)
	return s.GetSource(ctx, m, sourceID)
}

// transportOf is the protocol of a target, as people call it.
func transportOf(in *ScrapeInput) string {
	if t := programs.Find(in.Type); t != nil && t.Scheme != "http" {
		return t.Label
	}
	return "HTTP"
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Host
}

// Reject stops accepting the data of a source: it leaves the list, and comes back when restored.
func (s *Service) Reject(ctx context.Context, who *core.Identity, m *core.Membership, sourceID string) error {
	var kind string
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := findSource(ctx, q, m, sourceID)
		if err != nil {
			return err
		}
		kind = r.Kind
		now := s.Now().UnixMilli()
		if err := q.SetSourceRejected(ctx, db.SetSourceRejectedParams{RejectedAt: &now, UpdatedAt: now, OrgID: m.Org.ID, ID: sourceID}); err != nil {
			return err
		}
		return s.audit(ctx, q, who, m, audit.RejectSource, r, nil)
	})
	if err == nil {
		s.changed(m.Org.ID, false, kind == ingest.KindScrape)
	}
	return err
}

// RestoreRejected accepts the data of all rejected sources again.
func (s *Service) RestoreRejected(ctx context.Context, who *core.Identity, m *core.Membership) error {
	if !mayIn(m, nil, authz.Write) {
		return apperr.Forbidden("sources:write")
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		n, err := q.RestoreRejectedSources(ctx, db.RestoreRejectedSourcesParams{UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID})
		if err != nil || n == 0 {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.RestoreSources, TargetKind: "org", TargetID: m.Org.ID, TargetName: m.Org.Name})
	})
	if err == nil {
		s.changed(m.Org.ID, false, true)
	}
	return err
}

// RemoveSource removes a source. Its data lives until its retention ends. A program that keeps sending
// appears again as a new source.
func (s *Service) RemoveSource(ctx context.Context, who *core.Identity, m *core.Membership, sourceID string) error {
	var kind string
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := findSource(ctx, q, m, sourceID)
		if err != nil {
			return err
		}
		kind = r.Kind
		if err := q.DeleteSource(ctx, db.DeleteSourceParams{OrgID: m.Org.ID, ID: sourceID}); err != nil {
			return err
		}
		return s.audit(ctx, q, who, m, audit.RemoveSource, r, nil)
	})
	if err == nil {
		s.changed(m.Org.ID, kind == ingest.KindSyslog, kind == ingest.KindScrape)
	}
	return err
}

// Scrape reads a target of a source now.
func (s *Service) Scrape(ctx context.Context, m *core.Membership, lang i18n.Lang, sourceID string) (ingest.ScrapeResult, error) {
	src, err := s.GetSource(ctx, m, sourceID)
	if err != nil {
		return ingest.ScrapeResult{}, err
	}
	if src.Scrape == nil {
		return ingest.ScrapeResult{}, apperr.NotFound()
	}
	if src.Scrape.Host != "" { // its agent comes by itself, the hub cannot call it
		return ingest.ScrapeResult{}, apperr.Field("scrape.host", "err.value")
	}
	if !mayIn(m, src.Project, authz.Write) {
		return ingest.ScrapeResult{}, apperr.Forbidden("sources:write")
	}
	if after, ok := s.tests.Take(m.Org.ID); !ok {
		return ingest.ScrapeResult{}, apperr.TooMany(after)
	}
	t, err := s.target(ctx, m.Org.ID, src)
	if err != nil {
		return ingest.ScrapeResult{}, err
	}
	res, err := s.gate.ScrapeNow(ctx, t, lang)
	s.publish(m.Org.ID)
	return res, err
}

func (s *Service) target(ctx context.Context, org string, src Source) (ingest.Target, error) {
	row, err := s.Store.Read().GetScrapeTarget(ctx, db.GetScrapeTargetParams{OrgID: org, SourceID: src.ID})
	if err != nil {
		return ingest.Target{}, err
	}
	t := ingest.Target{
		Org: org, Source: src.ID, Name: src.Name, URL: row.Url, Auth: row.Auth, User: row.Username,
		Interval: time.Duration(row.IntervalS) * time.Second, Timeout: time.Duration(row.TimeoutS) * time.Second,
	}
	if !row.Secret.IsZero() {
		t.Secret, err = s.Core.Keys.Open(ingest.TargetAAD(src.ID), row.Secret)
	}
	return t, err
}

// CheckInput is a target to try before it is saved.
type CheckInput struct {
	Name    string      `json:"name,omitempty"`
	Project string      `json:"project"`
	Scrape  ScrapeInput `json:"scrape"`
}

// Check reads a target once without saving anything.
func (s *Service) Check(ctx context.Context, m *core.Membership, lang i18n.Lang, in CheckInput) (ingest.ScrapeResult, error) {
	f := apperr.Fields{}
	in.Scrape.check(f)
	if in.Scrape.Host != "" {
		f.Add("scrape.host", "err.value")
	}
	if err := f.Err(); err != nil {
		return ingest.ScrapeResult{}, err
	}
	if !mayIn(m, &in.Project, authz.Write) && !mayIn(m, nil, authz.Write) {
		return ingest.ScrapeResult{}, apperr.Forbidden("sources:write")
	}
	if after, ok := s.tests.Take(m.Org.ID); !ok {
		return ingest.ScrapeResult{}, apperr.TooMany(after)
	}
	return s.gate.CheckTarget(ctx, ingest.Target{
		Org: m.Org.ID, Name: cmp.Or(in.Name, "check"), URL: in.Scrape.URL, Auth: in.Scrape.Auth, User: in.Scrape.Username, Secret: in.Scrape.Secret,
		Interval: time.Duration(in.Scrape.IntervalS) * time.Second, Timeout: time.Duration(in.Scrape.TimeoutS) * time.Second,
	}, lang), nil
}

// Settings are the settings of sources of an organization.
type Settings struct {
	// SyslogHere is true for the organization that gets the lines of unknown senders: the first one
	// of the hub.
	SyslogHere    bool `json:"syslogHere" description:"Syslog from unknown addresses comes to this organization"`
	SyslogUnknown bool `json:"syslogUnknown" description:"Accept syslog from unknown addresses as unknown sources"`
}

// GetSettings reads the settings.
func (s *Service) GetSettings(ctx context.Context, m *core.Membership) (Settings, error) {
	if !anywhere(m, authz.Read) {
		return Settings{}, apperr.Forbidden("sources:read")
	}
	row, err := s.Store.Read().SyslogOrg(ctx)
	if err != nil && !meta.NotFound(err) {
		return Settings{}, err
	}
	return Settings{SyslogHere: row.ID == m.Org.ID, SyslogUnknown: row.ID == m.Org.ID && row.SyslogUnknown}, nil
}

// SetSyslogUnknown turns on or off syslog from unknown addresses.
func (s *Service) SetSyslogUnknown(ctx context.Context, who *core.Identity, m *core.Membership, on bool) (Settings, error) {
	if !mayIn(m, nil, authz.Write) {
		return Settings{}, apperr.Forbidden("sources:write")
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return errors.Join(q.SetSyslogUnknown(ctx, db.SetSyslogUnknownParams{SyslogUnknown: on, ID: m.Org.ID}),
			audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.SourcesSettings, TargetKind: "org", TargetID: m.Org.ID, TargetName: m.Org.Name,
				Diff: map[string]audit.Change{"syslogUnknown": {To: on}}}))
	}); err != nil {
		return Settings{}, err
	}
	s.gate.ForgetSenders()
	return s.GetSettings(ctx, m)
}
