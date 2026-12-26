---
title: Beállítások és hozzáférés
description: Felhasználók, szerepkörök, SSO-bejelentkezés, levelezés, az adatok megőrzése, mentések és az auditnapló.
---

A szervezet beállításait az adminisztrátorok és a tulajdonos éri el: **Beállítások** a bal oldali menü alján.

![Beállítások → Általános](settings.jpg)

## Általános

- **Szervezet** — név, a hub nyilvános címe, kapcsolattartási e-mail-cím.
- **Nyelv** — a menük, a feliratok és az értesítések nyelve a felületen. Személyes beállítás, erre a böngészőre érvényes.
- **Idő** — időzóna, a hét első napja, időformátum.
- **Áttekintés** — a kezdőlap melyik elrendezését látja.
- **Szolgáltatások és konténerek** — a két lista közül melyik szerepel a teljes szervezet menüjében, lásd [Gazdagépek, szolgáltatások és konténerek](hosts).
- **Levelezőszerver** — ezen keresztül mennek ki a meghívók, a jelszó-visszaállítások és az értesítések. Mentse a beállításokat, és kattintson a **Tesztlevél küldése** gombra. Ha módosítja a szerver címét, a jelszót újra meg kell adni.
- **Hub** — a verzió, valamint az ügynökök és a programok által használt címek. A hub tulajdonosai azt is látják, mennyi helyet foglalnak az adatok, és mennyi a szabad hely a lemezen, értesülnek az új verziókról, és módosíthatják a napló részletességét. A frissítésről [A hub telepítése és frissítése](install) cikk szól.

## Felhasználók és szerepkörök

**Felhasználók → Meghívás** — adja meg az e-mail-címeket és egy szerepkört. A meghívó e-mailben érkezik.

A szervezet szerepkörei:

| Szerepkör | Mit tehet |
| --- | --- |
| **Tulajdonos** | Teljes hozzáférés, a szervezet törlése is. |
| **Adminisztrátor** | Minden, kivéve a szervezet tulajdonjogát. |
| **Mérnök** | Gazdagépek, irányítópultok, szabályok, a riasztások kezelése. Konténereket nem vezérelhet. |
| **Megtekintő** | Csak megnézheti a grafikonokat, a naplókat és a riasztásokat. |

A **Szerepkörök és jogok** oldalon egyéni szerepkört hozhat létre, és területenként választhat: **Nincs hozzáférés**, **Megtekintés** vagy **Szerkesztés**.

## SSO-bejelentkezés

Az **SSO-bejelentkezés** oldalon a Keycloak, az Okta, a Google Workspace, az Azure AD és más szolgáltatók csatlakoztathatók OIDC-n vagy SAML-en. A beállítás után kattintson a **Teszt** gombra: a Kazami megpróbál tesztfelhasználóként bejelentkezni.

> **Fontos.** A jelszavas bejelentkezés a **Biztonság** oldalon kikapcsolható, de csak sikeres SSO-teszt után: különben senki sem tudna belépni.

## Biztonság

A jelszó hossza, a kötelező második faktor, a munkamenet hossza és a hozzáférés IP-cím szerint. Itt adható meg az is, mennyi ideig őrizze meg a Kazami az auditnaplót.

## Auditnapló

Az **Auditnapló** oldal megmutatja, ki mit módosított a szervezetben, valamint a bejelentkezéseket és az elutasított bejelentkezéseket. A bejegyzések személy, téma és időszak szerint szűrhetők. A beállítások módosításainál a régi és az új érték is látható. A **CSV letöltése** a leszűrt bejegyzéseket exportálja.

## Adatok

- **Adatok megőrzése** — hány napig maradjanak meg a metrikák, a naplók és a nyomkövetések. Egy projektnek saját megőrzési ideje lehet a metrikákra és a naplókra.
- **Funkciók** — mi legyen bekapcsolva a teljes hubon, minden szervezeténél. Először a telepítési varázslóban választja ki, itt módosíthatja. Ezt a blokkot az elsőként létrehozott szervezet tulajdonosai látják.
  - **[Nyomkövetések](data#nyomkövetések)**. Kikapcsolva a szakasz eltűnik a menüből, és a hub nem fogad nyomkövetéseket a programoktól. A már tárolt nyomkövetések a megőrzési idejük végéig megmaradnak, a **Törlés most** azonnal törli őket.
  - **[Elérhetőségi ellenőrzések](checks)**. Kikapcsolva senki sem kérdezi le a címeket, és a szakasz, a kész szabályok meg az állapotoldalak sem működnek. A beállítások és az előzmények megmaradnak.
  - **[Klaszterek](clusters)**. Egészében mutatják a Docker Swarmot és a Kubernetest. Kikapcsolva a szakasz és a kész szabályok eltűnnek, a gazdagépek és a szolgáltatások a szokásos módon láthatók maradnak.
- **Régi metrikák ritkítása** — a megadott időnél régebbi pontok helyére 5 perces vagy egyórás átlagok kerülnek. A több hónapos grafikonok gyorsabban betöltődnek, és többször kevesebb helyet foglalnak. A maximumok külön megmaradnak, ezért a `max_over_time` a rövid csúcsokat továbbra is megmutatja.

Az új szervezetekben a ritkítás be van kapcsolva: 7 nap után, 5 perces lépésközzel. A frissítés előtt is létező szervezetekben kézzel kell bekapcsolni.

> **Fontos.** Ritkítás után az eredeti pontok nem hozhatók vissza. Ezért a hub megerősítést kér a bekapcsoláshoz és a rövidebb idő választásához.

## Mentések

A mentés a teljes hub másolata: minden szervezet beállításai, metrikái és naplói. Az elsőként létrehozott szervezet tulajdonosai kezelik.

1. Töltse ki **A mentések tárhelye** részt: Amazon S3, Cloudflare R2 vagy bármelyik S3-kompatibilis tárhely (MinIO, Backblaze B2, Wasabi és mások).
2. Kattintson a **Kapcsolat tesztelése** gombra. A hub lépésenként ellenőrzi a címet, a kulcsokat, a bucketet, az írást, az olvasást és a törlést. Ezután kattintson a **Mentés** gombra.
3. Kapcsolja be a **Mentések készítése** beállítást, válassza ki az időpontot, és hogy hány mentés maradjon meg.

A hub csak azt küldi el, ami még nincs a tárhelyen, ezért a második és a további mentések gyorsak. Ennek ellenére minden mentés teljes: a visszaállításához nincs szükség a többire. Ha kevés a hely, válasszon naplók nélküli vagy csak a beállításokat tartalmazó mentést. A nyomkövetések nem kerülnek a mentésbe, amíg be nem kapcsolja a **Nyomkövetések mentése** beállítást: nagyok, és gyorsan elavulnak.

A sikertelen mentést a hub 15 perc múlva megismétli. Ha az sem sikerül, a hub tulajdonosai e-mailt kapnak, a **Riasztások** oldalon pedig megjelenik ez: **Nincs friss mentés a hubról**.

> **Fontos.** A mentéseket a hub környezetében megadott `KAZAMI_SECRET_KEY` titkosítja. Őrizze a kulcs másolatát a hubtól és a mentésektől távol. Enélkül a mentések nem nyithatók meg.

### A hub visszaállítása

Az új gépen ugyanez a kulcs, a tárhelyhez való hozzáférés és egy üres adatkönyvtár kell:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Amazon S3 esetén az `--endpoint` helyett a `--region` kapcsolót használja. Ezután indítsa el a hubot a szokásos módon. Mindenkinek újra be kell jelentkeznie. Ha a régi hub még fut, állítsa le, különben mindkettő küld értesítéseket.

Hasznos kapcsolók:

| Kapcsoló | Mit csinál |
| --- | --- |
| `--list` | Megmutatja, milyen mentések vannak. |
| `--verify-only` | Letölt és ellenőriz egy mentést, de semmit sem módosít. |
| `--backup` | A legutóbbi helyett a megadott mentést használja. |
| `--project acme/shop` | Egyetlen projekt adatait állítja vissza a leállított hubon. |

Havonta legalább egyszer ellenőrizzen egy mentést a `--verify-only` kapcsolóval.

### Mentés S3 nélkül

A `kazami-hub backup --to /mnt/backup` parancs egy könyvtárba menti a hubot, például egy másik lemezre. Ehhez a hubot le kell állítani. A visszaállítás ugyanazzal a paranccsal történik: `kazami-hub restore --from /mnt/backup`.
