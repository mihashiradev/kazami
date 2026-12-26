package dashboards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

type options = map[string]any

func limits(warn, crit any) options { return options{"warn": warn, "crit": crit, "mode": "above"} }

// looks are the options that the wizard of the UI gives to a new widget.
var looks = map[string]options{
	"timeseries": {"style": "line", "legend": true, "unit": "auto", "decimals": "", "thresholds": limits("", ""), "color": nil},
	"stat":       {"reducer": "last", "sparkline": true, "unit": "auto", "decimals": "", "thresholds": limits("", ""), "color": nil},
	"gauge":      {"reducer": "last", "min": "", "max": "", "unit": "auto", "decimals": "", "thresholds": limits(80, 90)},
	"bargauge":   {"reducer": "last", "limit": 10, "sort": "desc", "unit": "auto", "decimals": "", "thresholds": limits("", ""), "color": nil},
	"table":      {"reducer": "last", "sparkline": true, "limit": 50, "unit": "auto", "decimals": "", "thresholds": limits("", "")},
	"statusgrid": {"reducer": "last", "unit": "auto", "decimals": "", "thresholds": limits(80, 90)},
	"alerts":     {"state": "all", "project": "all"},
	"logs":       {"host": "", "type": "", "levels": []string{"error", "warn"}, "text": "", "limit": 50},
}

func query(q ...Query) Data { return Data{Mode: modePromQL, Queries: q} }

func ready(metric, host, split, legend string) Data {
	return Data{Mode: modePreset, Preset: &presets.Widget{ID: metric, Project: varAll, Host: host, Split: split, By: "host", Legend: legend}}
}

const (
	hostVar   = "$host"
	hostName  = "{{host}}"
	container = "{{host}} · {{container}}"
)

// starters are the dashboards that a new organization gets. t finds a text by its key.
func starters(t func(key string) string) []DashboardInput {
	w := func(kind, title string, width, height int64, d Data, look options) Widget {
		o := maps.Clone(looks[kind])
		maps.Copy(o, look)
		return Widget{Type: kind, Title: t(title), W: width, H: height, Data: d, Options: o}
	}
	whole := options{"decimals": 0}
	list := []DashboardInput{
		{
			Title: t("hosts.title"), Description: t("hosts.description"), Icon: "activity", Color: "navy",
			Widgets: []Widget{
				w("stat", "online", 3, 2, ready("host_up", varAll, "sum", ""), whole),
				w("stat", "containersUp", 3, 2, ready("ctr_up", varAll, "sum", ""), whole),
				w("stat", "errors", 3, 2, query(Query{Expr: `(sum(rate(log_lines_total{level="error"}[$window])) or vector(0)) * 60`}), options{"unit": "none", "decimals": 1}),
				w("gauge", "maxCpu", 3, 2, ready("host_cpu", varAll, "max", ""), options{"thresholds": limits(75, 90)}),
				w("statusgrid", "cpuNow", 6, 3, ready("host_cpu", varAll, "series", hostName), options{"thresholds": limits(75, 90)}),
				w("alerts", "alerts", 6, 3, Data{Mode: "alerts"}, nil),
				w("timeseries", "cpu", 6, 4, ready("host_cpu", varAll, "series", hostName), nil),
				w("timeseries", "memory", 6, 4, ready("host_mem", varAll, "series", hostName), nil),
				w("bargauge", "disks", 6, 4, ready("host_disk", varAll, "series", "{{host}} {{mount}}"), options{"thresholds": limits(80, 90)}),
				w("timeseries", "network", 6, 4, ready("host_net", varAll, "series", hostName), options{"style": "area"}),
			},
		},
		{
			Title: t("host.title"), Description: t("host.description"), Icon: "server", Color: "teal",
			Variables: []Variable{{Name: "host", Label: t("host.title"), Source: "host"}},
			Widgets: []Widget{
				w("gauge", "cpu", 3, 3, ready("host_cpu", hostVar, "max", ""), options{"thresholds": limits(75, 90)}),
				w("gauge", "memory", 3, 3, ready("host_mem", hostVar, "max", ""), nil),
				w("bargauge", "disks", 6, 3, ready("host_disk", hostVar, "series", "{{mount}}"), options{"thresholds": limits(80, 90)}),
				w("timeseries", "containersCpu", 8, 4, ready("ctr_cpu", hostVar, "series", "{{container}}"), options{"style": "stacked"}),
				w("bargauge", "containersMemory", 4, 4, ready("ctr_mem", hostVar, "series", "{{container}}"), nil),
				w("timeseries", "load", 6, 3, query(Query{`host_load1{host=~"$host"}`, "load1"}, Query{`host_cpu_cores{host=~"$host"}`, t("cores")}), nil),
				w("logs", "hostLogs", 6, 3, Data{Mode: "logs"}, options{"host": hostVar}),
			},
		},
		{
			Title: t("containers.title"), Description: t("containers.description"), Icon: "container", Color: "purple",
			Widgets: []Widget{
				w("stat", "containersUp", 4, 2, ready("ctr_up", varAll, "sum", ""), whole),
				w("stat", "unhealthy", 4, 2, query(Query{Expr: `count(container_health_ok == 0) or vector(0)`}), options{"decimals": 0, "thresholds": limits(1, "")}),
				w("stat", "restarts", 4, 2, query(Query{Expr: `sum(increase(container_restarts_total[1h])) or vector(0)`}), options{"decimals": 0, "thresholds": limits(3, 10)}),
				w("timeseries", "containersCpu", 6, 4, ready("ctr_cpu", varAll, "series", container), nil),
				w("bargauge", "containersMemory", 6, 4, ready("ctr_mem", varAll, "series", container), nil),
				w("table", "ofLimit", 6, 4, ready("ctr_mem_limit", varAll, "series", container), options{"unit": "percent", "thresholds": limits(80, 95)}),
				w("logs", "containerLogs", 6, 4, Data{Mode: "logs"}, options{"type": "container"}),
			},
		},
	}
	for i := range list {
		in := &list[i]
		in.Tags = []string{}
		if in.Variables == nil {
			in.Variables = []Variable{}
		}
		for k := range in.Widgets {
			in.Widgets[k].ID = fmt.Sprintf("w%d", k+1)
		}
	}
	return list
}

// AddStarters gives an organization the starter dashboards in a language. It runs in the
// transaction that makes the organization.
func AddStarters(ctx context.Context, q *db.Queries, org string, lang i18n.Lang, by string, now int64) error {
	list := starters(func(key string) string { return i18n.T(lang, apperr.M("dashboards.starter."+key)) })
	var errs []error
	for i, in := range list {
		errs = append(errs, in.insert(ctx, q, org, id.New(), by, now+int64(len(list)-i)))
	}
	return errors.Join(errs...)
}

// Prepare gives the starter dashboards to the organizations that are older than dashboards.
func (s *Service) Prepare(ctx context.Context) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		list, err := q.ListOrgsWithoutDashboards(ctx)
		if err != nil {
			return err
		}
		for _, o := range list {
			if err := errors.Join(AddStarters(ctx, q, o.ID, i18n.Lang(o.Lang), "Kazami", s.Now().UnixMilli()), q.SetDashboardsReady(ctx, o.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Copy gives a new organization the common dashboards of another one.
func Copy(ctx context.Context, q *db.Queries, from, to string, now int64) error {
	rows, err := q.ListDashboards(ctx, from)
	if err != nil {
		return err
	}
	var errs []error
	for i, r := range rows {
		if r.ProjectID != nil {
			continue
		}
		at := now - int64(i) // the order stays
		errs = append(errs, q.CreateDashboard(ctx, db.CreateDashboardParams{
			OrgID: to, ID: id.New(), Title: r.Title, Description: r.Description, Tags: r.Tags, Icon: r.Icon, Color: r.Color, Variables: r.Variables, Widgets: withoutProjects(r.Widgets),
			CreatedBy: r.CreatedBy, CreatedAt: at, UpdatedAt: at,
		}))
	}
	return errors.Join(errs...)
}

// withoutProjects makes ready metrics look at all projects: the new organization has others.
func withoutProjects(raw string) string {
	var list []Widget
	if json.Unmarshal([]byte(raw), &list) != nil {
		return raw
	}
	for _, w := range list {
		if w.Data.Preset != nil {
			w.Data.Preset.Project = varAll
		}
		if _, ok := w.Options["project"]; ok {
			w.Options["project"] = varAll
		}
	}
	out, err := json.Marshal(list)
	if err != nil {
		return raw
	}
	return string(out)
}
