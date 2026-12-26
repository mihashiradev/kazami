---
title: Ellenőrzések és az állapotoldal
description: Hogyan figyelheti, hogy válaszolnak-e a weboldalak és a portok, és hogyan mutathatja meg ezt az ügyfeleknek.
---

## Mit csinálnak az ellenőrzések

Az ellenőrzés félpercenként lekér egy címet, és észreveszi, ha az nem válaszol többé. Az **Ellenőrzések** oldalon az összes cím egyszerre látható: az állapot, az utolsó 30 nap, a válaszidő, és hogy meddig érvényes még a tanúsítvány.

| Fajta | Mit ellenőriz | Példa a címre |
| --- | --- | --- |
| **Weboldal** | Az oldal jó kóddal válaszol, és rajta van a várt szöveg | `https://shop.example.com` |
| **Port** | Lehet kapcsolódni a porthoz | `mail.example.com:993` |
| **Ping** | A cím válaszol a pingre | `10.0.0.1` |
| **DNS** | Van rekord a várt értékkel | `shop.example.com` |

![Az „Ellenőrzések” oldal](checks.jpg)

## Ellenőrzés hozzáadása

1. Nyissa meg az **Ellenőrzések → Új ellenőrzés** ablakot, válassza ki a fajtáját, és adja meg a címet.
2. Kattintson a **Teszt** gombra: a hub azonnal lekéri a címet, és megmutatja az eredményt.
3. Kattintson a **Hozzáadás** gombra. Minden más maradhat úgy, ahogy van.

Weboldalnál a 200 és 399 közötti kódok számítanak jónak. Más kódok, valamint az oldalon elvárt szöveg a **Továbbiak** alatt adhatók meg. A porthoz való kapcsolódás titkosított is lehet, ilyenkor a Kazami a tanúsítványt is figyeli.

Egyetlen hiba még semmit sem jelent: a hub két másodperc múlva újra lekéri a címet, és csak a második egymást követő sikertelen válasz számít hibának.

> **Tipp.** Ellenőrzést a projekt és a szervezet adminisztrátorai vehetnek fel. Látni mindenki látja őket, aki a projekt gazdagépeit láthatja.

## Ki ellenőriz

- **A hub** azt látja, amit a látogatók, ha másik szerveren fut.
- **Egy gazdagép**, vagyis az Ön szerverén futó ügynök, a saját hálózatának címeit is látja: egy adminfelületet, egy adatbázist, egy routert. Ezeket nem kell kifelé megnyitni.

Az ügynök az internet címeit, a saját szerverét és azokat a hálózatokat ellenőrzi, amelyekhez a szerver csatlakozik. Más belső hálózatokat a szerver tulajdonosa engedélyez a `KAZAMI_CHECKS_ALLOW` változóval, például `10.0.5.0/24,10.0.7.3`. Az `off` érték teljesen megtiltja az ellenőrzéseket erről a szerverről. A hub szerverén ezt a sort az `/opt/kazami/.env` fájlba írja, és futtassa ott a `docker compose up -d` parancsot.

Ha az ügynök nem jelentkezik, az ellenőrzésnél a **nincs adat** állapot látható, nem pedig hiba: lehet, hogy az oldal rendben van. A nem jelentkező gazdagépről külön riasztás jön.

## Az ellenőrzés oldala

- **Elérhetőség és válaszidő** a kiválasztott időszakban. A szaggatott vonal a tegnapi azonos időszak.
- **Miből áll** a válaszidő egy weboldalnál: DNS, kapcsolódás, TLS, várakozás és letöltés. Látszik belőle, hogy a hálózat lassú-e vagy maga a program.
- **Elérhetőség naponta** az utolsó 90 napban. Az arány az elvégzett ellenőrzésekre vonatkozik. A szüneteltetett és az adat nélküli napok nem számítanak bele.
- **Mikor nem volt elérhető**: minden hiba oka, kezdete és időtartama.

Karbantartás idejére kattintson a **Szüneteltetés** gombra: az ellenőrzés így nem rontja el a statisztikát, és nem küld riasztást.

## Riasztások

Minden szervezetnek eleve van két szabálya: **A cím nem válaszol** és **Hamarosan lejár a tanúsítvány**. Az első egy percen belül szól a hibáról. A második két héttel előre figyelmeztet, rövid élettartamú tanúsítványnál pedig akkor, amikor az idejének a negyede van hátra. Ugyanúgy módosíthatók, mint [a többi szabály](alerts).

Az ellenőrzések számai szokásos metrikák, ezért irányítópultra is tehetők:

| Metrika | Mit jelent |
| --- | --- |
| `probe_success` | 1 — a cím válaszol, 0 — nem válaszol |
| `probe_duration_seconds` | Mennyi ideig tartott a válasz |
| `probe_http_duration_seconds` | Ugyanez részekre bontva, a `phase` címkével |
| `probe_http_status_code` | A válasz kódja |
| `probe_ssl_earliest_cert_expiry` | Mikor jár le a tanúsítvány |

Mindegyiken rajta vannak ezek a címkék: `check` (a név), `target` (a cím), `kind`, `from` (ki ellenőrzi) és `project`.

## Az állapotoldal

Nyilvános oldal ügyfeleknek és kollégáknak: nem kell hozzá bejelentkezniük a Kazamiba. Hozza létre az **Ellenőrzések → Állapotoldalak** oldalon, válassza ki az ellenőrzéseket, és adjon nekik érthető nevet.

Az oldalon az látszik, mi működik most, az elérhetőség naponta és az utolsó 30 nap hibái. A címek, a hibák okai, a projektek és a gazdagépek **nem** látszanak rajta. Percenként egyszer magától frissül.

Az oldal címe `/status/`, utána a megadott név. A rejtett oldal a hivatkozásával sem nyílik meg. Ezeket az oldalakat a szervezet adminisztrátorai hozzák létre.

> **Fontos.** Az oldalt maga a hub szolgálja ki. Ha a hub nem működik, az oldal sem nyílik meg, ezért a hubot tartsa külön attól, amit figyel.

## Az ellenőrzések teljes kikapcsolása

Ha nincs szüksége ellenőrzésekre, a hub tulajdonosa a **Beállítások → Adatok és mentések → Funkciók** részben kapcsolhatja ki őket, minden szervezetnél egyszerre. Ezután:

- a hub és az ügynökök nem kérdezik le többé a címeket;
- eltűnik az **Ellenőrzések** oldal, a kész szabályok és a keresési találatok;
- az ellenőrzések nyitott riasztásai lezárulnak, a helyreállásról szóló üzenet nélkül: senki sem tudja, válaszol-e a cím;
- az állapotoldal azt írja, hogy ki van kapcsolva.

Az ellenőrzések és az oldalak beállításai, valamint az előzmények megmaradnak. Ha újra bekapcsolja az ellenőrzéseket, a grafikonokon erre az időre rés lesz.

## Ha egy ellenőrzés nem működik

| Mit ír ki | Mi a teendő |
| --- | --- |
| **Ez a cím nem ellenőrizhető** | A cím olyan belső hálózatban van, amelyhez a szerver nem csatlakozik. Engedélyezze a `KAZAMI_CHECKS_ALLOW` változóban |
| **A rendszer nem engedi a pinget** | Futtassa a szerveren: `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Frissíteni kell az ügynököt** | Az ellenőrzésekhez új verziójú ügynök kell, lásd [frissítés](install) |
| **A tanúsítványt ismeretlen kiadó írta alá** | Saját tanúsítványnál kapcsolja be a **Ne ellenőrizze, ki írta alá a tanúsítványt** beállítást |
