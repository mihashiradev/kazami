---
title: Inställningar och åtkomst
description: Användare, roller, inloggning med SSO, e-post, lagringstid, backuper och granskningsloggen.
---

Organisationens inställningar är öppna för administratörer och ägaren: **Inställningar** längst ner i menyn till vänster.

![Inställningar → Allmänt](settings.jpg)

## Allmänt

- **Organisation** – namn, hubbens publika adress, kontaktadress.
- **Språk** – gränssnittets språk. Inställningen är personlig och gäller den här webbläsaren.
- **Tid** – tidszon, veckans första dag, tidsformat.
- **Översikt** – vilken vy startsidan har för dig.
- **Tjänster och containrar** – vilken av de två listorna som finns i menyn för hela organisationen, se [Värdar, tjänster och containrar](hosts).
- **E-postserver** – genom den skickas inbjudningar, lösenordsåterställningar och notiser. Spara inställningarna och klicka på **Skicka ett testmejl**. Om du byter serverns adress måste lösenordet anges igen.
- **Hubb** – versionen och adresserna för agenter och program. Hubbens ägare ser också hur mycket plats data tar och hur mycket som är ledigt på disken, får veta när det finns nya versioner och kan ändra loggens detaljnivå. Hur du uppdaterar står i [Installera och uppdatera hubben](install).

## Användare och roller

**Användare → Bjud in** – ange e-postadresser och en roll. Inbjudan kommer som ett mejl.

Rollerna i organisationen:

| Roll | Vad den får göra |
| --- | --- |
| **Ägare** | Full åtkomst, även att radera organisationen. |
| **Administratör** | Allt utom ägarskapet av organisationen. |
| **Tekniker** | Värdar, dashboards, regler, hantering av larm. Kan inte styra containrar. |
| **Läsare** | Kan bara titta på diagram, loggar och larm. |

Under **Roller och behörigheter** kan du skapa en egen roll och välja **Ingen åtkomst**, **Visa** eller **Redigera** för varje område.

## Inloggning med SSO

**Inloggning med SSO** ansluter Keycloak, Okta, Google Workspace, Azure AD och andra leverantörer via OIDC eller SAML. När allt är inställt klickar du på **Testa** – då försöker Kazami logga in som en testanvändare.

> **Viktigt.** Du kan stänga av inloggning med lösenord under **Säkerhet**, men bara efter ett godkänt SSO-test – annars kommer ingen in.

## Säkerhet

Lösenordets längd, krav på tvåfaktorsautentisering, sessionens längd och åtkomst per IP-adress. Här ställer du också in hur länge granskningsloggen sparas.

## Granskningslogg

Sidan **Granskningslogg** visar vem som har ändrat vad i organisationen samt inloggningar och nekade inloggningar. Filtrera posterna efter person, ämne och period. För ändrade inställningar visas det gamla och det nya värdet. **Ladda ner CSV** exporterar det du har filtrerat fram.

## Data

- **Lagringstid** – hur många dagar mätvärden, loggar och spårningar sparas. Ett projekt kan ha en egen lagringstid för mätvärden och loggar.
- **Funktioner** – vad som är på för hela hubben, för alla dess organisationer. Du väljer det först i guiden för grundinställning och ändrar det här. Blocket visas för ägarna till organisationen som skapades först.
  - **[Spårningar](data#spårningar)**. När de är avstängda försvinner avsnittet ur menyn och hubben nekar spårningar från program. Spårningar som redan är sparade finns kvar tills lagringstiden går ut, **Radera nu** tar bort dem direkt.
  - **[Upptidskontroller](checks)**. När de är avstängda frågar ingen adresserna, och avsnittet, de färdiga reglerna och statussidorna är också avstängda. Inställningarna och historiken finns kvar.
  - **[Kluster](clusters)**. De visar Docker Swarm och Kubernetes som helhet. Stänger du av dem försvinner avsnittet och de färdiga reglerna, och värdarna och tjänsterna syns som vanligt.
- **Glesa ut gamla mätvärden** – punkter som är äldre än den valda tiden ersätts med medelvärden över 5 minuter eller en timme. Diagram över flera månader laddas snabbare och tar flera gånger mindre plats. De högsta värdena sparas för sig, så `max_over_time` visar fortfarande korta toppar.

I nya organisationer är utglesningen på, efter 7 dagar och med 5 minuters steg. I organisationer som fanns före uppdateringen får du slå på den själv.

> **Viktigt.** De ursprungliga punkterna går inte att få tillbaka efter utglesningen. Därför ber hubben dig bekräfta när du slår på den eller väljer en kortare tid.

## Backuper

En backup är en kopia av hela hubben: alla organisationers inställningar, mätvärden och loggar. Den hanteras av ägarna till organisationen som skapades först.

1. Fyll i **Lagring för backuper**: Amazon S3, Cloudflare R2 eller någon annan S3-kompatibel lagring (MinIO, Backblaze B2, Wasabi med flera).
2. Klicka på **Testa anslutningen**. Hubben kontrollerar steg för steg adressen, nycklarna, bucketen och att det går att skriva, läsa och radera. Klicka sedan på **Spara**.
3. Slå på **Ta backuper**, välj tid och hur många kopior som ska behållas.

Hubben skickar bara det som inte redan finns i lagringen, så från och med den andra går backuperna snabbt. Varje kopia är ändå komplett: du behöver inte de andra för att återställa den. Är det ont om plats väljer du en kopia utan loggar eller med bara inställningar. Spårningar tas inte med i en backup förrän du slår på **Kopiera spårningar**: de är stora och blir snabbt inaktuella.

En misslyckad backup görs om efter 15 minuter. Om den också misslyckas får hubbens ägare ett mejl och **Det finns ingen färsk backup av hubben** visas under **Larm**.

> **Viktigt.** Backuperna krypteras med `KAZAMI_SECRET_KEY` från hubbens miljö. Förvara en kopia av nyckeln på en annan plats än hubben och backuperna. Utan den går de inte att öppna.

### Återställ hubben

Den nya maskinen behöver samma nyckel, åtkomst till lagringen och en tom datakatalog:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

För Amazon S3 använder du `--region` i stället för `--endpoint`. Starta sedan hubben som vanligt. Alla måste logga in på nytt. Om den gamla hubben fortfarande är igång stoppar du den, annars skickar båda notiser.

Användbara parametrar:

| Parameter | Vad den gör |
| --- | --- |
| `--list` | Visar vilka backuper som finns. |
| `--verify-only` | Hämtar och kontrollerar en backup utan att ändra något. |
| `--backup` | Tar den angivna backupen i stället för den senaste. |
| `--project acme/shop` | Hämtar tillbaka ett projekts data på en stoppad hubb. |

Kontrollera en backup med `--verify-only` minst en gång i månaden.

### Backup utan S3

`kazami-hub backup --to /mnt/backup` kopierar hubben till en katalog, till exempel på en annan disk. Hubben måste vara stoppad under tiden. Återställ från samma katalog: `kazami-hub restore --from /mnt/backup`.
