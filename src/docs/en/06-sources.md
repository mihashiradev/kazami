---
title: Data sources
description: How to connect OpenTelemetry, Prometheus and syslog without an agent.
---

The agent isn't the only way to send data to Kazami. Anything that sends telemetry on its own is a **source**. You find them in **Settings → Data sources**.

![Data sources in the settings](sources.jpg)

## Connection methods

| Method | When to use it |
| --- | --- |
| **OTLP** | An OpenTelemetry Collector or SDK in your service sends metrics and logs to the hub. |
| **Prometheus scrape** | The hub scrapes the exporter's `/metrics` itself. |
| **remote_write** | Prometheus, VictoriaMetrics or Grafana Alloy forward metrics to Kazami. |
| **Syslog** | Network gear and legacy systems send logs over UDP or TCP. |

Click **Connect** — the wizard shows the hub address and a ready-to-use config snippet.

## What counts as a source

- **OTLP** — every service (`service.name`). If ten services send data through one collector, you see ten sources and can assign them to different projects.
- **remote_write** — one Prometheus or Alloy. If several share a key, add a `cluster` label to `external_labels` to tell them apart.
- **Prometheus scrape** — one `/metrics` address.
- **Syslog** — the address or network of the sender.

## Unknown sources

If data arrives from a source that isn't assigned to a project, it goes to **Unknown**. The data is stored, but project alerts won't fire on it.

Assign the source to a project from the list or from its page. The left menu shows the number of unknown sources next to **Settings**.

> **Important.** Only new data goes to the project. What came before stays at the level of the organization.

## Pausing, dropping and filtering

- **Pause** — the hub doesn't store the data of the source for a while.
- **Drop** — the source leaves the list and its data is dropped. You can bring it back at the bottom of the list of sources.
- **Filters** on the page of a source drop what you don't need before it is stored: metrics by name (`go_*`) or a label from all metrics. That helps with a label that gives a metric thousands of series.

## Syslog

Syslog can't carry a key, so the hub knows a sender by its IP address. Enter addresses or networks in the wizard, for example `10.0.4.12` or `10.0.5.0/24`.

Lines from other addresses become unknown sources of the first organization of the hub. You can turn this off at the bottom of **Sources**.

The hub listens on port 514 over UDP and TCP. If it runs in Docker, publish the port: `-p 514:514/udp -p 514:514/tcp`.

## Ingest keys

Every agent and source sends data with a key. You create keys on the **Ingest keys** tab in **Sources** or in the Add host wizard.

- A key can belong to a project — then everything sent with that key goes straight into that project.
- **Revoke** a key and sources using it stop sending data. Revoke a key if it may have leaked.

> **Tip.** A key is shown in full only once, when it's created. Save it in your CI secrets or a password manager.
