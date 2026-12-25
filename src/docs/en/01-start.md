---
title: Getting started
description: What Kazami is, how it fits together and what to do on day one.
---

Kazami collects metrics, logs and container state from your servers and shows it all in one place. When something goes wrong, it sends an alert wherever you'll see it.

![Overview: the health of your whole system on one screen](overview.jpg)

## How Kazami fits together

| Part | What it is |
| --- | --- |
| **Hub** | The Kazami server: it receives data, stores it and serves this interface. |
| **Agent** | A small container on each host. It collects system and container metrics, plus container logs. |
| **Host** | A machine running the agent: a server, a VM, a Raspberry Pi. |
| **Source** | Anything that sends data without an agent: OpenTelemetry, Prometheus, syslog. |
| **Project** | A group of hosts and sources, such as Production, Staging or Edge. Each project has its own members and alerts. |

## First steps

1. **Add a host.** The server where the script has installed the hub is already in the list. For the others: go to [Hosts](hosts) → **Add host**. The wizard gives you a single `docker run` command — run it on the server, and the host shows up in the list within a minute.
2. **Organize hosts into projects.** This way alerts and notifications reach the right people.
3. **Set up notifications.** In **Alerts → Notifications**, add a channel: Telegram, Slack, Discord, email or a webhook. See [Alerts and notifications](alerts) for details.
4. **Invite your team.** **Settings → Users → Invite**. Roles are described in [Settings and access](settings).

> **Tip.** The fastest way to get around Kazami is search: press <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> on Mac) or <kbd>/</kbd> and start typing a host, container or section name.

## What the colors mean

- **Green** — everything is fine.
- **Orange** — warning: a value is above its threshold, or an alert is waiting to be acknowledged.
- **Red** — failure: a host isn't responding, a container has crashed, or a critical alert is firing.
- **Gray** — no data, or the object is turned off.

The colors mean the same thing everywhere: on the Overview, in the host list, on charts and in alerts.
