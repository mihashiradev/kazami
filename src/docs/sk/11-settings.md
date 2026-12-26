---
title: Nastavenia a prístup
description: Používatelia, roly, prihlásenie cez SSO, pošta, uchovávanie dát, zálohy a auditný log.
---

Nastavenia organizácie majú k dispozícii správcovia a vlastník: **Nastavenia** dole v ľavom menu.

![Nastavenia → Všeobecné](settings.jpg)

## Všeobecné

- **Organizácia** – názov, verejná URL hubu, kontaktný e-mail.
- **Jazyk** – jazyk rozhrania, jeden z 15. Je to osobné nastavenie.
- **Čas** – časové pásmo, prvý deň týždňa, formát času.
- **Prehľad** – ktoré zobrazenie úvodnej stránky uvidíte.
- **Služby a kontajnery** – ktorý z dvoch zoznamov má v menu celá organizácia, pozri [Hosty, služby a kontajnery](hosts).
- **Poštový server** – posielajú sa cezeň pozvánky, obnovenie hesla a notifikácie. Uložte nastavenia a kliknite na **Poslať skúšobný e-mail**. Ak zmeníte adresu servera, heslo treba zadať znova.
- **Hub** – verzia a adresy pre agentov a programy. Vlastníci hubu vidia aj to, koľko miesta zaberajú dáta a koľko je na disku voľné, dozvedia sa o nových verziách a môžu zmeniť podrobnosť logu. Ako hub aktualizovať, nájdete v článku [Inštalácia a aktualizácia hubu](install).

## Používatelia a roly

**Používatelia → Pozvať** – zadajte e-mailové adresy a rolu. Pozvánka príde e-mailom.

Roly v organizácii:

| Rola | Čo môže |
| --- | --- |
| **Vlastník** | Plný prístup vrátane vymazania organizácie. |
| **Správca** | Všetko okrem vlastníctva organizácie. |
| **Technik** | Hosty, dashboardy, pravidlá, reakcia na alerty. Kontajnery ovládať nemôže. |
| **Čitateľ** | Iba prezerá grafy, logy a alerty. |

V časti **Roly a oprávnenia** si môžete vytvoriť vlastnú rolu a pre každú oblasť zvoliť **Bez prístupu**, **Čítanie** alebo **Úpravy**.

## Prihlásenie cez SSO

**Prihlásenie cez SSO** pripojí Keycloak, Okta, Google Workspace, Azure AD a ďalších poskytovateľov cez OIDC alebo SAML. Po nastavení kliknite na **Otestovať**: Kazami sa pokúsi prihlásiť ako skúšobný používateľ.

> **Dôležité.** Prihlásenie heslom môžete vypnúť v časti **Zabezpečenie**, ale až po úspešnom teste SSO. Inak sa neprihlási nikto.

## Zabezpečenie

Dĺžka hesla, povinný druhý faktor, trvanie relácie a prístup podľa IP. Nastavuje sa tu aj to, ako dlho uchovávať auditný log.

## Auditný log

Stránka **Auditný log** ukazuje, kto čo v organizácii zmenil, a tiež prihlásenia a odmietnuté prihlásenia. Záznamy sa dajú filtrovať podľa človeka, témy a obdobia. Pri zmenách nastavení vidíte starú aj novú hodnotu. **Stiahnuť CSV** exportuje to, čo ste vyfiltrovali.

## Dáta

- **Uchovávanie** – koľko dní uchovávať metriky, logy a trasy. Projekt môže mať pre metriky a logy vlastnú dobu uchovávania.
- **Funkcie** – čo je zapnuté na celom hube, pre všetky jeho organizácie. Prvýkrát to vyberáte v sprievodcovi prvotným nastavením, meníte to tu. Tento blok vidia vlastníci organizácie, ktorá vznikla ako prvá.
  - **[Trasovanie](data#trasovanie)**. Keď je vypnuté, sekcia zmizne z menu a hub trasy z programov odmieta. Už uložené trasy zostanú, kým neuplynie ich doba uchovávania, **Vymazať hneď** ich odstráni okamžite.
  - **[Kontroly dostupnosti](checks)**. Keď sú vypnuté, adresy nikto nekontroluje a vypnutá je aj sekcia, hotové pravidlá a stavové stránky. Nastavenia a história zostanú.
  - **[Klastre](clusters)**. Ukazujú Docker Swarm a Kubernetes ako celok. Keď ich vypnete, sekcia a hotové pravidlá zmiznú, hosty a služby zostanú ako bežné.
- **Zriediť staré metriky** – body staršie ako zvolená doba sa nahradia priemermi za 5 minút alebo za hodinu. Grafy za mesiace sa načítajú rýchlejšie a zaberú niekoľkonásobne menej miesta. Maximá sa ukladajú zvlášť, takže `max_over_time` ukáže krátke špičky aj naďalej.

V nových organizáciách je zriedenie zapnuté, po 7 dňoch s krokom 5 minút. V organizáciách, ktoré existovali už pred aktualizáciou, ho treba zapnúť ručne.

> **Dôležité.** Pôvodné body sa po zriedení už nedajú obnoviť. Preto si hub zapnutie aj skrátenie doby nechá potvrdiť.

## Zálohy

Záloha je kópia celého hubu: nastavení, metrík a logov všetkých organizácií. Spravujú ju vlastníci organizácie, ktorá vznikla ako prvá.

1. Vyplňte **Úložisko záloh**: Amazon S3, Cloudflare R2 alebo ľubovoľné úložisko kompatibilné s S3 (MinIO, Backblaze B2, Wasabi a ďalšie).
2. Kliknite na **Otestovať spojenie**. Hub postupne overí adresu, kľúče, bucket, zápis, čítanie a mazanie. Potom kliknite na **Uložiť**.
3. Zapnite **Vytvárať zálohy**, zvoľte čas a koľko kópií si nechať.

Hub posiela iba to, čo v úložisku ešte nie je, preto sú druhá záloha a všetky ďalšie rýchle. Každá kópia je však úplná: na obnovenie nepotrebujete ostatné. Ak je miesta málo, zvoľte kópiu bez logov alebo iba s nastaveniami. Trasy v zálohe nie sú, kým nezapnete **Zálohovať trasy**: sú veľké a rýchlo zastarajú.

Ak záloha zlyhá, hub to o 15 minút skúsi znova. Ak zlyhá aj druhý pokus, vlastníci hubu dostanú e-mail a v sekcii **Alerty** sa zobrazí **Chýba čerstvá záloha hubu**.

> **Dôležité.** Zálohy sú zašifrované kľúčom `KAZAMI_SECRET_KEY` z prostredia hubu. Jeho kópiu majte uloženú mimo hubu aj mimo záloh. Bez neho sa nedajú otvoriť.

### Obnovenie hubu

Nový stroj potrebuje ten istý kľúč, prístup k úložisku a prázdny adresár na dáta:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Pri Amazon S3 použite namiesto `--endpoint` voľbu `--region`. Potom spustite hub ako zvyčajne. Všetci sa musia znova prihlásiť. Ak starý hub ešte beží, zastavte ho, inak budú notifikácie posielať oba.

Užitočné voľby:

| Voľba | Čo robí |
| --- | --- |
| `--list` | Ukáže, aké zálohy existujú. |
| `--verify-only` | Stiahne a overí zálohu, nič pritom nezmení. |
| `--backup` | Použije zadanú zálohu namiesto poslednej. |
| `--project acme/shop` | Vráti dáta jedného projektu na zastavenom hube. |

Aspoň raz za mesiac overte zálohu s `--verify-only`.

### Záloha bez S3

`kazami-hub backup --to /mnt/backup` skopíruje hub do adresára, napríklad na iný disk. Hub pritom treba zastaviť. Obnovíte ho rovnakým spôsobom: `kazami-hub restore --from /mnt/backup`.
