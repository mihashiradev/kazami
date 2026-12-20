---
title: Alerts and notifications
description: How rules work, what to do with a firing alert and where notifications go.
---

## How alerts work

An **alert rule** is a condition on a metric — for example, "disk usage above 90% for more than 5 minutes". The hub evaluates rules continuously.

| State | What it means |
| --- | --- |
| **Pending** | The condition is met but hasn't lasted long enough yet. No notification is sent. |
| **Firing** | The condition holds — a notification has been sent. |
| **Acked** | Someone has taken the alert. Everyone else can see who. |
| **Silenced** | Notifications for the alert are temporarily muted. |

When the condition is no longer met, the alert clears on its own and you get a "Resolved" notification.

![Alerts](alerts.jpg)

## What to do when an alert fires

1. Open the alert to see the metric chart, the host and the firing history.
2. Click **Acknowledge** so your teammates know someone is already on it.
3. Fix the problem. If it'll take a while, turn on **Silence** for an hour or until morning so notifications don't get in the way.

> **Important.** Silence only mutes notifications. The alert keeps firing in the interface until the problem goes away.

## Rules

**Alerts → Rules → New rule**. Pick a metric and a threshold, or write a PromQL expression. Then set:

- **Severity** — Critical, Warning or Info;
- **Duration** — how long the condition must hold before the alert fires;
- **Notification text** — you can use `{{host}}` and `{{value}}`.

The editor immediately shows whether the rule would have fired on data from the last few hours.

## Notifications

**Notifications** is where you decide where alerts go and who gets them.

- **Channels** — Telegram, Slack, Discord, email, webhook, PagerDuty and incident.io. The **Test** button sends a test message.
- **Routes** decide which alert goes to which channel: for example, critical alerts from Production go to the on-call Telegram, and everything else goes to the shared Slack.

If a channel stops delivering, you'll see it in **Notifications** and in the **Needs attention** block on the Overview.
