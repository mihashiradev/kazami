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

> **Tip.** Log errors from the last hour are shown right on the Overview. Click the counter to open this section with the right filter applied.

## Dashboards

A dashboard is your own page of charts for a specific task: "Postgres on db-01", "Sales in prod".

1. **Dashboards → New dashboard**, then set a name and tags.
2. **Add widget**: chart, stat, gauge, table, top list, logs or text.
3. Pick a ready-made metric for the widget or write PromQL. Labels and units are set automatically.

The star adds a dashboard to **Favorites** — it then appears in the left menu.
