---
title: Settings and access
description: Users, roles, SSO sign-in, mail, data retention, backups and the change log.
---

Organization settings are available to admins and the owner: **Settings** at the bottom of the left menu.

![Settings → General](settings.jpg)

## General

- **Organization** — name, public hub URL, contact email.
- **Language** — Russian, Ukrainian or English. It's a personal setting and applies in this browser.
- **Time** — time zone, first day of the week, time format.
- **Overview** — which home page layout you see.
- **Services and containers** — which of the two lists the menu of the whole organization has, see [Hosts, services and containers](hosts).
- **Mail server** — invitations, password resets and notifications are sent through it. Save the settings and click **Send a test email**. If you change the server address, the password has to be entered again.
- **Hub** — the version and the addresses for agents and programs. Hub owners also see how much space the data takes and how much is free on the disk, learn about new versions and change the detail of the log. How to update is in [Installing and updating the hub](install).

## Users and roles

**Users → Invite** — enter email addresses and a role. The invitation arrives by email.

Organization roles:

| Role | What they can do |
| --- | --- |
| **Owner** | Full access, including deleting the organization. |
| **Admin** | Everything except owning the organization. |
| **Engineer** | Hosts, dashboards, rules, responding to alerts. Can’t control containers. |
| **Viewer** | Can only view charts, logs and alerts. |

In **Roles and permissions** you can create a custom role and choose **No access**, **View** or **Edit** for each area.

## SSO sign-in

**SSO sign-in** connects Keycloak, Okta, Google Workspace, Azure AD and other providers over OIDC or SAML. Once it's set up, click **Test** — Kazami will try to sign in as a test user.

> **Important.** You can turn off password sign-in in **Security**, but only after a successful SSO test — otherwise nobody will be able to sign in.

## Security

Password length, required second factor, session length and IP access. This is also where you set how long to keep the change log.

## Change log

The **Audit log** page shows who changed what in the organization, as well as sign-ins and refused sign-ins. Filter the records by person, topic and period. Changes of settings show the old and the new value. **Download CSV** exports what you have filtered.

## Data

- **Retention** — how many days to keep metrics, logs and traces. A project can have its own retention period for metrics and logs.
- **Features** — what is on for the whole hub, for all its organizations. You choose it first in the setup wizard and change it here. The owners of the organization that was created first see this block.
  - **[Traces](data#traces)**. When they are off, the section leaves the menu and the hub refuses traces from programs. Traces that are stored already stay until their term ends, **Delete now** erases them at once.
  - **[Uptime checks](checks)**. When they are off, nobody asks the addresses, and the section, the ready rules and the status pages are off too. The settings and the history stay.
  - **[Clusters](clusters)**. They show Docker Swarm and Kubernetes as a whole. If you turn them off, the section and the ready rules go away, and hosts and services stay as usual ones.
- **Downsample old metrics** — points older than the chosen term are replaced with averages over 5 minutes or an hour. Charts for months load faster and take several times less space. Maximums are kept separately, so `max_over_time` still shows short spikes.

In new organizations downsampling is on, after 7 days with a step of 5 minutes. In organizations that existed before the update you have to turn it on yourself.

> **Important.** The original points cannot be brought back after downsampling. That's why the hub asks you to confirm turning it on and choosing a shorter term.

## Backups

A backup is a copy of the whole hub: the settings, metrics and logs of all organizations. It is managed by the owners of the organization that was created first.

1. Fill in **Backup storage**: Amazon S3, Cloudflare R2 or any S3-compatible storage (MinIO, Backblaze B2, Wasabi and others).
2. Click **Test connection**. The hub checks the endpoint, keys, bucket, write, read and delete step by step. Then click **Save**.
3. Turn on **Make backups**, choose the time and how many copies to keep.

The hub sends only what is not in the storage yet, so the second backup and the ones after it are quick. Still, every copy is complete: you don't need the others to restore it. If space is tight, choose a copy without logs or with settings only. Traces are not in a backup until you turn on **Copy traces**: they are large and soon out of date.

The hub tries a failed backup again in 15 minutes. If that fails too, hub owners get an email and **There is no fresh backup of the hub** appears in **Alerts**.

> **Important.** Backups are encrypted with `KAZAMI_SECRET_KEY` from the environment of the hub. Keep a copy of the key away from the hub and from the backups. They cannot be opened without it.

### Restore the hub

The new machine needs the same key, access to the storage and an empty data directory:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

For Amazon S3 use `--region` instead of `--endpoint`. Then start the hub as usual. Everyone has to sign in again. If the old hub is still running, stop it, otherwise both will send notifications.

Useful options:

| Option | What it does |
| --- | --- |
| `--list` | Shows which backups there are. |
| `--verify-only` | Downloads and checks a backup without changing anything. |
| `--backup` | Takes the given backup instead of the latest. |
| `--project acme/shop` | Brings back the data of one project on a stopped hub. |

Check a backup with `--verify-only` at least once a month.

### Backup without S3

`kazami-hub backup --to /mnt/backup` copies the hub to a directory, for example on another disk. The hub has to be stopped for that. Restore it with the same command: `kazami-hub restore --from /mnt/backup`.
