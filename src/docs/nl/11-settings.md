---
title: Instellingen en toegang
description: Gebruikers, rollen, inloggen met SSO, e-mail, bewaartermijnen, back-ups en het auditlog.
---

De instellingen van de organisatie zijn er voor beheerders en de eigenaar: **Instellingen** onderaan het menu links.

![Instellingen → Algemeen](settings.jpg)

## Algemeen

- **Organisatie**: naam, openbare URL van de hub, e-mailadres voor contact.
- **Taal**: de taal van de interface. Dit is een persoonlijke instelling die in deze browser geldt.
- **Tijd**: tijdzone, eerste dag van de week, tijdnotatie.
- **Overzicht**: welke weergave van de startpagina je ziet.
- **Services en containers**: welke van de twee lijsten in het menu van de hele organisatie staat, zie [Hosts, services en containers](hosts).
- **Mailserver**: via deze server worden uitnodigingen, links voor een nieuw wachtwoord en meldingen verstuurd. Sla de instellingen op en klik op **Testmail versturen**. Wijzig je het adres van de server, dan moet je het wachtwoord opnieuw invullen.
- **Hub**: de versie en de adressen voor agents en programma’s. Eigenaren van de hub zien ook hoeveel ruimte de gegevens innemen en hoeveel er op de schijf vrij is, horen het als er een nieuwe versie is en stellen het detailniveau van het log in. Hoe je bijwerkt, lees je in [De hub installeren en bijwerken](install).

## Gebruikers en rollen

**Gebruikers → Uitnodigen**: vul e-mailadressen en een rol in. De uitnodiging komt per e-mail.

Rollen in de organisatie:

| Rol | Wat die kan |
| --- | --- |
| **Eigenaar** | Volledige toegang, ook om de organisatie te verwijderen. |
| **Beheerder** | Alles behalve het eigendom van de organisatie. |
| **Engineer** | Hosts, dashboards, regels, reageren op alerts. Kan geen containers beheren. |
| **Lezer** | Kan alleen grafieken, logs en alerts bekijken. |

Bij **Rollen en rechten** kun je een eigen rol maken en per onderdeel kiezen: **Geen toegang**, **Bekijken** of **Bewerken**.

## Inloggen met SSO

Met **Inloggen met SSO** koppel je Keycloak, Okta, Google Workspace, Azure AD en andere providers via OIDC of SAML. Klik na het instellen op **Testen**: Kazami probeert dan in te loggen als testgebruiker.

> **Belangrijk.** Inloggen met een wachtwoord kun je uitschakelen bij **Beveiliging**, maar pas nadat de SSO-test is geslaagd. Anders kan niemand meer inloggen.

## Beveiliging

De lengte van wachtwoorden, een verplichte tweede factor, de duur van een sessie en toegang op IP-adres. Hier stel je ook in hoelang het auditlog wordt bewaard.

## Auditlog

De pagina **Auditlog** laat zien wie wat in de organisatie heeft gewijzigd, wie heeft ingelogd en wie werd geweigerd. Filter op persoon, onderwerp en periode. Bij gewijzigde instellingen zie je de oude en de nieuwe waarde. **CSV downloaden** exporteert wat je hebt gefilterd.

## Gegevens

- **Bewaartermijn**: hoeveel dagen metrics, logs en traces worden bewaard. Een project kan een eigen termijn voor metrics en logs hebben.
- **Functies**: wat er op de hele hub is ingeschakeld, voor alle organisaties. Je kiest dit eerst in de wizard en wijzigt het later hier. Dit blok is zichtbaar voor de eigenaren van de organisatie die als eerste is aangemaakt.
  - **[Traces](data#traces)**. Als ze uit staan, verdwijnt het onderdeel uit het menu en weigert de hub traces van programma’s. Al opgeslagen traces blijven tot hun termijn afloopt, **Nu verwijderen** wist ze meteen.
  - **[Uptimechecks](checks)**. Als ze uit staan, worden er geen adressen gecontroleerd en zijn ook het onderdeel, de kant-en-klare regels en de statuspagina’s uitgeschakeld. De instellingen en de historie blijven.
  - **[Clusters](clusters)**. Ze tonen Docker Swarm en Kubernetes als geheel. Schakel je ze uit, dan verdwijnen het onderdeel en de kant-en-klare regels. Hosts en services blijven gewoon zichtbaar.
- **Oude metrics uitdunnen**: punten die ouder zijn dan de gekozen termijn worden vervangen door gemiddelden over 5 minuten of een uur. Grafieken over maanden laden sneller en nemen veel minder ruimte in. De maximums worden apart bewaard, dus `max_over_time` toont nog steeds korte pieken.

In nieuwe organisaties staat uitdunnen aan, na 7 dagen met een stap van 5 minuten. In organisaties die al voor de update bestonden, schakel je het zelf in.

> **Belangrijk.** Na het uitdunnen zijn de oorspronkelijke punten niet terug te halen. Daarom vraagt de hub om een bevestiging als je het inschakelt of een kortere termijn kiest.

## Back-ups

Een back-up is een kopie van de hele hub: de instellingen, metrics en logs van alle organisaties. Back-ups worden beheerd door de eigenaren van de organisatie die als eerste is aangemaakt.

1. Vul **Back-upopslag** in: Amazon S3, Cloudflare R2 of een andere S3-compatibele opslag (MinIO, Backblaze B2, Wasabi enzovoort).
2. Klik op **Verbinding testen**. De hub controleert stap voor stap het endpoint, de sleutels, de bucket, en het schrijven, lezen en verwijderen. Klik daarna op **Opslaan**.
3. Schakel **Back-ups maken** in en kies het tijdstip en hoeveel kopieën je wilt bewaren.

De hub stuurt alleen wat nog niet in de opslag staat, daarom zijn de tweede back-up en alle volgende snel klaar. Toch is elke kopie compleet: om er een terug te zetten, heb je de andere niet nodig. Is de ruimte krap, kies dan een kopie zonder logs of met alleen de instellingen. Traces zitten pas in een back-up als je **Traces kopiëren** inschakelt: ze zijn groot en snel verouderd.

Een mislukte back-up probeert de hub na 15 minuten opnieuw. Mislukt die ook, dan krijgen de eigenaren van de hub een e-mail en verschijnt bij **Alerts** de alert **Er is geen recente back-up van de hub**.

> **Belangrijk.** Back-ups zijn versleuteld met `KAZAMI_SECRET_KEY` uit de omgeving van de hub. Bewaar een kopie van de sleutel buiten de hub en buiten de back-ups. Zonder sleutel zijn ze niet te openen.

### De hub herstellen

Op de nieuwe machine heb je dezelfde sleutel, toegang tot de opslag en een lege datamap nodig:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Voor Amazon S3 gebruik je `--region` in plaats van `--endpoint`. Start de hub daarna zoals altijd. Iedereen moet opnieuw inloggen. Draait de oude hub nog, stop die dan, anders sturen ze allebei meldingen.

Handige opties:

| Optie | Wat die doet |
| --- | --- |
| `--list` | Toont welke back-ups er zijn. |
| `--verify-only` | Downloadt en controleert een back-up zonder iets te wijzigen. |
| `--backup` | Neemt de opgegeven back-up in plaats van de laatste. |
| `--project acme/shop` | Zet de gegevens van één project terug op een gestopte hub. |

Controleer minstens één keer per maand een back-up met `--verify-only`.

### Back-up zonder S3

`kazami-hub backup --to /mnt/backup` kopieert de hub naar een map, bijvoorbeeld op een andere schijf. De hub moet daarvoor gestopt zijn. Terugzetten doe je met hetzelfde commando als hierboven: `kazami-hub restore --from /mnt/backup`.
