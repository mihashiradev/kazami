---
title: Metrics, logs and dashboards
description: Where to find your data, how to filter logs and how to build a dashboard.
---

## Metrics

The **Metrics** tab in **Dashboards** is an explorer for every metric the hub receives. You write queries in PromQL, the Prometheus query language. The editor suggests metric and label names as you type.

Don't know PromQL? Start with the metric catalog on the left: pick a metric and Kazami builds the query for you. You can change it without PromQL: the **Builder** button in the query line opens the fields Metric, Conditions, Function and Combine. The fields and the text are linked: change one and the other follows. A query that is too complex for the builder stays text.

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
| `status:>=500 took:>1.5s` | Lines where a field is larger or smaller: `>`, `>=`, `<`, `<=`. It knows `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | The field is exactly this value. `path:*` means that the field is there |
| `/time.?out/` | A regular expression, also slow |

Upper and lower case do not matter for words in the usual form: `timeout`, `Timeout` and `TIMEOUT` are the same. Type a word like `PaymentError` exactly as it is in the log.

### How to count lines

The **Count** switch next to the search shows numbers instead of lines: how many there are, who has the most and how they changed. Choose what to **show**, which field to **split by** and the **period**. You can also write it in the search box after a `|` and press Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Step | What it does |
| --- | --- |
| `count` | The number of lines. `count(field)` takes only lines that have the field |
| `uniq(field)` | The number of different values |
| `sum`, `avg`, `min`, `max` | The sum, average, minimum and maximum of the numbers in a field |
| `p50` … `p99` | Percentiles: `p95(duration)` is the value that 95% of lines don't exceed |
| `by field, field` | Splits by fields, up to four at once |
| `every 5m` | Shows how it changed: `30s`, `5m`, `1h`, `1d` or `auto` |
| `top 10 field` | The ten most frequent values |
| `sort by count asc`, `limit 20` | The order and the number of rows in the result |

The result is a number, bars, a table or lines over time. Click a row or a bar to open the logs themselves with this condition.

A count over all logs of a long period takes up to half a minute. A filter by container, host or level makes it many times faster.

### What to do with a count

The **Save** button next to the search turns a query into something that works without you:

- **Query** opens from the **Saved** list together with its filters. It is seen by you alone, by the people of a project or by the whole organization.
- **Dashboard widget** is the same count next to your charts. It counts over the period of the dashboard.
- **Alert** tells you when the number crosses a threshold: "p95 is over 2 seconds", "more than 100 errors in 5 minutes".
- **Metric** makes the hub count new lines as they arrive and keep the numbers as an ordinary metric of the project.

A metric lives longer than the logs themselves, and its chart opens at once even for a month. The number of lines and the sum become a counter: `increase(log_errors_total[5m])` shows its growth. The other functions give one value a minute. A metric starts when you create it, old lines do not get into it. A project may have up to 20 such metrics with up to 1000 series each: don't split by fields like `request_id`. Making metrics takes the right to change metrics and logs.

The download icon above the result saves it as CSV or JSON.

### Fields in lines

Kazami reads fields from JSON and `key=value` pairs by itself. You can search and count by them at once, in old lines too. The details of a line list all fields: the funnel keeps lines with the same value, the sum sign counts lines by this field.

If a line is plain text, explain once what is where:

1. Open the line and press **Fields from the line**.
2. Click a word or select a part of the line with the mouse and name it: `ip`, `path`, `status`.
3. Check the table below: it shows what will be found in the lines nearby. Save.

You get a pattern like `<ip> - "<method> <path>" <status>`. It works for all lines of this container, file or service in the project. For usual lines of nginx, Postgres and MySQL there is a ready pattern: Kazami offers it in the same window. Making patterns takes the right to change metrics and logs.

### Which logs are collected

An agent sends the logs of containers and the system journal of the server from the moment it connected. Either can be turned off on the host page: **Logs → Set up**. [Files with logs](hosts#logs-from-files) are chosen there too. The label `kazami.logs=false` leaves out a single container.

Programs without an agent send logs over OTLP with a key from **Sources**.

When the hub has less than 1 GB of free disk space, it stops taking logs and goes on writing metrics. Agents keep their lines and send them when there is space.

> **Tip.** Log errors from the last hour are shown right on the Overview. Click the counter to open this section with the right filter applied.

## Dashboards

A dashboard is your own page of charts for a specific task: "Postgres on db-01", "Sales in prod".

1. **Dashboards → New dashboard**, then set a name and tags.
2. **Add widget**: chart, stat, gauge, table, top list, logs or text.
3. Pick a ready-made metric for the widget, write PromQL or count lines of logs. Labels and units are set automatically.

The star adds a dashboard to **Favorites** — it then appears in the left menu.

### Ready-made dashboards

Every organization already has three dashboards built on agent data: **All hosts**, **Host** and **Containers**. You can change or delete them, and deleted ones do not come back. The setup wizard and the new organization form let you go without them.

### Choosing a host above a dashboard

In **Properties and variables**, add a variable such as **Host**. A list appears above the dashboard, and widget queries use it as `host=~"$host"`, counts in logs as `host:$host`. The chosen value goes into the page address, so you can send the link to a colleague.

### Who sees a dashboard

A dashboard without a project is visible to everyone who may see dashboards in the organization. With a **Project**, only people with access to that project see it. The data in widgets is always limited by the rights of the person looking, so two people may see different hosts on the same dashboard.

### When two people edit a dashboard

Changes are saved at once. If a colleague changed the dashboard before you, your last change is not written: Kazami shows the fresh version and tells you so. Make the change again on top of it.

## Search across Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> on Mac) finds hosts, services, containers, alerts, dashboards, sources, projects, people, settings sections and help articles. Search by part of a name, an IP address, a container image or a tag. Results include only what you have access to.
