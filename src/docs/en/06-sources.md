---
title: Data sources
description: How to connect OpenTelemetry, Prometheus and syslog without an agent.
---

The agent isn't the only way to send data to Kazami. Anything that sends telemetry on its own is a **source**.

![Sources](sources.jpg)

## Connection methods

| Method | When to use it |
| --- | --- |
| **OTLP** | An OpenTelemetry Collector or SDK in your service sends metrics, logs and traces to the hub. |
| **Prometheus scrape** | The hub scrapes the exporter's `/metrics` itself. |
| **remote_write** | Prometheus, VictoriaMetrics or Grafana Alloy forward metrics to Kazami. |
| **Syslog** | Network gear and legacy systems send logs over UDP or TCP. |

Click **Connect** — the wizard shows the hub address and a ready-to-use config snippet.

## Unknown sources

If data arrives from a source that isn't assigned to a project, it goes to **Unknown**. The data is stored, but project alerts won't fire on it.

Open the source, click **Assign** and choose a project. The left menu shows a counter of unknown sources.

## Ingest keys

Every agent and source sends data with a key. You create keys on the **Ingest keys** tab in **Sources** or in the Add host wizard.

- A key can belong to a project — then everything sent with that key goes straight into that project.
- **Revoke** a key and sources using it stop sending data. Revoke a key if it may have leaked.

> **Tip.** A key is shown in full only once, when it's created. Save it in your CI secrets or a password manager.
