package docker

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// Descriptions of services and tasks have passwords in their environment. They must not get past the
// reading of the answer.
func TestSwarmDropsSecrets(t *testing.T) {
	const spec = `{"Name":"shop_api","Labels":{"com.docker.stack.namespace":"shop"},"Mode":{"Replicated":{"Replicas":2}},
		"TaskTemplate":{"ContainerSpec":{"Image":"shop/api:1@sha256:aa","Args":["--password=S3cret"],"Env":["DB_PASSWORD=S3cret"],"Mounts":[{"Type":"volume","Source":"data","Target":"/data"}]}}}`
	answers := map[string]string{
		"/info":     `{"ID":"x","Swarm":{"NodeID":"n1","LocalNodeState":"active","ControlAvailable":true,"Cluster":{"ID":"c1","JoinTokens":{"Worker":"SWMTKN-S3cret"}}}}`,
		"/nodes":    `[{"ID":"n1","Spec":{"Role":"manager","Availability":"active"},"Description":{"Hostname":"web-1","Resources":{"NanoCPUs":2000000000,"MemoryBytes":1024},"Engine":{"EngineVersion":"28.3.2"}},"Status":{"State":"ready","Addr":"10.0.0.1"},"ManagerStatus":{"Leader":true,"Addr":"10.0.0.1:2377"}}]`,
		"/services": `[{"ID":"s1","Spec":` + spec + `,"ServiceStatus":{"RunningTasks":1,"DesiredTasks":2},"UpdateStatus":{"State":"updating"}}]`,
		"/tasks":    `[{"ID":"t1","ServiceID":"s1","NodeID":"n1","DesiredState":"running","Spec":` + spec + `,"Status":{"Timestamp":"2026-12-26T12:00:00Z","State":"failed","Err":"task: non-zero exit (1)","ContainerStatus":{"ExitCode":1}}},{"ID":"t2","ServiceID":"s1"}]`,
	}
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/services" {
			require.Equal(t, "true", r.URL.Query().Get("status"))
		}
		_, _ = io.WriteString(w, answers[r.URL.Path])
	})
	info, err := c.Swarm(t.Context())
	require.NoError(t, err)
	require.Equal(t, "c1", info.Cluster.ID)
	nodes, err := c.Nodes(t.Context())
	require.NoError(t, err)
	require.True(t, nodes[0].ManagerStatus.Leader)
	services, err := c.Services(t.Context())
	require.NoError(t, err)
	require.Equal(t, uint64(2), *services[0].Spec.Mode.Replicated.Replicas)
	require.Equal(t, uint64(2), services[0].ServiceStatus.DesiredTasks)
	var tasks []Task
	require.NoError(t, c.Tasks(t.Context(), func(one Task) { tasks = append(tasks, one) }))
	require.Len(t, tasks, 2)
	require.Equal(t, 1, tasks[0].Status.ContainerStatus.ExitCode)
	for _, v := range []any{info, nodes, services, tasks} {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "S3cret")
	}
}
