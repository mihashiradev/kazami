---
title: Vanliga frågor och kortkommandon
description: Korta svar på vanliga frågor.
---

## Kortkommandon

| Tangenter | Åtgärd |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> eller <kbd>⌘</kbd> <kbd>K</kbd> | Sök bland värdar, containrar, larm, dashboards, avsnitt och hjälp |
| <kbd>/</kbd> | Öppnar också sökningen när markören inte står i ett inmatningsfält |
| <kbd>Esc</kbd> | Stäng en dialogruta, en meny eller en öppnad loggrad |

## Vanliga frågor

### En värd är offline. Vad ska jag kontrollera?

Se till att agentens container är igång: `docker ps | grep kazami-agent`. Är den det kontrollerar du att servern når hubbens adress och att mottagningsporten inte är stängd i en brandvägg.

Titta sedan på vad agenten själv skriver: `docker logs kazami-agent`. Där står orsaken: fel nyckel, en adress som inte går att nå eller att värden är borttagen från Kazami.

### Varför fick jag ingen notis?

Kontrollera tre saker: att larmet verkligen **larmar** och inte bara **väntar**, att det inte är **tystat** och att rutten under **Larm → Notiser** leder till rätt kanal. Knappen **Testa** på kanalen visar om meddelandena kommer fram.

### Hur uppdaterar jag Kazami?

Hubben berättar om en ny version under **Inställningar → Allmänt**. Vad du gör sedan står i [Installera och uppdatera hubben](install#uppdatering).

### Hur länge sparas data?

Så länge som är inställt under **Inställningar → Data och backuper → Lagringstid**. Ett projekt kan ha en egen lagringstid. Om gamla mätvärden är utglesade visar ett diagram över flera månader medelvärden i stället för varje punkt, och då står det under diagrammet.

### Hur byter jag språk i gränssnittet?

**Inställningar → Allmänt → Språk**. Sidan laddas om på det valda språket.

### Hur slår jag på det mörka temat?

Klicka på ditt namn längst ner till vänster och välj **Mörkt**. **System** följer datorns tema. Valet sparas i den här webbläsaren, i en annan gör du det för sig.

### Var byter jag lösenord eller slår på tvåfaktorsautentisering?

I **Profil**: kontomenyn längst ner till vänster → **Profil**.
