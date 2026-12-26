---
title: Alerts and notifications
description: How rules work, what to do with a firing alert and where notifications go.
---

## How alerts work

An **alert rule** is a condition on a metric or on logs — for example, "disk usage above 90% for more than 5 minutes" or "the logs have `database connection failed`". The hub evaluates rules continuously.

| State | What it means |
| --- | --- |
| **Pending** | The condition is met but hasn't lasted long enough yet. No notification is sent. |
| **Firing** | The condition holds — a notification has been sent. |
| **Acked** | Someone has taken the alert. Everyone else can see who. |
| **Silenced** | Notifications for the alert are temporarily muted. |

When the condition is no longer met, the alert clears on its own and you get a "Resolved" notification.

![Alerts](alerts.jpg)

## What to do when an alert fires

1. Open the alert to see the metric chart or the line of the log, the host and the firing history.
2. Click **Acknowledge** so your teammates know someone is already on it.
3. Fix the problem. If it'll take a while, turn on **Silence** for an hour or until morning so notifications don't get in the way.

> **Important.** Silence only mutes notifications. The alert keeps firing in the interface until the problem goes away.

## Ready-made rules

Every organization starts with nine rules: a host is silent, a disk is more than 90% full, a disk or an array has failed, a container is running out of memory, a container keeps restarting, a health check fails, a program gives no metrics, an [address](checks) does not answer, a certificate ends soon. Any of them can be changed, turned off or deleted. While there are no channels, alerts are visible only in Kazami.

An organization made by an earlier version may have no rule about disks. Add it yourself: choose the **Disk health** template in a new rule.

At the end of the list are the checks of the hub itself: space on its disk, stores of data, channels that do not deliver, and rules with errors. They cannot be turned off, but they can be silenced.

## Rules

**Alerts → Rules → New rule**. Pick a metric and a threshold, or write a PromQL expression. Then set:

- **Whose data to check** — of the whole organization or of one project. Admins of a project can change its rules too;
- **Severity** — Critical, Warning or Info;
- **Duration** — how long the condition must hold before the alert fires;
- **Notification text** — you can use `{{host}}`, `{{value}}` and any other label.

The editor immediately shows whether the rule would have fired on data from the last few hours.

## Alerts on logs

In a new rule choose **What to check → Words in logs** and add words or phrases. The alert fires when a line with at least one of them comes to the logs. Case does not matter.

| You write | It finds |
| --- | --- |
| `connection reset` | Lines with this phrase |
| `5**` | 500, 502, 503 and other three-digit numbers that start with 5, but not 5432 and not 512ms |
| `user * not found` | Any word in place of the separate asterisk |

- **Except for lines with** — words that make a line not count.
- **How many lines and within what time** — for example, 10 lines in 5 minutes, if one error is not a problem yet.
- **Level, containers, services, hosts** — where to look. Empty means everywhere.

Lines of every container and service are counted separately, and each has its own alert. It clears on its own when there are fewer lines than the threshold within the chosen time. The rule sees only new lines, and next to it you see what the last few hours would give.

The notification has the line itself and a link: it opens the logs at this place, with the lines around it.

> **Important.** The line of the log is sent to the channel as it is. If your logs may have passwords or personal data, choose words and channels with care.

### Alert on a count

When a number matters and not words, choose **What to check → Count** and write a query with one function, as in the **Logs** section:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

The hub repeats the count every 30 seconds over the chosen time, such as the last 5 minutes, and compares it with the threshold. With `by` every group has its own alert. Values with units like `1.5s` and `2KB` are compared in seconds and bytes: for "longer than 200 ms" the threshold is 0.2. Numbers without units, like `duration_ms=200`, are compared as they are: the threshold is 200. The link in the notification opens this count for the same time.

## Notifications

The **Notifications** tab in **Alerts** is where you decide where alerts go and who gets them.

- **Channels** — Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, email, webhook, PagerDuty and incident.io. Each has its own language of messages. The **Test** button sends a sample message.
- **Routes** decide which alert goes to which channel: for example, critical ones from Production go to the Telegram of the people on call, the rest to a shared Slack. An alert is checked from top to bottom and goes to the first route that fits. If none does, it takes the **Default** route.
- **Log** — what was sent, where and when, for the last 30 days.

> **Important.** A new channel gets nothing until you add it to at least one route.

Similar alerts come in one message. While an alert is firing and nobody has acknowledged it, the route sends reminders.

If a channel does not answer, the hub keeps trying for 40 minutes. A failing channel is shown in **Notifications** and becomes an alert itself.

### Telegram

1. Create a bot with @BotFather and copy its token.
2. Add the bot to a group, or make it an admin of a channel.
3. In the notification channel, enter the token and the chat: `@channel_name` or a number like `-1001234567890`.

### Other messengers

| Channel | What you need |
| --- | --- |
| Slack, Discord, Mattermost | The address of an incoming webhook from the settings of the channel |
| Microsoft Teams | An address from Workflows: the template “Send webhook alerts to a channel” |
| Matrix | The server address, the ID of a room like `!abc:example.com` and the token of a bot. Invite the bot to the room first |
| ntfy | The server address and a topic. On the public ntfy.sh anybody who knows the name of a topic can read it, so choose a long one |
| Gotify | The server address and an application token |
| Pushover | The key of a user or a group and an application token |

In ntfy, Gotify and Pushover critical alerts have a high priority.

### Webhook

The hub sends a `POST` with JSON for every alert. If a secret is set, the header `X-Kazami-Signature` has `t=<time>,v1=<signature>`: an HMAC-SHA256 of the string `<time>.<body>`. For alerts on logs `alert.line` has the line itself, its time and its source.

### If the hub itself goes down

The hub sends all alerts, so it cannot tell about its own end. An agent on another server does it, one or two of them are enough.

The wizard **Hosts → Add host** does it: turn on **If the hub goes down** and tick channels that are set up already, or enter another address. The keys of the channels go into the command, so only a person who may change channels can do it, and the audit log has it. Mail does not work here: an agent has no mail server. If you change a channel later, make a new command.

For an agent that works already, add these variables to the command that starts it.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=en \
```

| Variable | Meaning |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | The token of a bot and the chat, the same as in a Telegram channel |
| `KAZAMI_WATCH_WEBHOOK` | An address for a `POST` with JSON, in the same form as the hub sends. It can be used instead of Telegram or together with it |
| `KAZAMI_WATCH_CHANNELS` | Channels of the hub in one word, the wizard makes it |
| `KAZAMI_WATCH_AFTER` | How long the hub has to be silent, `3m` by default |
| `KAZAMI_WATCH_LANG` | Language of the messages, for example `de`; `en` by default |

Check that messages arrive:

```bash
docker exec kazami-agent kazami-agent watch-test
```

The agent asks the hub every 20 seconds and writes once when it goes silent and once when it is back. Two agents write two messages, but if one of them loses its own connection, the other still sees the hub. What you set on the server by hand stays there, the hub does not know it.

> **Important.** An agent on the same server as the hub goes down together with it. In Kubernetes this does not work, use an agent on a server outside the cluster.

## Messages to you

**Profile → My notifications** — email, Telegram messages and notifications on the screen that only you get. They are off by default.

- For Telegram, press **Link**, open the bot and press Start. The organization needs a Telegram channel that is on.
- **In this browser** — notifications on the screen even when Kazami is closed. They are turned on separately on each device.
- **Only my projects** leaves out alerts of projects whose team you are not in.
- **Quiet hours** — only critical alerts come until they end, the others wait.

### On your phone

Open Kazami on the phone and turn on **Profile → My notifications → In this browser**. The **Test** button sends a sample message. On an iPhone or iPad press **Share → Add to Home Screen** first and open Kazami from there: otherwise iOS does not allow notifications. iOS 16.4 or later is needed.

A tap on a notification opens the alert. Signing out of Kazami on a device turns its notifications off too.

> **Important.** The hub needs HTTPS with an ordinary certificate: with `--tls-self-signed` browsers do not turn notifications on. Services of Google, Apple and Mozilla deliver them, so the hub needs access to the internet. The text is encrypted, only your device can read it.
