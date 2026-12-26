---
title: Proiecte
description: Cum grupați hosturile și cum îi dați acces echipei.
---

Un **proiect** reunește hosturile, containerele, sursele și alertele unui sistem sau ale unui mediu. De obicei este Production, Staging, un produs separat sau un site.

## În interiorul unui proiect

Fiecare proiect are propriile taburi:

- **Sumar**: starea proiectului și ce necesită atenție;
- **Hosturi**, **Servicii** și **Containere**: numai mașinile și programele acestui proiect;
- **Alerte**: regulile proiectului și alertele declanșate;
- **Setări**: numele, descrierea, retenția datelor, membrii, sursele și cheile de ingestie.

## Membri și roluri

Puteți invita oameni într-un proiect cu un rol la nivel de proiect:

| Rol | Ce poate face |
| --- | --- |
| **Proprietar** | Tot, inclusiv ștergerea proiectului. |
| **Administrator** | Membri, chei, reguli de alertă. |
| **Inginer** | Hosturi, dashboarduri, silențieri și preluarea alertelor. |
| **Observator** | Numai vizualizare. |

> **Sfat.** Rolul din proiect se adaugă la rolul din organizație. De exemplu, un dezvoltator poate fi observator în toată organizația și inginer în proiectul lui.

## Schimbarea proiectului

Proiectul se alege deasupra meniului din stânga. Alegerea se aplică pentru sumar, hosturi, containere, dashboarduri, loguri și alerte, dar nu afectează interogările din **Metrici**. **Administrează proiectele** din aceeași listă deschide toate proiectele, cu starea lor.
