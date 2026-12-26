---
title: Metrics, logs, traces and dashboards
description: Where to find your data, how to filter logs, look into a slow request and build a dashboard.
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

When the hub has less than 1 GB of free disk space, it stops taking logs and traces and goes on writing metrics. Agents keep their lines and send them when there is space.

> **Tip.** Log errors from the last hour are shown right on the Overview. Click the counter to open this section with the right filter applied.

## Traces

A **trace** is the path of one request through your programs. It is made of steps called **spans**: take the request, ask the database, call another service. A trace shows which step was slow or failed.

Traces come from programs with OpenTelemetry, see [Data sources](sources#traces) for how to connect them. If traces are off on the hub, the section is not in the menu.

### Finding a request

The map at the top shows requests over time: the higher a cell, the longer they took, the darker it is, the more there are, red ones have errors. Drag over the map, and the list narrows to that time and duration.

- **Requests** are only the start of work in every program. **All spans** adds the steps inside: queries to a database, calls of other services.
- **Slowest** puts the longest ones first.
- **Operations** is a summary: how many times each one ran, the share of errors and the response time.

| Search | What it finds |
| --- | --- |
| `orders` | Operations with this word in the name |
| `http.route:/cart` | A value of an attribute. `*` at the end is any continuation, `db.query.text:*` means that the attribute is there |
| `duration:>500ms` | Spans longer than half a second |
| `http.response.status_code:>=500` | Responses with the code 500 and above |
| `status:error -service:auth` | With an error, but not in the service auth |

### Reading a trace

Every row is a step, its bar shows when it began and how long it took. Steps inside of a step are shifted to the right, the color is the service. The bar **Own work** tells where the time went: waiting for other services is not in it.

Click a step to see its error, the text of the database query and all attributes. The button **Go to error** leads to the first broken step. Drag over the scale at the top to zoom into a part of the request.

If a request went through a project that you have no access to, its steps are not shown and there is a mark in that place.

### From a trace to logs and back

Below the steps are the log lines of this request, if the program writes `trace_id` into them. OpenTelemetry does it by itself when logs go through it too. In the **Logs** section such a line has the button **Trace**.

On the page of a service, drag over a part of a chart and click **Traces** to open the requests of that time.

## Dashboards

A dashboard is your own page of charts for a specific task: "Postgres on db-01", "Sales in prod".

1. **Dashboards → New dashboard**, then set a name and tags.
2. **Add widget**: chart, stat, gauge, table, top list, logs or text.
3. Pick a ready-made metric for the widget, write PromQL or count lines of logs. Labels and units are set automatically.

The star adds a dashboard to **Favorites** — it then appears in the left menu.

### Ready-made dashboards

Every organization already has three dashboards built on agent data: **All hosts**, **Host** and **Containers**. You can change or delete them, and deleted ones do not come back. The setup wizard and the new organization form let you go without them.

### Sections

The widget **Heading** is the name of a section over the full width, with other widgets below it. It helps when there are many widgets.

### Choosing a host above a dashboard

In **Properties and variables**, add a variable such as **Host**. A list appears above the dashboard, and widget queries use it as `host=~"$host"`, counts in logs as `host:$host`. The chosen value goes into the page address, so you can send the link to a colleague.

You can choose by any other label too. Take **Values of a label**, enter the label, like `instance`, and the metric to look at: `node_uname_info`. The conditions of the metric may use the variables above it: `node_uname_info{job="$job"}` offers only the machines of the chosen `job`.

Two more variables are always there: `$window` is a suitable window for `rate`, and `$range` is the whole period on the screen.

### Who sees a dashboard

A dashboard without a project is visible to everyone who may see dashboards in the organization. With a **Project**, only people with access to that project see it. The data in widgets is always limited by the rights of the person looking, so two people may see different hosts on the same dashboard.

### Moving a dashboard to another hub

**Download file** in the menu of a dashboard saves it as JSON, and **Download all** in the list saves every dashboard you can see. The file has no authors and no data, only how the dashboard is built.

**Import** in the list of dashboards takes such a file. You can also drop it on the page or paste its text. Before anything is saved, you see how the dashboard looks on your data and what is not found here:

- **A project, host, container, service or log source.** Choose your own, show all of them, or leave the name from the file: the widget starts working when such a host appears.
- **A metric without data.** The widget stays and shows it as soon as the data arrives.
- **A type of widget or a field that this version does not know.** The file is refused, and you see why. Updating the hub usually helps.

If there is a dashboard with this name already, you can replace it. Its project and favorites stay the same, and the audit log shows what has changed.

### Moving a dashboard from Grafana

**Import** recognizes a Grafana file by itself, both the older and the new format. Export the dashboard from Grafana as JSON, or take a file from grafana.com. The hub itself never connects to grafana.com.

Before anything is saved, you see what happened to every panel: it is imported in full, in part, or left out, and why.

| In Grafana | In Kazami |
| --- | --- |
| Time series, Graph | Chart |
| Stat, Gauge, Bar gauge, Pie chart, Table | Number, gauge, bars, ring, table |
| State timeline, Status history | Status grid |
| Text | Text without HTML |
| Rows and tabs | Headings |
| Variables from `label_values` and `query_result` | Variables **Values of a label** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` and `$range` |

- **Not imported:** panels of Loki, SQL and other sources, heatmaps, plugins, transformations, repeated panels, annotations and alerts.
- **In a list above the dashboard** you choose one value or all of them, not several.
- **More than 60 widgets** do not fit on a dashboard, so a large one is divided into several by its own sections.
- **Metrics.** A dashboard shows what Kazami has. For example, a dashboard for `node_exporter` needs the metrics `node_*`, while the Kazami agent writes `host_*`. You see which metrics are missing and what writes them before you save. Connect them in **Settings → Data sources**.

### Keeping dashboards in Git

The API does the same. Create a token in **Settings → API tokens** with the right to change dashboards.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Download
curl -s -H "$AUTH" $API/export > dashboards.json

# See what would happen: nothing is saved
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Replace those that exist and add the rest
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

In the answer to a dry run, `missing` is what is not found here and `known` is what to choose from. Write replacements into `names`: `{"host": {"db-01": "pg-1"}}`, or `"all"` to show everything.

### When two people edit a dashboard

Changes are saved at once. If a colleague changed the dashboard before you, your last change is not written: Kazami shows the fresh version and tells you so. Make the change again on top of it.

## Search across Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> on Mac) finds hosts, services, containers, alerts, dashboards, sources, projects, people, settings sections and help articles. Search by part of a name, an IP address, a container image or a tag. Results include only what you have access to.
