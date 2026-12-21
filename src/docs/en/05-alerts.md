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

## Ready-made rules

Every organization starts with five rules: a host is silent, a disk is more than 90% full, a container is running out of memory, a container keeps restarting, a health check fails. Any of them can be changed, turned off or deleted. While there are no channels, alerts are visible only in Kazami.

At the end of the list are the checks of the hub itself: space on its disk, stores of data, channels that do not deliver, and rules with errors. They cannot be turned off, but they can be silenced.

## Rules

**Alerts → Rules → New rule**. Pick a metric and a threshold, or write a PromQL expression. Then set:

- **Whose data to check** — of the whole organization or of one project. Admins of a project can change its rules too;
- **Severity** — Critical, Warning or Info;
- **Duration** — how long the condition must hold before the alert fires;
- **Notification text** — you can use `{{host}}`, `{{value}}` and any other label.

The editor immediately shows whether the rule would have fired on data from the last few hours.

## Notifications

**Notifications** is where you decide where alerts go and who gets them.

- **Channels** — Telegram, Slack, Discord, email, webhook, PagerDuty and incident.io. Each has its own language of messages. The **Test** button sends a sample message.
- **Routes** decide which alert goes to which channel: for example, critical ones from Production go to the Telegram of the people on call, the rest to a shared Slack. An alert is checked from top to bottom and goes to the first route that fits. If none does, it takes the **Default** route.
- **Log** — what was sent, where and when, for the last 30 days.

> **Important.** A new channel gets nothing until you add it to at least one route.

Similar alerts come in one message. While an alert is firing and nobody has acknowledged it, the route sends reminders.

If a channel does not answer, the hub keeps trying for 40 minutes. A failing channel is shown in **Notifications** and becomes an alert itself.

### Telegram

1. Create a bot with @BotFather and copy its token.
2. Add the bot to a group, or make it an admin of a channel.
3. In the notification channel, enter the token and the chat: `@channel_name` or a number like `-1001234567890`.

### Webhook

The hub sends a `POST` with JSON for every alert. If a secret is set, the header `X-Kazami-Signature` has `t=<time>,v1=<signature>`: an HMAC-SHA256 of the string `<time>.<body>`.

## Messages to you

**Profile → My notifications** — email and Telegram messages that only you get. They are off by default.

- For Telegram, press **Link**, open the bot and press Start. The organization needs a Telegram channel that is on.
- **Only my projects** leaves out alerts of projects whose team you are not in.
- **Quiet hours** — only critical alerts come until they end, the others wait.
