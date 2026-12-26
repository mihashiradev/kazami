---
title: Projects
description: How to group hosts and give your team access.
---

A **project** brings together the hosts, containers, sources and alerts of one system or environment. Usually it's Production, Staging, a separate product or a site.

## Inside a project

Each project has its own tabs:

- **Overview** — project health and what needs attention;
- **Hosts**, **Services** and **Containers** — only this project's machines and programs;
- **Alerts** — the project's rules and firing alerts;
- **Settings** — name, description, data retention, members, sources and ingest keys.

## Members and roles

You can invite people to a project with a project-level role:

| Role | What they can do |
| --- | --- |
| **Owner** | Everything, including deleting the project. |
| **Admin** | Members, keys, alert rules. |
| **Engineer** | Hosts, dashboards, silences and acknowledging alerts. |
| **Viewer** | Read-only. |

> **Tip.** A project role adds to the organization role. For example, a developer can be a viewer across the organization and an engineer in their own project.

## Switching projects

You choose a project above the left menu. The choice applies to the overview, hosts, containers, dashboards, logs and alerts; it does not affect queries in **Metrics**. **Manage projects** in the same list opens every project with its status.
