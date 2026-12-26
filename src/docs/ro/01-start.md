---
title: Primii pași
description: Ce este Kazami, din ce este alcătuit și ce aveți de făcut în prima zi.
---

Kazami colectează metricile, logurile și starea containerelor de pe serverele dvs. și le arată într-un singur loc. Când ceva nu merge, trimite o alertă acolo unde o vedeți sigur.

![Sumar: starea întregului sistem pe un singur ecran](overview.jpg)

## Din ce este alcătuit Kazami

| Parte | Ce este |
| --- | --- |
| **Hub** | Serverul Kazami: primește datele, le păstrează și oferă această interfață. |
| **Agent** | Un container mic pe fiecare host. Colectează metricile sistemului și ale containerelor, plus logurile containerelor. |
| **Host** | O mașină pe care rulează agentul: un server, o mașină virtuală, un Raspberry Pi. |
| **Sursă** | Orice trimite date fără agent: OpenTelemetry, Prometheus, syslog. |
| **Proiect** | Un grup de hosturi și surse, de exemplu Production, Staging sau Edge. Fiecare proiect are propriii membri și propriile alerte. |

## Ce faceți mai întâi

1. **Adăugați un host.** Serverul pe care scriptul a instalat hubul este deja în listă. Pentru celelalte, deschideți [Hosturi](hosts) → **Adaugă host**. Asistentul vă dă o singură comandă `docker run`: rulați-o pe server și în cel mult un minut hostul apare în listă.
2. **Grupați hosturile în proiecte.** Astfel, alertele și notificările ajung la oamenii potriviți.
3. **Configurați notificările.** În **Alerte → Notificări** adăugați un canal: Telegram, Slack, Discord, email sau webhook. Detaliile sunt în [Alerte și notificări](alerts).
4. **Invitați echipa.** **Setări → Utilizatori → Invită**. Rolurile sunt descrise în [Setări și acces](settings).

> **Sfat.** Cea mai rapidă cale prin Kazami este căutarea: apăsați <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> pe Mac) sau <kbd>/</kbd> și începeți să scrieți numele unui host, al unui container sau al unei secțiuni.

## Ce înseamnă culorile

- **Verde**: totul este în regulă.
- **Portocaliu**: avertisment. O valoare a trecut de prag sau o alertă așteaptă să fie preluată.
- **Roșu**: defecțiune. Un host nu răspunde, un container a căzut sau este declanșată o alertă critică.
- **Gri**: nu există date sau obiectul este dezactivat.

Culorile înseamnă același lucru peste tot: în Sumar, în lista de hosturi, pe grafice și în alerte.
