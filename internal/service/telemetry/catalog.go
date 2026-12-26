package telemetry

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const maxCatalog = 10_000

// Metric is a line of the catalog.
type Metric struct {
	Name   string `json:"name"`
	Type   string `json:"type" enum:"counter,gauge,histogram,gaugehistogram,summary,info,stateset,unknown"`
	Unit   string `json:"unit" description:"As in kazami.unit of an answer"`
	Help   string `json:"help" description:"Description from the program that sends the metric"`
	Series int    `json:"series" description:"Active series, 0 if the metric was not sent in the last hours"`
}

// Catalog lists the metrics that have data in a period.
func (s *Service) Catalog(ctx context.Context, m *core.Membership, in List) (out []Metric, cut bool, err error) {
	about, err := s.descriptions(ctx, m)
	if err != nil {
		return nil, false, err
	}
	out = []Metric{}
	err = s.lists(ctx, m, in, func(src []metrics.Source, sel [][]*labels.Matcher, from, to time.Time) error {
		names, err := s.engine.LabelValues(ctx, src, model.MetricNameLabel, sel, from, to)
		if err != nil {
			return err
		}
		active := map[string]int{}
		for _, one := range src {
			counts, err := one.Store.CountByName(ctx)
			if err != nil {
				return err
			}
			for name, n := range counts {
				active[name] += n
			}
		}
		if len(names) > maxCatalog {
			names, cut = names[:maxCatalog], true
		}
		for _, name := range names {
			one := Metric{Name: name, Type: "unknown", Unit: metrics.NameUnit(name), Series: active[name]}
			if d, ok := describe(about, name); ok {
				one.Type, one.Help = d.Type, d.Help
			}
			if one.Type == "unknown" {
				one.Type = guess(name)
			}
			out = append(out, one)
		}
		return nil
	})
	return out, cut, err
}

// describe finds a description. The parts of a histogram are described under its own name.
func describe(about map[string]db.MetricMetadatum, name string) (db.MetricMetadatum, bool) {
	if d, ok := about[name]; ok {
		return d, true
	}
	for _, suffix := range []string{"_bucket", "_sum", "_count", "_total"} {
		if base, ok := strings.CutSuffix(name, suffix); ok {
			d, ok := about[base]
			return d, ok
		}
	}
	return db.MetricMetadatum{}, false
}

func guess(name string) string {
	switch {
	case strings.HasSuffix(name, "_total"):
		return "counter"
	case strings.HasSuffix(name, "_bucket"):
		return "histogram"
	}
	return "unknown"
}

func (s *Service) descriptions(ctx context.Context, m *core.Membership) (map[string]db.MetricMetadatum, error) {
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, err
	}
	out := map[string]db.MetricMetadatum{}
	for _, p := range places {
		rows, err := s.Store.Read().ListMetricMetadata(ctx, db.ListMetricMetadataParams{OrgID: p.key.Org, StoreID: p.key.Store})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if old, ok := out[r.Name]; !ok || old.UpdatedAt < r.UpdatedAt {
				out[r.Name] = r
			}
		}
	}
	return out, nil
}

// Description is a type and a text about a metric in the format of Prometheus.
type Description struct {
	Type string `json:"type"`
	Help string `json:"help"`
	Unit string `json:"unit"`
}

// Metadata lists descriptions, of one metric or of all.
func (s *Service) Metadata(ctx context.Context, m *core.Membership, metric string) (map[string][]Description, error) {
	about, err := s.descriptions(ctx, m)
	if err != nil {
		return nil, err
	}
	out := map[string][]Description{}
	for name, d := range about {
		if metric == "" || metric == name {
			out[name] = []Description{{d.Type, d.Help, d.Unit}}
		}
	}
	return out, nil
}

// Usage is the volume of data of a project.
type Usage struct {
	MetricsBytes  int64 `json:"metricsBytes"`
	LogsBytes     int64 `json:"logsBytes"`
	TracesBytes   int64 `json:"tracesBytes"`
	Series        int   `json:"series" description:"Active series"`
	Keys          int64 `json:"keys" description:"Working ingest keys"`
	Hosts         int64 `json:"hosts"`
	RetentionDays int64 `json:"retentionDays" description:"How long metrics live now, with the setting of the organization"`
	LogsDays      int64 `json:"logsRetentionDays" description:"The same for logs"`
	TracesDays    int64 `json:"tracesRetentionDays" description:"The same for traces, a project has no term of its own for them"`
}

// Usage measures the data of a project.
func (s *Service) Usage(ctx context.Context, m *core.Membership, projectID string) (out Usage, err error) {
	q := s.Store.Read()
	p, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: projectID})
	if meta.NotFound(err) {
		return out, apperr.NotFound()
	}
	if err != nil {
		return out, err
	}
	keep, err := q.GetProjectRetention(ctx, db.GetProjectRetentionParams{OrgID: m.Org.ID, StoreID: p.StoreID})
	if err != nil {
		return out, err
	}
	out.RetentionDays, out.LogsDays, out.TracesDays = keep.MetricsDays, keep.LogsDays, keep.TracesDays
	if out.Keys, err = q.CountProjectIngestKeys(ctx, db.CountProjectIngestKeysParams{OrgID: m.Org.ID, ProjectID: &p.ID}); err != nil {
		return out, err
	}
	if out.Hosts, err = q.CountProjectHosts(ctx, db.CountProjectHostsParams{OrgID: m.Org.ID, ProjectID: &p.ID}); err != nil {
		return out, err
	}
	key := manager.Key{Org: m.Org.ID, Store: p.StoreID}
	size, err := s.Stores.Size(key)
	if err != nil {
		return out, err
	}
	out.MetricsBytes, out.LogsBytes, out.TracesBytes = size.Metrics, size.Logs, size.Traces
	ref, err := s.Stores.Read(ctx, key)
	if errors.Is(err, manager.ErrNoData) || errors.Is(err, manager.ErrBroken) {
		return out, nil
	}
	if err != nil {
		return out, queryError("", err)
	}
	defer ref.Release()
	out.Series = ref.Series()
	return out, nil
}
