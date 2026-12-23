package containers

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/docker"
)

func task(id, service, place, state string, created int64, exit int32) *Container {
	c := &Container{Summary: docker.Summary{ID: id, Names: []string{"/" + place + "." + id}, State: state, Created: created, Labels: map[string]string{
		labelStack: "shop", labelService: service, labelTask: id, labelNode: "node1",
	}}}
	c.Details.State.ExitCode = exit
	c.Details.State.FinishedAt = time.Now()
	return c
}

func names(t *testing.T, tr *Tracker) map[string]Container {
	t.Helper()
	list, _, err := tr.Current()
	require.NoError(t, err)
	out := map[string]Container{}
	for _, c := range list {
		require.NotContains(t, out, c.Name())
		out[c.Name()] = c
	}
	return out
}

func tracker(list ...*Container) *Tracker {
	tr := New(docker.New(""), slog.New(slog.DiscardHandler))
	tr.err = nil
	for _, c := range list {
		tr.list[c.ID] = c
	}
	return tr
}

func TestTasksOfSwarm(t *testing.T) {
	updated := task("a1", "shop_api", "shop_api.1", "exited", 1, 137)
	updated.stopped = true
	moved := task("m1", "shop_api", "shop_api.3", "exited", 5, 0)
	lost := task("l1", "shop_api", "shop_api.4", "exited", 5, 1)
	lost.Details.State.FinishedAt = time.Now().Add(-time.Hour)
	down := task("d1", "shop_api", "shop_api.5", "exited", 5, 1)
	plain := &Container{Summary: docker.Summary{ID: "p", Names: []string{"/db"}, State: "exited", Labels: map[string]string{labelProject: "blog", labelPart: "db"}}}
	tr := tracker(updated, task("a2", "shop_api", "shop_api.1", "running", 2, 0), task("g1", "shop_log", "shop_log.node1", "running", 2, 0), moved, lost, down, plain)

	got := names(t, tr)
	require.Len(t, got, 4, "one container for a place; places that moved away are gone")
	api, everywhere := got["shop_api.1"], got["shop_log"]
	require.Equal(t, "a2", api.ID)
	require.Equal(t, "shop", api.Compose())
	require.Equal(t, "api", api.Service())
	require.True(t, api.Report().GetSwarm())
	require.Equal(t, "g1", everywhere.ID, "a service on every machine")
	require.Contains(t, got, "shop_api.5", "a failed task is a problem at first")
	db := got["db"]
	require.Equal(t, "db", db.Service())
	require.False(t, db.Report().GetSwarm())

	all, _, err := tr.All()
	require.NoError(t, err)
	require.Len(t, all, 7, "logs are read to the end")
}

func TestCrashesOfSwarmAreRestarts(t *testing.T) {
	first, second := task("c1", "shop_job", "shop_job.1", "exited", 1, 3), task("c2", "shop_job", "shop_job.1", "running", 2, 0)
	tr := tracker(first)
	tr.replaced(tr.list)
	job := names(t, tr)["shop_job.1"]
	require.Zero(t, job.Report().GetRestartCount(), "it has only failed yet")
	tr.list["c2"] = second
	for range 2 {
		tr.replaced(tr.list)
		job = names(t, tr)["shop_job.1"]
		require.EqualValues(t, 1, job.Report().GetRestartCount())
	}
	second.Summary.State, second.Details.State.ExitCode, second.stopped = "exited", 137, true // an update
	tr.list["c3"] = task("c3", "shop_job", "shop_job.1", "running", 3, 0)
	tr.replaced(tr.list)
	job = names(t, tr)["shop_job.1"]
	require.EqualValues(t, 1, job.Report().GetRestartCount())
	clear(tr.list)
	tr.replaced(tr.list)
	require.Empty(t, tr.crashes)
}

func TestLabels(t *testing.T) {
	c := Container{Summary: docker.Summary{Labels: map[string]string{labelPodProject: "blog", labelPodPart: "web", labelActions: "False"}}}
	require.Equal(t, "blog", c.Compose())
	require.Equal(t, "web", c.Service())
	require.True(t, c.NoActions())
	require.False(t, c.NoLogs())
	require.True(t, infra("", "98373d40f722-infra"))
	require.True(t, infra("localhost/podman-pause:5.4.0", "98373d40f722-infra"))
	require.False(t, infra("acme/terraform", "shop-infra"))
}
