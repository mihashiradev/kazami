---
title: Kom igång
description: Vad Kazami är, hur delarna hänger ihop och vad du gör första dagen.
---

Kazami samlar in mätvärden, loggar och containrarnas tillstånd från dina servrar och visar allt på ett ställe. När något går fel skickar Kazami ett larm dit där du faktiskt ser det.

![Översikt: hela systemets hälsa på en skärm](overview.jpg)

## Så hänger Kazami ihop

| Del | Vad det är |
| --- | --- |
| **Hubb** | Kazamis server: den tar emot data, sparar dem och visar det här gränssnittet. |
| **Agent** | En liten container på varje värd. Den samlar in mätvärden från systemet och containrarna samt containrarnas loggar. |
| **Värd** | En maskin där agenten körs: en server, en virtuell maskin, en Raspberry Pi. |
| **Källa** | Allt som skickar data utan agent: OpenTelemetry, Prometheus, syslog. |
| **Projekt** | En grupp värdar och källor, till exempel Produktion, Staging eller Edge. Varje projekt har egna medlemmar och larm. |

## De första stegen

1. **Lägg till en värd.** Servern där skriptet installerade hubben finns redan i listan. För de andra går du till [Värdar](hosts) → **Lägg till värd**. Guiden ger dig ett enda `docker run`-kommando. Kör det på servern, så dyker värden upp i listan inom en minut.
2. **Dela in värdarna i projekt.** Då når larm och notiser rätt personer.
3. **Ställ in notiser.** Lägg till en kanal under **Larm → Notiser**: Telegram, Slack, Discord, e-post eller en webhook. Mer finns i [Larm och notiser](alerts).
4. **Bjud in teamet.** **Inställningar → Användare → Bjud in**. Rollerna beskrivs i [Inställningar och åtkomst](settings).

> **Tips.** Snabbast hittar du i Kazami med sökningen: tryck på <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> på Mac) eller <kbd>/</kbd> och börja skriva namnet på en värd, en container eller ett avsnitt.

## Vad färgerna betyder

- **Grön** – allt är bra.
- **Orange** – varning: ett värde är över sin tröskel, eller ett larm väntar på att kvitteras.
- **Röd** – fel: en värd svarar inte, en container har kraschat eller ett kritiskt larm är aktivt.
- **Grå** – inga data, eller så är objektet avstängt.

Färgerna betyder samma sak överallt: på översikten, i värdlistan, i diagrammen och bland larmen.
