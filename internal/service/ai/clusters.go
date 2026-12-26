package ai

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/service/hosts"
)

const (
	maxFine   = 150 // services that work, in one line
	maxDisks  = 60
	fewEvents = 15
)

// toolClusters tells the state of clusters: what they need, what they have and why it is less.
func (s *Service) toolClusters(ctx context.Context, r *run, in struct{ Cluster, Namespace string }) (string, Step, error) {
	step := Step{Kind: "clusters", Text: in.Cluster, Link: &Link{Path: "/clusters"}}
	all, err := s.o.Hosts.ClusterList(ctx, r.m)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Clusters: %d\n", len(all.Items))
	if len(all.Lost) > 0 {
		fmt.Fprintf(&b, "These hosts belong to a cluster nobody tells about, there is no agent on its managers: %s\n", strings.Join(all.Lost, ", "))
	}
	list := all.Items
	if in.Cluster != "" {
		list = slices.DeleteFunc(slices.Clone(list), func(c hosts.Cluster) bool { return !strings.EqualFold(c.Name, in.Cluster) })
		if len(list) == 0 {
			names := make([]string, len(all.Items))
			for i, c := range all.Items {
				names[i] = c.Name
			}
			return b.String() + "There is no cluster with this name, there are: " + strings.Join(names, ", "), step, nil
		}
	}
	if len(list) == 1 {
		step.Link.Path, step.Text = "/clusters/"+list[0].ID, list[0].Name
	}
	full, err := s.fullVolumes(ctx, r)
	if err != nil {
		return "", step, err
	}
	for _, c := range list {
		s.tellCluster(r, &b, c, in.Namespace, full)
		events, err := s.o.Hosts.ClusterEvents(ctx, r.m, c.ID)
		if err != nil {
			return "", step, err
		}
		if len(events) > 0 {
			b.WriteString("Last events, the newest first:\n")
		}
		for _, e := range events[:min(len(events), fewEvents)] {
			fmt.Fprintf(&b, "  %s %s %s %s\n", r.at(e.At), e.Kind, e.Subject, e.Detail)
		}
	}
	return b.String(), step, nil
}

type volume struct{ cluster, namespace, name string }

// fullVolumes reads how full volumes are, in percent.
func (s *Service) fullVolumes(ctx context.Context, r *run) (map[volume]float64, error) {
	a, err := s.o.Telemetry.Instant(ctx, r.m, "max by (cluster, namespace, volume) (cluster_volume_used_bytes / cluster_volume_capacity_bytes) * 100", unix(r.links.now))
	if err != nil {
		return nil, err
	}
	out := map[volume]float64{}
	for _, row := range a.Data.Result {
		_, v := value(row.Value)
		out[volume{row.Metric["cluster"], row.Metric["namespace"], row.Metric["volume"]}] = v
	}
	return out, nil
}

func (s *Service) tellCluster(r *run, b *strings.Builder, c hosts.Cluster, namespace string, full map[volume]float64) {
	fmt.Fprintf(b, "\n# %s: %s %s, state %s", c.Name, c.Kind, c.Version, c.State)
	if c.Problem != "" {
		fmt.Fprintf(b, " (%s)", c.Problem)
	}
	fmt.Fprintf(b, ", last report %s ago\n", r.links.now.Sub(c.ReportedAt).Round(time.Second))
	if len(c.Denied) > 0 {
		fmt.Fprintf(b, "The agent may not read %s, so it is not known\n", strings.Join(c.Denied, ", "))
	}
	b.WriteString("Machines:\n")
	for _, n := range c.Nodes {
		fmt.Fprintf(b, "  %s: %s, %s", n.Name, n.Role, n.State)
		if n.Availability != "active" {
			b.WriteString(", takes no new containers (" + n.Availability + ")")
		}
		if len(n.Pressure) > 0 {
			b.WriteString(", runs out of " + strings.Join(n.Pressure, ", "))
		}
		fmt.Fprintf(b, ", works on it: %d, %.0f cores, %.0f GB", n.Tasks, n.Cores, float64(n.MemoryBytes)/(1<<30))
		if n.Host == "" {
			b.WriteString(", no agent there")
		} else if n.Host != n.Name {
			b.WriteString(", host " + n.Host)
		}
		b.WriteString("\n")
	}
	var fine []string
	hidden := 0
	b.WriteString("Services with problems, running of needed:\n")
	for _, v := range c.Services {
		if namespace != "" && v.Stack != namespace {
			continue
		}
		name := strings.TrimPrefix(v.Stack+"/"+v.Name, "/")
		switch {
		case v.Trouble != nil:
			fmt.Fprintf(b, "  %s: %d of %d, image %s, reason %s", name, v.Running, v.Desired, v.Image, v.Trouble.Reason)
			if v.Trouble.Detail != "" {
				b.WriteString(": " + clip(v.Trouble.Detail, maxLine))
			}
			if v.Stuck {
				b.WriteString("; the update is stuck, the old version works")
			}
			if v.Trouble.Since != nil {
				b.WriteString(", since " + r.at(*v.Trouble.Since))
			}
			if v.Failures > 0 {
				fmt.Fprintf(b, ", failures in 10 minutes: %d", v.Failures)
			}
			b.WriteString("\n")
		case v.Job != nil && v.Job.Failed:
			fmt.Fprintf(b, "  %s: %s, the last run has failed", name, v.Kind)
			if v.Job.StartedAt != nil {
				b.WriteString(", it began at " + r.at(*v.Job.StartedAt))
			}
			if v.Job.SucceededAt != nil {
				b.WriteString(", the last success was at " + r.at(*v.Job.SucceededAt))
			}
			b.WriteString("\n")
		case len(fine) == maxFine:
			hidden++
		case v.Job != nil:
			fine = append(fine, name+" ("+v.Kind+" "+v.Job.Schedule+")")
		default:
			fine = append(fine, fmt.Sprintf("%s %d/%d", name, v.Running, v.Desired))
		}
	}
	fmt.Fprintf(b, "Fine: %s", strings.Join(fine, ", "))
	if hidden > 0 {
		fmt.Fprintf(b, " and %d more", hidden)
	}
	b.WriteString("\n")
	if len(c.Volumes) > 0 {
		b.WriteString("Volumes:\n")
	}
	shown := 0
	for _, v := range c.Volumes {
		if namespace != "" && v.Stack != namespace {
			continue
		}
		if shown++; shown > maxDisks {
			fmt.Fprintf(b, "  … ask about one namespace to see the others\n")
			break
		}
		fmt.Fprintf(b, "  %s/%s: %s", v.Stack, v.Name, v.State)
		if p, ok := full[volume{c.Name, v.Stack, v.Name}]; ok {
			fmt.Fprintf(b, ", %s%% is taken", short(p))
		}
		names := make([]string, len(v.Services))
		for i, u := range v.Services {
			names[i] = u.Name
		}
		if len(names) > 0 {
			b.WriteString(", used by " + strings.Join(names, ", "))
		}
		b.WriteString("\n")
	}
}
