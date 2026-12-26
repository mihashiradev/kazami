---
title: Veelgestelde vragen en sneltoetsen
description: Korte antwoorden op veelgestelde vragen.
---

## Sneltoetsen

| Toetsen | Actie |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> of <kbd>⌘</kbd> <kbd>K</kbd> | Zoeken in hosts, containers, alerts, dashboards, onderdelen en documentatie |
| <kbd>/</kbd> | Opent ook het zoekvenster, als de cursor niet in een invoerveld staat |
| <kbd>Esc</kbd> | Een dialoogvenster, een menu of de details van een logregel sluiten |

## Veelgestelde vragen

### Een host is offline. Wat controleer ik?

Kijk of de container van de agent draait: `docker ps | grep kazami-agent`. Zo ja, controleer dan of de server het adres van de hub kan bereiken en of een firewall de poort niet blokkeert.

Kijk daarna wat de agent zelf zegt: `docker logs kazami-agent`. Daar staat de oorzaak: een verkeerde sleutel, een onbereikbaar adres of een host die uit Kazami is verwijderd.

### Waarom kreeg ik geen melding?

Controleer drie dingen: de alert is echt **afgegaan** en niet **wachtend**, hij is niet **gedempt**, en de route bij **Alerts → Meldingen** leidt naar het juiste kanaal. Met de knop **Testen** bij het kanaal zie je of berichten aankomen.

### Hoe werk ik Kazami bij?

De hub meldt een nieuwe versie bij **Instellingen → Algemeen**. Wat je daarna doet, staat in [De hub installeren en bijwerken](install#bijwerken).

### Hoelang worden gegevens bewaard?

Zolang als is ingesteld bij **Instellingen → Gegevens en back-ups → Bewaartermijn**. Een project kan een eigen termijn hebben. Zijn oude metrics uitgedund, dan toont een grafiek over maanden gemiddelden in plaats van elk punt. Een waarschuwing onder de grafiek vermeldt dat.

### Hoe wijzig ik de taal van de interface?

**Instellingen → Algemeen → Taal**. De pagina wordt opnieuw geladen in de gekozen taal.

### Hoe schakel ik het donkere thema in?

Klik linksonder op je naam en kies **Donker**. **Systeem** volgt het thema van je computer. De keuze geldt voor deze browser, in een andere kies je apart.

### Waar wijzig ik mijn wachtwoord of schakel ik de tweede factor in?

In **Profiel**: het accountmenu linksonder → **Profiel**.
