---
title: Översikt
description: Startsidan: tre vyer och hur du bygger en egen uppsättning widgetar.
---

**Översikt** är den första sidan du ser när du har loggat in. Den svarar på en enda fråga – ”är allt bra just nu?” – och tar dig direkt till platsen där problemet finns.

## Översiktens tre vyer

Välj vy under **Inställningar → Allmänt → Översikt**. Valet är personligt: varje användare har sitt eget. Om du inte ser organisationens inställningar finns samma val i din profil.

| Vy | Passar för |
| --- | --- |
| **Klassisk** | Värdarnas diagram för vald period, larm, containrar, notiskanaler och källor. |
| **Enkel** | Systemets tillstånd på en skärm: vad som är trasigt, var resurserna tryter och vilka värdar som har problem. Passar både utvecklare och den som har jour. |
| **Egen** | Din egen uppsättning widgetar: de mätvärden, värdar, projekt, loggar, länkar och anteckningar du behöver. |

![Enkel översikt: status, problem, resurser och värdar](overview.jpg)

## Enkel

Högst upp finns statusraden: **Allt fungerar**, **Fungerar med varningar** eller **Det finns problem**. Bredvid ser du antalet värdar, containrar, larm och fel i loggar den senaste timmen. Varje tal leder till sitt avsnitt.

- **Kräver åtgärd** – aktiva larm, kraschade containrar, kanaler som inte levererar och källor utan projekt. Det mest brådskande står först.
- **Resurser** – för CPU, minne, disk och Load avg ser du den mest belastade värden och hur många fler som ligger över tröskeln. Load avg räknas i förhållande till antalet kärnor, så maskiner av olika storlek går att jämföra.
- **Värdar** – en tabell med de värdar som har problem och de mest belastade maskinerna överst.

> **Tips.** Kazami räknar aldrig fram medelvärden över flera värdar: ett medelvärde döljer problemet. Du ser alltid den enskilda maskinen.

## Egen

1. Välj vyn **Egen** och klicka på **Anpassa** högst upp på sidan.
2. **Lägg till widget** öppnar katalogen: ett mätvärde som tal eller diagram, de mest belastade värdarna, en värdkarta, en enskild värd eller ett projekt, fel i loggar, länkar, en anteckning.
3. I redigeringsläget har varje widget en storlek (S, M, L, XL), pilar för att flytta den, inställningar och en knapp för att ta bort den. Du kan också dra widgetarna i handtaget.
4. Varje ändring sparas direkt, och du får samma vy på en annan dator. **Klar** stänger redigeringsläget.

Tog du bort något av misstag? Längst ner visas en knapp som ångrar. **Återställ** hämtar tillbaka standarduppsättningen.
