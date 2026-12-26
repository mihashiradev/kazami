---
title: Kontroller och statussidan
description: Hur du bevakar om webbplatser och portar svarar, och hur du visar det för kunderna.
---

## Vad kontrollerna gör

En kontroll anropar en adress varje halvminut och märker när den slutar svara. Avsnittet **Kontroller** visar alla adresser på en gång: tillståndet, de senaste 30 dagarna, svarstiden och hur länge certifikatet gäller.

| Typ | Vad som kontrolleras | Exempel på adress |
| --- | --- | --- |
| **Webbplats** | Sidan svarar med en godkänd kod och innehåller texten du behöver | `https://shop.example.com` |
| **Port** | Det går att ansluta till porten | `mail.example.com:993` |
| **Ping** | Adressen svarar på ping | `10.0.0.1` |
| **DNS** | Det finns en post med värdet du behöver | `shop.example.com` |

![Avsnittet ”Kontroller”](checks.jpg)

## Lägg till en kontroll

1. Tryck på **Kontroller → Lägg till kontroll**, välj typ och ange adressen.
2. Tryck på **Testa**: hubben anropar adressen direkt och visar resultatet.
3. Tryck på **Lägg till**. Resten kan du lämna som det är.

För en webbplats är koderna 200 till 399 godkända. Andra koder och en text som måste finnas på sidan anger du under **Mer**. Anslutningen till en port kan vara krypterad, och då bevakar Kazami även dess certifikat.

Ett enstaka fel betyder ingenting: adressen kontrolleras igen efter två sekunder, och först två misslyckade försök i rad räknas som ett fel.

> **Tips.** Projektets och organisationens administratörer lägger till kontroller. Alla som får se projektets värdar ser dem.

## Vem som kontrollerar

- **Hubben** ser det som besökarna ser, om den körs på en annan server.
- **En värd** är agenten på din server. Den ser adresserna i sitt eget nätverk: en administrationspanel, en databas, en router. Du behöver inte öppna dem utåt.

Agenten kontrollerar adresser på internet, på sin egen server och i de nätverk som servern är ansluten till. Serverns ägare tillåter andra privata nätverk med variabeln `KAZAMI_CHECKS_ALLOW`, till exempel `10.0.5.0/24,10.0.7.3`. Värdet `off` förbjuder alla kontroller från servern. På servern med hubben lägger du till raden i `/opt/kazami/.env` och kör `docker compose up -d` där.

När agenten tystnar visar kontrollen **inga data**, inte ett fel: webbplatsen kan må bra. För den tysta värden finns ett eget larm.

## Kontrollens sida

- **Tillgänglighet och svarstid** under vald period. Den streckade linjen är samma tid i går.
- **Vad den består av** för en webbplats: DNS, anslutning, TLS, väntan och hämtning. Där ser du vad som är långsamt, nätverket eller själva programmet.
- **Tillgänglighet per dag** under 90 dagar. Andelen räknas på kontrollerna som faktiskt gjordes. Dagar då kontrollen var pausad och dagar utan data räknas inte.
- **När den var nere**: orsaken, starten och längden för varje fel.

Tryck på **Pausa** under ett underhåll: då påverkar kontrollen inte statistiken och skickar inga larm.

## Larm

Varje organisation har redan två regler: **Adressen svarar inte** och **Certifikatet går snart ut**. Den första säger till om ett fel inom en minut. Den andra varnar två veckor i förväg, och för ett certifikat med kort giltighetstid när en fjärdedel av tiden återstår. Du kan ändra dem precis som [de andra reglerna](alerts).

Kontrollernas resultat är vanliga mätvärden, så du kan lägga till dem på en dashboard:

| Mätvärde | Vad det betyder |
| --- | --- |
| `probe_success` | 1 – adressen svarar, 0 – den svarar inte |
| `probe_duration_seconds` | Hur lång tid svaret tog |
| `probe_http_duration_seconds` | Samma sak uppdelat i faser, etiketten `phase` |
| `probe_http_status_code` | Svarskoden |
| `probe_ssl_earliest_cert_expiry` | När certifikatet går ut |

Alla har etiketterna `check` (namnet), `target` (adressen), `kind`, `from` (vem som kontrollerar) och `project`.

## Statussidan

Det är en öppen sida för kunder och kollegor: de behöver inte logga in i Kazami. Skapa den under **Kontroller → Statussidor**, välj kontroller och ge dem begripliga namn.

Sidan visar vad som fungerar nu, tillgängligheten per dag och felen under 30 dagar. Den visar **inte** adresser, orsaker till fel, projekt eller värdar. Den uppdateras av sig själv en gång i minuten.

Sidans adress är `/status/` följt av namnet du har valt. En dold sida öppnas inte ens med länken. Organisationens administratörer skapar de här sidorna.

> **Viktigt.** Det är hubben själv som visar sidan. När hubben är nere öppnas inte heller sidan, så kör hubben på en annan plats än det den bevakar.

## Stänga av kontroller helt

Om du inte behöver kontroller stänger hubbens ägare av dem under **Inställningar → Data och backuper → Funktioner**, för alla organisationer på en gång. Då gäller följande:

- hubben och agenterna slutar kontrollera adresserna;
- avsnittet **Kontroller**, de färdiga reglerna och sökträffarna försvinner;
- öppna larm från kontroller stängs utan meddelande om att de är återställda: ingen vet om adressen svarar;
- statussidan meddelar att den är avstängd.

Inställningarna för kontroller och sidor finns kvar, liksom historiken. När kontrollerna slås på igen har diagrammen en lucka för den tiden.

## Om en kontroll inte fungerar

| Vad som står | Vad du gör |
| --- | --- |
| **Adressen får inte kontrolleras** | Adressen ligger i ett privat nätverk som servern inte är ansluten till. Tillåt den i `KAZAMI_CHECKS_ALLOW` |
| **Systemet tillåter inte ping** | Kör `sysctl -w net.ipv4.ping_group_range="0 2147483647"` på servern |
| **Agenten behöver uppdateras** | Kontroller kräver en agent av den nya versionen, se [uppdatering](install) |
| **Certifikatet är signerat av en okänd utfärdare** | För ett eget certifikat slår du på **Kontrollera inte vem som har signerat certifikatet** |
