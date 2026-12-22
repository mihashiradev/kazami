---
title: Metrics, logs and dashboards
description: Where to find your data, how to filter logs and how to build a dashboard.
---

## Metrics

**Metrics** is an explorer for every metric the hub receives. You write queries in PromQL, the Prometheus query language. The editor suggests metric and label names as you type.

Don't know PromQL? Start with the metric catalog on the left: pick a metric and Kazami builds the query for you.

## Logs

**Logs** collects log lines from hosts, containers and OTLP sources.

![Log search](logs.jpg)

- **Levels** — Errors, Warnings, Info, Debug. Errors are usually the place to start.
- **Facets** on the left — hosts, containers and sources. The number next to each shows how many lines match.
- The **histogram** at the top shows when log volume peaked. Select a range to narrow the search to that time.
- Click a line to open its fields and the surrounding lines on the right.

### How to search

The search looks for whole words. A line has to contain all words of the query.

| Query | What it finds |
| --- | --- |
| `timeout db` | Lines with both words |
| `"connection reset"` | The exact phrase |
| `time*` | Words that begin with time |
| `*eout` | A part of a word anywhere. This is slower, so choose a shorter period |
| `-healthcheck` | Lines without this word |
| `host:db-01,db-02 level:error` | Filters: `host`, `level`, `project`, `type`, `name`. A minus in front excludes |
| `trace_id:4bf92f…` | All lines of one request |
| `/time.?out/` | A regular expression, also slow |

Upper and lower case do not matter for words in the usual form: `timeout`, `Timeout` and `TIMEOUT` are the same. Type a word like `PaymentError` exactly as it is in the log.

### Which logs are collected

An agent sends the logs of containers and the system journal of the server from the moment it connected. Either can be turned off on the host page: **Manage → Collect logs**. The label `kazami.logs=false` leaves out a single container.

Programs without an agent send logs over OTLP with a key from **Sources**.

When the hub has less than 1 GB of free disk space, it stops taking logs and goes on writing metrics. Agents keep their lines and send them when there is space.

> **Tip.** Log errors from the last hour are shown right on the Overview. Click the counter to open this section with the right filter applied.

## Dashboards

A dashboard is your own page of charts for a specific task: "Postgres on db-01", "Sales in prod".

1. **Dashboards → New dashboard**, then set a name and tags.
2. **Add widget**: chart, stat, gauge, table, top list, logs or text.
3. Pick a ready-made metric for the widget or write PromQL. Labels and units are set automatically.

The star adds a dashboard to **Favorites** — it then appears in the left menu.

### Ready-made dashboards

Every organization already has three dashboards built on agent data: **All hosts**, **Host** and **Containers**. You can change or delete them, and deleted ones do not come back. The setup wizard and the new organization form let you go without them.

### Choosing a host above a dashboard

In **Properties and variables**, add a variable such as **Host**. A list appears above the dashboard, and widget queries use it as `host=~"$host"`. The chosen value goes into the page address, so you can send the link to a colleague.

### Who sees a dashboard

A dashboard without a project is visible to everyone who may see dashboards in the organization. With a **Project**, only people with access to that project see it. The data in widgets is always limited by the rights of the person looking, so two people may see different hosts on the same dashboard.

### When two people edit a dashboard

Changes are saved at once. If a colleague changed the dashboard before you, your last change is not written: Kazami shows the fresh version and tells you so. Make the change again on top of it.

## Search across Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> on Mac) finds hosts, containers, alerts, dashboards, sources, projects, people, settings sections and help articles. Search by part of a name, an IP address, a container image or a tag. Results include only what you have access to.
