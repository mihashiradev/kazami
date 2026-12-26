---
title: Clusters
description: Docker Swarm and Kubernetes as a whole. Servers, services, how many containers are needed and why there are fewer.
---

The agent on a server sees only its own containers. The section **Clusters** adds what the cluster itself knows: which servers belong to it, how many containers every service needs and what does not start. Kazami understands **Docker Swarm** and **Kubernetes** now: the plain one, k3s, RKE2 and those of clouds.

## Turning it on

Clusters are off until you ask for them. The owner of the hub turns them on in the setup wizard or later in **Settings → Data**, in the block **Features**. The section **Clusters** appears in the menu.

While they are off, agents ask nothing about the cluster, and hosts and services of the cluster are seen as usual.

## Connecting Docker Swarm

- **The agents are on the servers already.** There is nothing to do: the cluster appears within a minute. An agent on at least one manager is enough.
- **There are no agents yet.** Press **Connect a cluster** and run the command on a manager. Swarm installs the agent on every server, also on those that join later.

> The agent only reads. The description of a service has environment variables, which may contain passwords: the agent drops them and never sends them to the hub.

### If you don't see the cluster

Only managers know about Swarm. If the agent is only on workers, the page says so and names them. Install the agent on any manager.

If several managers have agents, one of them tells about the cluster. When it falls silent, the hub asks another one within a minute or two.

## Connecting Kubernetes

Two parts of one agent work there: a pod on every node and one more, `kazami-cluster`, that tells about the cluster as a whole.

Open **Clusters → Connect a cluster → Kubernetes**, choose a project and the place where the cluster runs, and run the command where `kubectl` is set up. The window waits for the first data and opens the page of the cluster, usually in less than a minute.

- **Helm** is one command. It also updates the agent. All settings are in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** is the same without Helm: a ready file and the key in a Secret.

> The agent only reads. It has no access to Secrets and ConfigMaps, cannot run commands in pods and changes nothing. It drops variables and arguments of pods and never sends them to the hub.

The agent of a node needs the folders of the server: it takes metrics and logs from them. If the cluster forbids it to pods, allow it for the namespace `kazami`: the command is in the same window.

- **GKE Autopilot, EKS Fargate.** They let nobody install anything on nodes, so only `kazami-cluster` works. The state, events and reasons are seen, the load of nodes and logs of pods are not.
- **OpenShift.** Choose it in the window: the chart adds the permission it needs.

### What is different from Swarm

- **Names of containers.** Names of pods are random, so a container is called by the number of its place: `shop_api.1`. A new pod takes the place of the old one, and the charts go on. The name of the pod is on the page of the container and in the logs, you can search by it.
- **Warnings of Kubernetes** are kept in the logs, the type of the source is **Kubernetes**. The cluster itself remembers them for about an hour.
- **An update is stuck.** If the new version does not start and the old one works, the page says so.
- **Volumes** show how full they are. **Scheduled jobs** show how the last run ended.
- **The label `cluster`** is on all metrics of nodes and pods.
- Starting and stopping containers from Kazami is off: in Kubernetes the cluster itself decides that.

### If something is missing

- **"Nobody has told about the whole cluster yet"**: check the pod `kazami-cluster` in the namespace `kazami`.
- **"The cluster does not let the agent read"**: the role `kazami-cluster` was cut. Run the command of the window once more.
- **"Another agent watches the node"**: an agent in Docker is still on the server. Remove it, otherwise the data comes twice.
- **Containers have no charts**: the agent of the node cannot ask kubelet. The reason is on the page of the host.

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

The rules are ready from the start, one for a kind of trouble. The message has the reason, the exit code and the last line that the program wrote:

- **No server for a service** for more than two minutes.
- **A container keeps crashing**: three crashes in 10 minutes.
- **A service is not at full strength** for more than five minutes. A usual update takes less.
- **An image cannot be downloaded** for more than two minutes.
- **An update is stuck**: the new version does not start for more than five minutes, and the old one works.
- **A volume is filling up**: more than 90% is taken for more than five minutes. A volume on the disk of a node does not count, the rule about disks tells about it.
- **A job has failed**: the last run ended with an error.
- **A server of a cluster does not respond** for more than two minutes. If its agent is silent too, you get one alert, about the host.

One trouble gives one alert: if a pod restarts often or fails its probe, there is no separate alert that the service is not at full strength.

A server that you have taken out of the cluster and turned off is not an incident: it leaves the list of hosts without an alert. Turn it on again and it comes back by itself with all of its history.

Your own rules and charts can use the metrics `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` and `cluster_node_ready` with the labels `cluster`, `namespace` and `service`.

## Kazami AI

Ask in plain words: "why does api not start in production?". The assistant sees the state of the cluster, reasons, volumes, jobs and events, as much as you may see yourself.

## Name and removal

The first cluster is called `swarm` or `kubernetes`. Rename it in the menu on its page: metrics and alerts go on under the new name.

You can remove a cluster that has not sent data for a while. Hosts, services and metrics stay.
