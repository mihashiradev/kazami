---
title: Gyakori kérdések és billentyűparancsok
description: Rövid válaszok a gyakori kérdésekre.
---

## Billentyűparancsok

| Billentyűk | Művelet |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> vagy <kbd>⌘</kbd> <kbd>K</kbd> | Keresés a gazdagépek, a konténerek, a riasztások, az irányítópultok, az oldalak és a súgó között |
| <kbd>/</kbd> | Ez is a keresést nyitja meg, ha a kurzor nem beviteli mezőben áll |
| <kbd>Esc</kbd> | Párbeszédablak, menü vagy a naplósor részleteinek bezárása |

## Gyakori kérdések

### Offline lett egy gazdagép. Mit ellenőrizzek?

Nézze meg, fut-e az ügynök konténere: `docker ps | grep kazami-agent`. Ha fut, ellenőrizze, hogy a szerver eléri-e a hub címét, és hogy a tűzfal nem zárja-e az adatfogadás portját.

Ezután nézze meg, mit ír maga az ügynök: `docker logs kazami-agent`. Ott az ok: rossz kulcs, elérhetetlen cím, vagy az, hogy a gazdagépet eltávolították a Kazamiból.

### Miért nem kaptam értesítést?

Három dolgot ellenőrizzen: a riasztás valóban **aktív**-e, és nem csak **várakozik**; nincs-e bekapcsolva nála a **Némítás**; és hogy a **Riasztások → Értesítések** lapon az útvonal a megfelelő csatornára vezet-e. A csatornánál a **Teszt** gomb megmutatja, hogy megérkeznek-e az üzenetek.

### Hogyan frissítsem a Kazamit?

Az új verzióról a hub a **Beállítások → Általános** oldalon szól. A további teendőket [A hub telepítése és frissítése](install#frissítés) cikk írja le.

### Mennyi ideig maradnak meg az adatok?

Annyi ideig, amennyi a **Beállítások → Adatok és mentések → Adatok megőrzése** részben meg van adva. Egy projektnek saját megőrzési ideje lehet. Ha a régi metrikák ritkítása be van kapcsolva, a több hónapos grafikon nem minden pontot, hanem átlagokat mutat: erre a grafikon alatt figyelmeztetés utal.

### Hogyan módosíthatom a felület nyelvét?

**Beállítások → Általános → Nyelv**. Az oldal a kiválasztott nyelven töltődik újra.

### Hogyan kapcsolhatom be a sötét témát?

Kattintson bal oldalt alul a nevére, és válassza a **Sötét** lehetőséget. A **Rendszer** a számítógép témáját követi. A választás ebben a böngészőben érvényes, egy másikban külön kell beállítani.

### Hol módosíthatom a jelszavamat, vagy hol kapcsolhatom be a második faktort?

A **Profil** oldalon: fiókmenü bal oldalt alul → **Profil**.
