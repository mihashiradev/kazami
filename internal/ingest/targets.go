package ingest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// kindTarget is the kind in sourceKey of a source that an agent reads.
const kindTarget = "target"

const (
	labeledPrefix   = "label:" // of the identity of a source that comes from labels of a container
	labeledInterval = 15
	labeledTimeout  = 10
	maxTargetDetail = 200
	// waiting is for how long after a change a person may be looking at the first reading.
	waiting = 10 * time.Minute
)

// TargetHost is the name of a target in its address: only people see it, the agent finds the
// container itself.
func TargetHost(group string) string {
	return group[strings.LastIndex(group, agentproto.ServiceSeparator)+1:]
}

// labeledTarget is what the labels of a container ask for.
type labeledTarget struct{ group, url string }

// labeled reads the labels of the containers of a host. The first container of a service decides.
func labeled(list []*agentproto.Container) []labeledTarget {
	var out []labeledTarget
	for _, c := range list {
		if c.GetScrapePort() == 0 || c.GetScrapePort() > 65535 {
			continue
		}
		group := agentproto.GroupOf(c.GetName(), c.GetComposeProject(), c.GetComposeService())
		if group == "" || !utf8.ValidString(group) || len(group) > 300 || slices.ContainsFunc(out, func(t labeledTarget) bool { return t.group == group }) {
			continue
		}
		path, query, _ := strings.Cut(cmp.Or(c.GetScrapePath(), agentproto.ScrapePath), "?")
		u := url.URL{Scheme: "http", Host: fmt.Sprintf("%s:%d", TargetHost(group), c.GetScrapePort()), Path: "/" + strings.TrimLeft(path, "/"), RawQuery: query}
		if text := u.String(); len(text) <= 1000 {
			out = append(out, labeledTarget{group, text})
		}
	}
	return out
}

// hostTargets saves how the targets of a host answer, makes sources for the containers whose labels
// ask for it, and returns what the agent has to read.
// soon means that a person is waiting for the first reading of a target.
func (s *Service) hostTargets(ctx context.Context, k *key, place hosts.Place, in *agentproto.Report) (out []*agentproto.ScrapeTarget, soon bool, warnings []string, err error) {
	hostID := in.GetHostId()
	if in.GetAgent().GetScrape() != agentproto.ScrapeOn {
		return nil, false, nil, nil
	}
	mine := db.ListHostTargetsParams{OrgID: k.org, HostID: &hostID}
	asked := labeled(in.GetContainers())
	news, full := false, false
	save := func(q *db.Queries) error {
		news, full = false, false
		rows, err := q.ListHostTargets(ctx, mine)
		if err != nil {
			return err
		}
		for _, t := range asked {
			i := slices.IndexFunc(rows, func(r db.ListHostTargetsRow) bool { return r.Identity == labeledIdentity(hostID, t.group) })
			switch {
			case i < 0:
				err := s.addLabeled(ctx, q, k.org, place.Project, hostID, t)
				if errors.Is(err, errTooManySources) {
					full = true
					continue
				}
				if err != nil {
					return err
				}
				news = true
			case rows[i].ScrapeTarget.Url != t.url:
				news = true
				if err := q.SetTargetURL(ctx, db.SetTargetURLParams{Url: t.url, OrgID: k.org, SourceID: rows[i].ScrapeTarget.SourceID}); err != nil {
					return err
				}
			}
		}
		for _, one := range in.GetScrapes() {
			i := slices.IndexFunc(rows, func(r db.ListHostTargetsRow) bool { return r.ScrapeTarget.SourceID == one.GetId() })
			if i < 0 {
				continue // it was deleted or moved a moment ago
			}
			old := rows[i].ScrapeTarget
			at := min(one.GetAtMs(), s.Now().UnixMilli()) // the clock of the machine may be fast
			if at <= 0 || old.LastAt != nil && at <= *old.LastAt {
				continue
			}
			set := db.SetScrapeResultParams{
				LastAt: &at, LastMs: one.GetDurationMs(), LastSamples: int64(one.GetSamples()), LastError: clip(strings.ToValidUTF8(one.GetDetail(), ""), maxTargetDetail),
				LastCode: clip(strings.ToValidUTF8(one.GetCode(), ""), maxTargetDetail), OrgID: k.org, SourceID: old.SourceID,
			}
			news = news || old.LastAt == nil || old.LastCode != set.LastCode
			if err := q.SetScrapeResult(ctx, set); err != nil {
				return err
			}
		}
		return nil
	}
	if len(asked)+len(in.GetScrapes()) > 0 {
		if err := s.Store.Tx(ctx, save); err != nil {
			return nil, false, nil, err
		}
	}
	if full {
		warnings = append(warnings, "some containers with the label kazami.scrape.port are not read: "+errTooManySources.Error())
	}
	if news {
		s.publish(k.org)
	}
	rows, err := s.Store.Read().ListHostTargets(ctx, mine)
	if err != nil {
		return nil, false, nil, err
	}
	fresh := s.Now().Add(-waiting).UnixMilli()
	for _, r := range rows {
		t := r.ScrapeTarget
		// Labels are the permission of the owner: without them nothing is read.
		if r.PausedAt != nil || r.RejectedAt != nil || t.Labeled && !slices.ContainsFunc(asked, func(a labeledTarget) bool { return a.group == t.Container }) {
			continue
		}
		if t.Type != "" && !slices.Contains(in.GetAgent().GetTypes(), t.Type) {
			continue // the agent would take it for an address with metrics
		}
		soon = soon || !t.Labeled && r.UpdatedAt > fresh && (t.LastAt == nil || t.LastCode != "")
		one := &agentproto.ScrapeTarget{
			Id: t.SourceID, Name: r.Name, Url: t.Url, Container: t.Container, IntervalS: uint32(t.IntervalS), TimeoutS: uint32(t.TimeoutS), Auth: t.Auth, Username: t.Username, //nolint:gosec // checked before they are saved
			Type: t.Type, Tls: t.Tls, SecretFile: t.SecretFile,
		}
		if !t.Secret.IsZero() {
			if one.Secret, err = s.Keys.Open(TargetAAD(t.SourceID), t.Secret); err != nil {
				return nil, false, nil, err
			}
		}
		out = append(out, one)
	}
	return out, soon, warnings, nil
}

func labeledIdentity(hostID, group string) string { return labeledPrefix + hostID + ":" + group }

// addLabeled makes a source for a container that asks for it. It belongs to the project of its host.
func (s *Service) addLabeled(ctx context.Context, q *db.Queries, org, project, hostID string, t labeledTarget) error {
	n, err := q.CountSources(ctx, org)
	if err != nil {
		return err
	}
	if n >= maxSources {
		return errTooManySources
	}
	name, now := clip(TargetHost(t.group), maxSource), s.Now().UnixMilli()
	u, err := url.Parse(t.url)
	if err != nil {
		return nil // a name that cannot be a part of an address
	}
	resource, err := json.Marshal(map[string]string{"job": name})
	if err != nil {
		return err
	}
	row := db.CreateSourceParams{
		OrgID: org, ID: id.New(), Kind: KindScrape, Identity: labeledIdentity(hostID, t.group), Name: name, Tags: "[]", Transport: "HTTP", Addr: u.Host,
		Resource: string(resource), Senders: "[]", CreatedAt: now, UpdatedAt: now,
	}
	if project != "" {
		row.ProjectID = &project
	}
	return errors.Join(q.CreateSource(ctx, row), q.PutScrapeTarget(ctx, db.PutScrapeTargetParams{
		OrgID: org, SourceID: row.ID, Url: t.url, IntervalS: labeledInterval, TimeoutS: labeledTimeout, Auth: "none", HostID: &hostID, Container: t.group, Labeled: true,
	}))
}

// writeTarget writes what an agent has read from a target. Data of a source that is not there any
// more, or that belongs to another host, is dropped: the agent has not heard about the change yet.
func (s *Service) writeTarget(ctx context.Context, k *key, hostID, sourceID string, b Batch) error {
	at := sourceKey{k.org, kindTarget, sourceID + "@" + hostID}
	s.src.mu.Lock()
	src, round := s.src.byKey[at], s.src.round
	s.src.mu.Unlock()
	if src == nil || !s.Now().Before(src.until) {
		row, err := s.Store.Read().FindHostTarget(ctx, db.FindHostTargetParams{OrgID: k.org, SourceID: sourceID, HostID: &hostID})
		if meta.NotFound(err) {
			s.count("scrape", k, 0, nil)
			return nil
		}
		if err != nil {
			return busy(err)
		}
		if src, err = sourceOfRow(row.Source, row.StoreID, s.Now()); err != nil {
			return err
		}
		s.src.mu.Lock()
		if s.src.round == round {
			s.src.byKey[at] = src
		}
		s.src.mu.Unlock()
	}
	// What the hub refuses is seen on the page of the source. The host has done nothing wrong.
	_, err := s.writeSource(ctx, "scrape", k, src, b, Seen{})
	return err
}
