---
title: Overview
description: The home page: three layouts and how to build your own set of widgets.
---

**Overview** is the first page you see after signing in. It answers one question — "is everything OK right now?" — and takes you straight to wherever the problem is.

## Three Overview layouts

Pick a layout in **Settings → General → Overview**. It's a personal setting: each user has their own. If you can't see the organization settings, your profile has the same choice.

| Layout | Best for |
| --- | --- |
| **Classic** | Host charts for the selected period, alerts, containers, notification channels and sources. |
| **Simple** | The state of the system on one screen: what's broken, where resources are running low, which hosts are in trouble. Works well for developers and on-call engineers alike. |
| **Custom** | Your own set of widgets: the metrics, hosts, projects, logs, links and notes you need. |

![Simple Overview: status, issues, resources and hosts](overview.jpg)

## Simple layout

At the top is the status line: **All systems normal**, **Running with warnings** or **Issues detected**. Next to it are counters for hosts, containers, alerts and log errors in the last hour — each one links to its section.

- **Needs attention** — firing alerts, crashed containers, channels that fail to deliver and sources without a project. Most urgent first.
- **Resources** — for CPU, memory, disk and Load avg, you see the busiest host and how many more hosts are over the threshold. Load avg is relative to the number of cores, so machines of different sizes are comparable.
- **Hosts** — a table with problem hosts and the busiest machines at the top.

> **Tip.** Kazami never averages values across hosts: an average hides the problem. You always see the specific machine.

## Custom layout

1. Choose the **Custom** layout and click **Customize** at the top of the page.
2. **Add widget** opens the catalog: a metric as a number or chart, top hosts, a host map, a single host or project, log errors, links, a note.
3. In edit mode, each widget has a size (S, M, L, XL), arrows to reorder it, settings and a delete button. You can also drag widgets by their handle.
4. Every change is saved at once, and you get the same layout on another computer. **Done** closes edit mode.

Removed something by mistake? An undo button appears at the bottom. **Reset** brings back the default set.
