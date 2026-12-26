---
title: Larm och notiser
description: Hur reglerna fungerar, vad du gör med ett aktivt larm och vart notiserna går.
---

## Så fungerar larmen

En **larmregel** är ett villkor för ett mätvärde eller för loggar, till exempel ”diskanvändningen är över 90 % i mer än 5 minuter” eller ”i loggarna står `database connection failed`”. Hubben utvärderar reglerna hela tiden.

| Tillstånd | Vad det betyder |
| --- | --- |
| **Väntar** | Villkoret är uppfyllt men har inte varat tillräckligt länge än. Ingen notis skickas. |
| **Larmar** | Villkoret håller i sig, en notis har skickats. |
| **Kvitterat** | Någon har tagit hand om larmet. Alla andra ser vem. |
| **Tystat** | Larmets notiser är tillfälligt avstängda. |

När villkoret inte längre är uppfyllt försvinner larmet av sig självt och du får notisen ”Återställt”.

![Larm](alerts.jpg)

## Vad du gör när ett larm utlöses

1. Öppna larmet: där finns mätvärdets diagram eller loggraden, värden och larmets historik.
2. Klicka på **Kvittera** så att kollegorna vet att någon redan arbetar med det.
3. Åtgärda problemet. Om det tar tid slår du på **Tysta** i en timme eller till i morgon, så att notiserna inte stör.

> **Viktigt.** En tystning stänger bara av notiserna. Larmet är fortfarande aktivt i gränssnittet tills problemet är borta.

## Färdiga regler

Varje organisation börjar med nio regler: en värd är tyst, en disk är över 90 % full, en disk eller en array är trasig, en containers minne håller på att ta slut, en container startar om hela tiden, en hälsokontroll misslyckas, ett program lämnar inga mätvärden, en [adress](checks) svarar inte, ett certifikat går snart ut. Alla går att ändra, stänga av eller radera. Så länge det inte finns några kanaler syns larmen bara i Kazami.

En organisation som skapades i en tidigare version kan sakna regeln om diskar. Lägg till den själv: välj mallen **Diskhälsa** i en ny regel.

Sist i listan står kontrollerna av hubben själv: utrymmet på dess disk, datalagren, kanaler som inte levererar och regler med fel. De går inte att stänga av, men de går att tysta.

## Regler

**Larm → Regler → Ny regel**. Välj ett mätvärde och en tröskel, eller skriv ett PromQL-uttryck. Ange sedan:

- **Vems data som kontrolleras** – hela organisationens eller ett enskilt projekts. Projektets administratörer kan också ändra dess regler;
- **Allvarsgrad** – Kritiskt, Varning eller Info;
- **I minst** – hur länge villkoret måste vara uppfyllt innan larmet utlöses;
- **Notistext** – du kan använda `{{host}}`, `{{value}}` och alla andra etiketter.

Redigeraren visar direkt om regeln skulle ha larmat på de senaste timmarnas data.

## Larm på loggar

Välj **Vad som ska kontrolleras → Ord i loggar** i en ny regel och lägg till ord eller fraser. Larmet utlöses när det kommer en loggrad med minst en av dem. Stora och små bokstäver spelar ingen roll.

| Du skriver | Regeln hittar |
| --- | --- |
| `connection reset` | Rader med den här frasen |
| `5**` | 500, 502, 503 och andra tresiffriga tal som börjar på 5, men inte 5432 och inte 512ms |
| `user * not found` | Vilket ord som helst i stället för den fristående asterisken |

- **Utom rader med** – ord som gör att en rad inte räknas.
- **Antal rader som ger larm** och **Inom** – till exempel 10 rader på 5 minuter, om ett enstaka fel inte är något problem.
- **Nivå, containrar och tjänster, värdar** – var regeln letar. Inget val betyder överallt.

Rader från varje container och tjänst räknas var för sig och får ett eget larm. Larmet försvinner av sig självt när det finns färre rader än tröskeln inom den valda tiden. Regeln ser bara nya rader, och bredvid den ser du vad de senaste timmarna hade gett.

I notisen finns själva raden och en länk som öppnar loggarna på rätt ställe, med raderna runt omkring.

> **Viktigt.** Loggraden skickas till kanalen som den är. Om dina loggar kan innehålla lösenord eller personuppgifter bör du välja ord och kanaler med omsorg.

### Larm på en beräkning

När det är ett tal som är viktigt och inte ord väljer du **Vad som ska kontrolleras → Beräkning** och skriver en fråga med en funktion, precis som i avsnittet **Loggar**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Hubben upprepar beräkningen var 30:e sekund över den valda tiden, till exempel de senaste 5 minuterna, och jämför med tröskeln. Med `by` får varje grupp ett eget larm. Värden med enhet som `1.5s` och `2KB` jämförs i sekunder och byte: för ”längre än 200 ms” är tröskeln 0.2. Tal utan enhet, som `duration_ms=200`, jämförs som de är: tröskeln är 200. Länken i notisen öppnar beräkningen för samma tid.

## Notiser

På fliken **Notiser** under **Larm** bestämmer du vart larmen går och vem som får dem.

- **Kanaler** – Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-post, webhook, PagerDuty och incident.io. Varje kanal har sitt eget meddelandespråk. Knappen **Testa** skickar ett provmeddelande.
- **Rutter** avgör vilket larm som går till vilken kanal: till exempel går kritiska larm från Produktion till jourens Telegram och resten till en gemensam Slack-kanal. Ett larm prövas uppifrån och ner och går till den första rutt som matchar. Om ingen gör det går larmet till rutten **Standard**.
- **Logg** – vad som skickades, vart och när, under de senaste 30 dagarna.

> **Viktigt.** En ny kanal får ingenting förrän du lägger till den i minst en rutt.

Liknande larm kommer i ett och samma meddelande. Så länge ett larm är aktivt och ingen har kvitterat det skickar rutten påminnelser.

Om en kanal inte svarar fortsätter hubben att försöka i 40 minuter. En kanal med fel syns under **Notiser** och blir själv ett larm.

### Telegram

1. Skapa en bot med @BotFather och kopiera dess token.
2. Lägg till boten i en grupp, eller gör den till administratör för en kanal.
3. Ange tokenen och chatten i notiskanalen: `@channel_name` eller ett nummer som `-1001234567890`.

### Andra meddelandetjänster

| Kanal | Vad du behöver |
| --- | --- |
| Slack, Discord, Mattermost | Adressen till en inkommande webhook från kanalens inställningar |
| Microsoft Teams | En adress från Workflows: mallen ”Send webhook alerts to a channel” |
| Matrix | Serverns adress, rummets id som `!abc:example.com` och en bots token. Bjud in boten till rummet först |
| ntfy | Serverns adress och ett ämne. På den publika ntfy.sh kan alla som känner till ämnets namn läsa det, så välj ett långt |
| Gotify | Serverns adress och ett programs token |
| Pushover | En användares eller en grupps nyckel och ett programs token |

I ntfy, Gotify och Pushover får kritiska larm hög prioritet.

### Webhook

Hubben skickar ett `POST` med JSON för varje larm. Om en hemlighet är angiven innehåller headern `X-Kazami-Signature` `t=<time>,v1=<signature>`: en HMAC-SHA256 av strängen `<time>.<body>`. För larm på loggar innehåller `alert.line` själva raden, dess tid och dess källa.

### Om själva hubben slutar fungera

Hubben skickar alla larm, så den kan inte berätta att den själv har slutat fungera. Det gör en agent på en annan server, en eller två räcker.

Det ställer du in i guiden **Värdar → Lägg till värd**: slå på **Om hubben slutar fungera** och kryssa för kanaler som redan finns, eller ange en annan adress. Kanalernas nycklar hamnar i kommandot. Därför kan bara den som får ändra kanaler lämna ut dem, och det sparas i ändringsloggen. E-post fungerar inte här: en agent har ingen e-postserver. Om du ändrar en kanal senare måste du skapa kommandot på nytt.

Om agenten redan körs lägger du till de här variablerna i kommandot som startar den.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=sv \
```

| Variabel | Betydelse |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | En bots token och chatten, samma som i en Telegram-kanal |
| `KAZAMI_WATCH_WEBHOOK` | En adress för ett `POST` med JSON, i samma form som hubben skickar. I stället för Telegram eller tillsammans med det |
| `KAZAMI_WATCH_CHANNELS` | Hubbens kanaler i ett enda ord, guiden skapar det |
| `KAZAMI_WATCH_AFTER` | Hur länge hubben ska vara tyst, `3m` som standard |
| `KAZAMI_WATCH_LANG` | Meddelandenas språk, till exempel `sv`; `en` som standard |

Kontrollera att meddelandena kommer fram:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Agenten frågar hubben var 20:e sekund och skriver en gång när den tystnar och en gång när den är tillbaka. Två agenter skickar två meddelanden, men om den ena tappar sin egen anslutning ser den andra fortfarande hubben. Det du ställer in för hand på servern stannar där, hubben känner inte till det.

> **Viktigt.** En agent på samma server som hubben slutar fungera samtidigt som den. I Kubernetes fungerar det inte: använd en agent på en server utanför klustret.

## Meddelanden till dig

**Profil → Mina notiser** – mejl, meddelanden i Telegram och notiser på skärmen som bara du får. De är avstängda som standard.

- För Telegram trycker du på **Koppla**, öppnar boten och trycker på Start. Organisationen behöver ha en aktiv Telegram-kanal.
- **I den här webbläsaren** – notiser på skärmen även när Kazami är stängt. De slås på för varje enhet för sig.
- **Bara mina projekt** utelämnar larm från projekt som du inte är med i.
- **Tysta timmar** – bara kritiska larm kommer fram, de andra väntar tills timmarna är slut.

### I telefonen

Öppna Kazami i telefonen och slå på **Profil → Mina notiser → I den här webbläsaren**. Knappen **Testa** skickar ett provmeddelande. På en iPhone eller iPad trycker du först på **Dela → Lägg till på hemskärmen** och öppnar Kazami därifrån: annars tillåter iOS inga notiser. iOS 16.4 eller senare krävs.

Ett tryck på en notis öppnar larmet. När du loggar ut från Kazami på en enhet stängs även dess notiser av.

> **Viktigt.** Hubben behöver HTTPS med ett vanligt certifikat: med `--tls-self-signed` slår webbläsarna inte på notiser. De levereras av tjänster från Google, Apple och Mozilla, så hubben måste nå internet. Texten är krypterad, och bara din enhet kan läsa den.
