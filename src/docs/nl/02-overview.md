---
title: Overzicht
description: De startpagina: drie weergaven en hoe je je eigen set widgets samenstelt.
---

**Overzicht** is de eerste pagina die je na het inloggen ziet. Die beantwoordt één vraag, “is alles nu in orde?”, en brengt je meteen naar de plek waar het probleem zit.

## Drie weergaven van het overzicht

Je kiest de weergave bij **Instellingen → Algemeen → Overzicht**. Het is een persoonlijke instelling: elke gebruiker heeft een eigen weergave. Kun je niet bij de instellingen van de organisatie, dan vind je dezelfde keuze in je profiel.

| Weergave | Waarvoor |
| --- | --- |
| **Klassiek** | Grafieken van hosts voor de gekozen periode, alerts, containers, meldingskanalen en bronnen. |
| **Eenvoudig** | De toestand van je systeem op één scherm: wat stuk is, waar resources opraken en welke hosts problemen hebben. Handig voor ontwikkelaars en voor wie dienst heeft. |
| **Eigen** | Je eigen set widgets: de metrics, hosts, projecten, logs, links en notities die jij nodig hebt. |

![Eenvoudig overzicht: status, problemen, resources en hosts](overview.jpg)

## Eenvoudige weergave

Bovenaan staat de status: **Alles werkt**, **Werkt, met waarschuwingen** of **Er zijn storingen**. Daarnaast zie je het aantal hosts, containers, alerts en fouten in logs van het afgelopen uur. Elk getal is een link naar het bijbehorende onderdeel.

- **Vraagt aandacht**: afgegane alerts, gecrashte containers, kanalen die niets bezorgen en bronnen zonder project. Het dringendste staat bovenaan.
- **Resources**: voor CPU, geheugen, schijf en Load avg zie je de drukste host en hoeveel andere hosts boven de drempel zitten. Load avg wordt afgezet tegen het aantal cores, zodat je grote en kleine machines kunt vergelijken.
- **Hosts**: een tabel met bovenaan de hosts met problemen en de drukste machines.

> **Tip.** Kazami rekent nooit een gemiddelde over hosts uit: een gemiddelde verbergt het probleem. Je ziet altijd om welke machine het gaat.

## Eigen weergave

1. Kies de weergave **Eigen** en klik bovenaan de pagina op **Aanpassen**.
2. **Widget toevoegen** opent de catalogus: een metric als getal of grafiek, de drukste hosts, een hostkaart, één host of project, fouten in logs, links, een notitie.
3. In de bewerkmodus kies je per widget de grootte (S, M, L, XL). Met de pijlen verplaats je de widget en er zijn knoppen voor instellingen en verwijderen. Je kunt widgets ook aan de greep verslepen.
4. Elke wijziging wordt meteen opgeslagen en op een andere computer zie je dezelfde weergave. **Klaar** sluit de bewerkmodus.

Per ongeluk iets verwijderd? Onderaan verschijnt een knop om dat ongedaan te maken. **Resetten** haalt de standaardset terug.
