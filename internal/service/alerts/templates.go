package alerts

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/programs"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// TemplateInput turns ready rules on or off.
type TemplateInput struct {
	Project   *string  `json:"project" description:"The rules see only the data of this project; null means the whole organization"`
	Templates []string `json:"templates" description:"Names like postgres/down: a type and a rule of its description"`
	Enabled   bool     `json:"enabled"`
}

const maxTemplates = 50

// templateGroups keeps the hosts apart: programs of different hosts may have the same name.
const templateGroups = "by (project, job, host)"

// checkRules are about sites and other addresses. Every organization has them from the start.
var checkRules = []programs.Rule{
	{Key: "down", Expr: "probe_success", Op: "==", Threshold: 0, Severity: alerting.Critical},
	// Two weeks are enough to act. A certificate of six days would always have less, so its share of
	// time counts too.
	{Key: "cert", Expr: "(probe_ssl_earliest_cert_expiry - time()) / 86400 and probe_ssl_cert_left_percent < 25", Op: "<", Threshold: 14, Severity: alerting.Warning},
}

// clusterRules are about clusters. There is one for a kind of trouble and not for every service, and a
// service has one alert at a time: who has no place is not told to lack containers as well.
var clusterRules = []programs.Rule{
	{Key: "place", Expr: "cluster_service_waiting", Op: ">", Threshold: 0, ForS: 120, Severity: alerting.Critical},
	// Swarm often starts a container again on the same machine, and then the rule about restarts tells more.
	{Key: "crash", Expr: "cluster_service_failures unless on (project, service) increase(container_restarts_total[15m]) > 2", Op: ">", Threshold: 2, Severity: alerting.Critical},
	{Key: "image", Expr: "cluster_service_image_errors", Op: ">", Threshold: 0, ForS: 120, Severity: alerting.Critical},
	// An update that ends in this time is not a trouble. The rules about restarts and health tell more, and
	// a migration has the same text.
	{Key: "service", Expr: "cluster_service_replicas_desired - cluster_service_replicas_running unless cluster_service_waiting > 0 unless cluster_service_image_errors > 0 unless cluster_service_failures > 2 " +
		"unless on (project, service) increase(container_restarts_total[15m]) > 2 unless on (project, service) container_health_ok == 0", Op: ">", Threshold: 0, ForS: 300, Severity: alerting.Warning},
	{Key: "update", Expr: "cluster_service_update_stuck", Op: ">", Threshold: 0, ForS: 300, Severity: alerting.Warning},
	// A volume on the disk of a node is full when the disk is, and there is a rule about disks.
	{Key: "volume", Expr: `max by (project, cluster, namespace, volume) (cluster_volume_used_bytes{disk!="node"} / cluster_volume_capacity_bytes) * 100`, Op: ">", Threshold: 90, ForS: 300, Severity: alerting.Warning},
	{Key: "job", Expr: "cluster_job_failed", Op: ">", Threshold: 0, Severity: alerting.Warning},
	// If the agent on the machine is silent too, there is an alert about the host already.
	{Key: "node", Expr: "cluster_node_ready unless on (host) (host_up == 0)", Op: "==", Threshold: 0, ForS: 120, Severity: alerting.Critical},
}

// kubeRules are those that came with Kubernetes: who had clusters before gets only them.
var kubeRules = []string{"image", "update", "volume", "job"}

// ofHub are the ready rules that every organization has, by the first part of their names.
var ofHub = map[string][]programs.Rule{"check": checkRules, "cluster": clusterRules}

func ofChecks(template string) bool   { return strings.HasPrefix(template, "check/") }
func ofClusters(template string) bool { return strings.HasPrefix(template, "cluster/") }

// sleeps reports whether a rule has nothing to watch: the ready rules of checks and clusters go and
// come back together with them.
func (s *Service) sleeps(r db.AlertRule) bool { return s.off(r.Template) }

func (s *Service) off(template string) bool {
	return ofChecks(template) && !s.Checks.On() || ofClusters(template) && !s.Clusters.On()
}

// EndChecks closes the alerts about checks when they are turned off. Nobody is told that the
// addresses answer again, because nobody knows it. The history says why the alerts have ended.
func (s *Service) EndChecks(ctx context.Context, lang i18n.Lang) error {
	rows, err := s.Store.Read().ListAllChecks(ctx)
	if err != nil {
		return err
	}
	type address struct{ org, name, target string }
	known := map[address]bool{}
	for _, r := range rows {
		known[address{r.OrgID, r.Name, r.Target}] = true
	}
	// Rules that people have made may watch checks too.
	return s.endEverywhere(ctx, i18n.T(lang, apperr.M("checks.off")), func(org string, w *working, i *alerting.Instance) bool {
		return ofChecks(w.template) || known[address{org, i.Series["check"], i.Series["target"]}]
	})
}

// EndClusters does the same when clusters are turned off.
func (s *Service) EndClusters(ctx context.Context, lang i18n.Lang) error {
	rows, err := s.Store.Read().ListAllClusters(ctx)
	if err != nil {
		return err
	}
	kinds := map[[2]string]string{}
	for _, r := range rows {
		kinds[[2]string{r.OrgID, r.Name}] = r.Kind
	}
	return s.endEverywhere(ctx, i18n.T(lang, apperr.M("clusters.off")), func(org string, w *working, i *alerting.Instance) bool {
		kind := kinds[[2]string{org, i.Series["cluster"]}]
		// All metrics of a node of Kubernetes have the name of its cluster, and the host is still watched.
		return ofClusters(w.template) || kind != "" && (kind != agentproto.ClusterKubernetes || i.Series["host"] == "")
	})
}

func (s *Service) endEverywhere(ctx context.Context, note string, over func(string, *working, *alerting.Instance) bool) error {
	s.mu.Lock()
	orgs := slices.Collect(maps.Keys(s.orgs))
	s.mu.Unlock()
	errs := make([]error, 0, len(orgs))
	for _, org := range orgs {
		errs = append(errs, s.end(ctx, org, note, func(w *working, i *alerting.Instance) bool { return over(org, w, i) }))
	}
	return errors.Join(errs...)
}

// end closes alerts without waiting for their rules.
func (s *Service) end(ctx context.Context, org, note string, over func(*working, *alerting.Instance) bool) error {
	o, now := s.org(org), s.Now()
	o.mu.Lock()
	defer o.mu.Unlock()
	var save changes
	for _, w := range o.rules {
		for id, i := range w.alerts {
			if !over(w, i) {
				continue
			}
			save.gone = append(save.gone, id)
			if i.State == alerting.Firing {
				save.events = append(save.events, eventOf(org, w, i, EventResolved, now, "", note))
			}
		}
	}
	if len(save.gone) == 0 {
		return nil
	}
	if err := s.save(ctx, org, save); err != nil {
		return err
	}
	for _, w := range o.rules {
		for _, id := range save.gone {
			delete(w.alerts, id)
			delete(w.acks, id)
		}
	}
	s.publish(org)
	return s.notify.Forget(ctx, org, func(a alerting.Alert) bool { return slices.Contains(save.gone, a.ID) })
}

func templateOf(name string) (programs.Rule, bool) {
	kind, key, _ := strings.Cut(name, "/")
	if list := ofHub[kind]; list != nil {
		if i := slices.IndexFunc(list, func(r programs.Rule) bool { return r.Key == key }); i >= 0 {
			return list[i], true
		}
	}
	if t := programs.Find(kind); t != nil {
		if i := slices.IndexFunc(t.Rules, func(r programs.Rule) bool { return r.Key == key }); i >= 0 {
			return t.Rules[i], true
		}
	}
	return programs.Rule{}, false
}

// SetTemplates turns on or off the ready rules of types of programs. There is one rule for a project,
// however many programs of the type it has. A rule that people have changed stays as they made it.
func (s *Service) SetTemplates(ctx context.Context, who *core.Identity, m *core.Membership, in TemplateInput) ([]Rule, error) {
	if !may(m, textOf(in.Project), authz.Alerts, authz.Write) {
		return nil, forbidden(authz.Alerts, authz.Write)
	}
	slices.Sort(in.Templates)
	in.Templates = slices.Compact(in.Templates)
	if len(in.Templates) == 0 || len(in.Templates) > maxTemplates || slices.ContainsFunc(in.Templates, func(name string) bool { _, ok := templateOf(name); return !ok }) {
		return nil, apperr.Field("templates", "err.value")
	}
	ids := make([]string, len(in.Templates))
	var changed []string
	now, by := s.Now().UnixMilli(), who.Actor().Name
	if !s.Checks.On() && slices.ContainsFunc(in.Templates, ofChecks) {
		return nil, apperr.New(http.StatusConflict, "checks_off", "checks.err.off")
	}
	if !s.Clusters.On() && slices.ContainsFunc(in.Templates, ofClusters) {
		return nil, apperr.New(http.StatusConflict, "clusters_off", "clusters.err.off")
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		changed = nil
		if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		n, err := q.CountAlertRules(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		for i, name := range in.Templates {
			old, err := q.FindTemplateRule(ctx, db.FindTemplateRuleParams{OrgID: m.Org.ID, ProjectID: in.Project, Template: name})
			switch {
			case err == nil:
				ids[i] = old.ID
				if old.Enabled == in.Enabled {
					continue
				}
				if err := q.SetAlertRuleEnabled(ctx, db.SetAlertRuleEnabledParams{Enabled: in.Enabled, UpdatedAt: now, OrgID: m.Org.ID, ID: old.ID}); err != nil {
					return err
				}
				diff := map[string]audit.Change{"enabled": {From: old.Enabled, To: in.Enabled}}
				if err := s.auditOf(ctx, q, who, m, audit.UpdateRule, "rule", old.ID, old.Name, textOf(in.Project), diff); err != nil {
					return err
				}
				changed = append(changed, old.ID)
				continue
			case !meta.NotFound(err):
				return err
			case !in.Enabled:
				ids[i] = ""
				continue // there is nothing to turn off
			}
			if n++; n > maxRules {
				return apperr.Field("templates", "err.tooMany", "n", maxRules)
			}
			row := templateRow(name, who.Lang)
			row.OrgID, row.ID, row.ProjectID, row.CreatedBy, row.CreatedAt, row.UpdatedAt = m.Org.ID, id.New(), in.Project, by, now-int64(i), now // the order stays
			ids[i] = row.ID
			if err := q.CreateAlertRule(ctx, row); err != nil {
				return err
			}
			if err := s.auditOf(ctx, q, who, m, audit.CreateRule, "rule", row.ID, row.Name, textOf(in.Project), nil); err != nil {
				return err
			}
			changed = append(changed, row.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for _, ruleID := range changed {
		if in.Enabled {
			s.check(m.Org.ID, ruleID)
		} else if err := s.drop(ctx, m.Org.ID, ruleID, by); err != nil {
			return nil, err
		}
	}
	s.publish(m.Org.ID)
	out := []Rule{}
	for _, ruleID := range ids {
		if ruleID == "" {
			continue
		}
		r, err := s.rule(ctx, m, ruleID)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// templateRow is a rule of a description in a language.
func templateRow(name string, lang i18n.Lang) db.CreateAlertRuleParams {
	r, _ := templateOf(name)
	t := func(what string) string {
		return i18n.T(lang, apperr.M("alerts.type."+strings.ReplaceAll(name, "/", ".")+"."+what))
	}
	severity := alerting.Warning
	if r.Severity == alerting.Critical {
		severity = alerting.Critical
	}
	return db.CreateAlertRuleParams{
		Name: t("name"), Query: programs.Query(r.Expr, "", templateGroups, ""), Op: r.Op, Threshold: r.Threshold, ForMs: r.ForS * 1000, Severity: severity,
		Summary: t("summary"), Labels: "{}", Enabled: true, Kind: KindMetric, Template: name,
	}
}
