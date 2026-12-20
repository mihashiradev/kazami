---
title: Settings and access
description: Users, roles, SSO sign-in, interface language, backups.
---

Organization settings are available to admins and the owner: **Settings** at the bottom of the left menu.

![Settings → General](settings.jpg)

## General

- **Organization** — name, public hub URL, contact email.
- **Language** — Russian, Ukrainian or English. It's a personal setting and applies in this browser.
- **Time** — time zone, first day of the week, time format.
- **Overview** — which home page layout you see.

## Users and roles

**Users → Invite** — enter email addresses and a role. The invitation arrives by email.

Organization roles:

| Role | What they can do |
| --- | --- |
| **Owner** | Full access, including deleting the organization. |
| **Admin** | Everything except owning the organization. |
| **Engineer** | Hosts, dashboards, rules, responding to alerts. |
| **Viewer** | Can only view charts, logs and alerts. |

In **Roles and permissions** you can create a custom role and choose **No access**, **View** or **Edit** for each area.

## SSO sign-in

**SSO sign-in** connects Keycloak, Okta, Google Workspace, Azure AD and other providers over OIDC or SAML. Once it's set up, click **Test** — Kazami will try to sign in as a test user.

> **Important.** You can turn off password sign-in in **Security**, but only after a successful SSO test — otherwise nobody will be able to sign in.

## Security

Password length, required second factor, session length and IP access. This is also where you'll find the change log: who changed what in the settings.

## Data and backups

- **Retention** — how many days to keep metrics, logs and traces.
- **Backups** — the schedule and how many copies to keep. Copies are stored in S3: AWS, Cloudflare R2 or any S3-compatible storage (MinIO, Backblaze B2, Wasabi and others).

The **Test connection** button checks storage access step by step: endpoint, keys, bucket, write, read and delete.
