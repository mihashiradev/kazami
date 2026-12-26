---
title: FAQ and keyboard shortcuts
description: Short answers to common questions.
---

## Keyboard shortcuts

| Keys | Action |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> or <kbd>⌘</kbd> <kbd>K</kbd> | Search hosts, containers, alerts, dashboards, sections and help |
| <kbd>/</kbd> | Also opens search when the cursor isn't in an input field |
| <kbd>Esc</kbd> | Close a dialog, a menu or log line details |

## Common questions

### A host went offline. What should I check?

Make sure the agent container is running: `docker ps | grep kazami-agent`. If it is, check that the server can reach the hub address and that the ingest port isn't blocked by a firewall.

Then see what the agent itself says: `docker logs kazami-agent`. The reason is there: a wrong key, an unreachable address, or that the host was removed from Kazami.

### Why didn't I get a notification?

Check three things: the alert is actually **firing**, not **pending**; **Silence** isn't turned on for it; and the route in **Alerts → Notifications** leads to the right channel. The **Test** button on the channel shows whether messages get through.

### How do I update Kazami?

The hub tells about a new version in **Settings → General**. What to do next is in [Installing and updating the hub](install#updating).

### How long is data kept?

As long as set in **Settings → Data and backups → Retention**. A project can have its own retention period. If old metrics are downsampled, a chart for months shows averages instead of every point: a warning under the chart says so.

### How do I change the interface language?

**Settings → General → Language**. The page reloads in the selected language.

### How do I turn on the dark theme?

Click your name at the bottom left and choose **Dark**. **System** follows the theme of your computer. The choice is kept in this browser; in another one you make it separately.

### Where do I change my password or turn on the second factor?

In **Profile**: the account menu at the bottom left → **Profile**.
