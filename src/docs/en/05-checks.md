---
title: Checks and the status page
description: How to watch whether sites and ports answer, and how to show it to customers.
---

## What checks do

A check asks an address every half a minute and notices when it stops answering. The section **Checks** shows all addresses at once: the state, the last 30 days, the response time and how long the certificate has left.

| Kind | What it checks | Example of an address |
| --- | --- | --- |
| **Site** | The page answers with a good code and has the text you need | `https://shop.example.com` |
| **Port** | It is possible to connect to the port | `mail.example.com:993` |
| **Ping** | The address answers to ping | `10.0.0.1` |
| **DNS** | There is a record with the value you need | `shop.example.com` |

![The section “Checks”](checks.jpg)

## Adding a check

1. Press **Checks → Add a check**, choose the kind and enter the address.
2. Press **Test**: the hub asks the address at once and shows the result.
3. Press **Add**. Everything else can stay as it is.

For a site the codes from 200 to 399 are good. Other codes and a text that must be on the page are set under **More**. A connection to a port can be encrypted, then Kazami also watches its certificate.

One failure means nothing yet: the address is asked again after two seconds, and only a second refusal in a row counts as a failure.

> **Tip.** Administrators of a project and of the organization add checks. Everybody who can see the hosts of the project sees them.

## Who checks

- **The hub** sees what visitors see if it runs on another server.
- **A host** is the agent on your server. It sees the addresses of its network: an admin panel, a database, a router. There is no need to open them to the outside.

The agent checks addresses on the internet, on its own server and in the networks the server is connected to. The owner of the server allows other private networks with the variable `KAZAMI_CHECKS_ALLOW`, for example `10.0.5.0/24,10.0.7.3`. The value `off` forbids checks from this server at all. On the server with the hub add this line to `/opt/kazami/.env` and run `docker compose up -d` there.

When the agent goes silent, the check shows **no data** and not a failure: the site may be fine. The silent host has an alert of its own.

## The page of a check

- **Availability and response time** over the chosen period. The dashed line is the same time yesterday.
- **What it consists of** for a site: DNS, connection, TLS, waiting and download. It shows what is slow, the network or the program itself.
- **Availability by day** over 90 days. The share is counted over the checks that were made. Days on pause and days without data are not counted.
- **When it was down**: the reason, the start and the length of every failure.

Press **Pause** while you do maintenance: the check will not spoil the statistics or send alerts.

## Alerts

Every organization already has two rules: **Address does not answer** and **Certificate ends soon**. The first tells about a failure within a minute. The second warns two weeks ahead, and about a certificate with a short life when a quarter of it is left. You can change them like [the other rules](alerts).

The numbers of checks are ordinary metrics, so you can add them to a dashboard:

| Metric | What it means |
| --- | --- |
| `probe_success` | 1 — the address answers, 0 — it does not |
| `probe_duration_seconds` | How long it took to answer |
| `probe_http_duration_seconds` | The same by parts, the label `phase` |
| `probe_http_status_code` | The response code |
| `probe_ssl_earliest_cert_expiry` | When the certificate ends |

Each has the labels `check` (the name), `target` (the address), `kind`, `from` (who checks) and `project`.

## The status page

This is an open page for customers and colleagues: they do not need to sign in to Kazami. Create it in **Checks → Status pages**, choose checks and give them clear names.

The page shows what works now, the availability by day and the failures of 30 days. It does **not** show addresses, reasons of failures, projects or hosts. It refreshes by itself once a minute.

The address of the page is `/status/` and the name you have set. A hidden page does not open even by its link. Administrators of the organization create these pages.

> **Important.** The hub itself serves the page. When the hub is down, the page does not open either, so keep the hub apart from what it watches.

## Turning checks off completely

If you do not need checks, the owner of the hub turns them off in **Settings → Data and backups → Features**, for all organizations at once. Then:

- the hub and the agents do not ask the addresses any more;
- the section **Checks**, the ready rules and the search results are gone;
- open alerts of checks close without a message about recovery: nobody knows whether the address answers;
- the status page says that it is off.

The settings of checks and pages and the history stay. When checks are turned on again, the charts have a gap for that time.

## If a check does not work

| What it says | What to do |
| --- | --- |
| **This address may not be checked** | The address is in a private network the server is not connected to. Allow it in `KAZAMI_CHECKS_ALLOW` |
| **The system does not allow ping** | Run `sysctl -w net.ipv4.ping_group_range="0 2147483647"` on the server |
| **The agent needs an update** | Checks need an agent of the new version, see [updating](install) |
| **The certificate is signed by an unknown authority** | For your own certificate turn on **Do not check who signed the certificate** |
