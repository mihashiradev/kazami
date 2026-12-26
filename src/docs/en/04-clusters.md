---
title: Clusters
description: Docker Swarm as a whole. Servers, services, how many containers are needed and why there are fewer.
---

The agent on a server sees only its own containers. The section **Clusters** adds what the cluster itself knows: which servers belong to it, how many containers every service needs and what does not start. Kazami understands **Docker Swarm** now.

## Turning it on

Clusters are off until you ask for them. The owner of the hub turns them on in the setup wizard or later in **Settings → Data**, in the block **Features**. The section **Clusters** appears in the menu.

While they are off, agents ask nothing about the cluster, and hosts and services of Swarm are seen as usual.

## Connecting Docker Swarm

- **The agents are on the servers already.** There is nothing to do: the cluster appears within a minute. An agent on at least one manager is enough.
- **There are no agents yet.** Press **Connect a cluster** and run the command on a manager. Swarm installs the agent on every server, also on those that join later.

> The agent only reads. The description of a service has environment variables, which may contain passwords: the agent drops them and never sends them to the hub.

### If you don't see the cluster

Only managers know about the cluster. If the agent is only on workers, the page says so and names them. Install the agent on any manager.

If several managers have agents, one of them tells about the cluster. When it falls silent, the hub asks another one within a minute or two.

## The page of a cluster

At the top is the state in one sentence: "Works, but 2 services are not at full strength". Below:

- **What does not start**: the service, the reason and how many containers are missing.
- **Summary**: servers, the needed and the running number of containers and the load of the servers on one time axis. Next to it are the events of the cluster for 30 days.
- **Servers**: role, state, load. A server in maintenance is marked.
- **Services**: how many containers run out of those needed. A service without a single container is here too.
- **Volumes**: which volumes the services need and where these services run.

| Reason | What to check |
| --- | --- |
| No suitable server | Whether there is enough memory and cores, whether placement constraints are too strict |
| The image cannot be downloaded | The name and the tag of the image, access to the registry from the servers |
| Crashes at start | The last lines of the log of the service, the exit code |
| Health check fails | The health check itself and the time the program needs to start |
| Does not start | Volumes, ports and networks in the description of the service |

The page of a service gets "2 of 3 needed are running", the page of a host gets its role in the cluster. Lists of hosts and services can be filtered by cluster.

## Alerts

The rules are ready from the start, one for a kind of trouble:

- **No server for a service** for more than two minutes.
- **A container keeps crashing**: three crashes in 10 minutes.
- **A service is not at full strength** for more than five minutes. A usual update takes less.
- **A server of a cluster does not respond** for more than two minutes. If its agent is silent too, you get one alert, about the host.

A server that you have taken out of the cluster and turned off is not an incident: it leaves the list of hosts without an alert. Turn it on again and it comes back by itself with all of its history.

Your own rules and charts can use the metrics `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` and `cluster_node_ready` with the labels `cluster`, `namespace` and `service`.

## Name and removal

The first cluster is called `swarm`. Rename it in the menu on its page: metrics and alerts go on under the new name.

You can remove a cluster that has not sent data for a while. Hosts, services and metrics stay.
