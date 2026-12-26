---
title: Hosty, služby a kontajnery
description: Ako pridať server a kde nájsť jeho grafy, programy, kontajnery a logy.
---

## Zoznam hostov

V sekcii **Hosty** sú všetky stroje, na ktorých beží agent. Hore vidíte, koľko hostov je online a koľko offline.

![Zoznam hostov ako karty](hosts.jpg)

- **Karty**, **Tabuľka** alebo **Mapa** – tri zobrazenia toho istého zoznamu. Na mape je každý host dlaždica, jej farba závisí od vybranej metriky.
- Filtre: podľa projektu, **Vyžadujú pozornosť**, **Offline**. Hľadá sa v názve, OS, IP a tagoch.
- Host vyžaduje pozornosť, ak mlčí alebo ak niektorý z jeho kontajnerov nie je v poriadku.

Zoznam sa obnovuje sám, spadnutý kontajner sa v ňom zobrazí o pár sekúnd. Host je **offline**, keď jeho agent 90 sekúnd nič neposlal.

## Pridanie hosta

Kliknite na **Pridať host** a otvorí sa sprievodca so štyrmi krokmi.

1. **Spôsob.** `docker run` je jeden príkaz na serveri. **Docker Compose** je služba do vášho súboru compose. **Vlastný zdroj OTLP** použite, ak vám už beží OpenTelemetry Collector alebo SDK.
2. **Údaje.** Názov hosta (zvyčajne rovnaký ako hostname) a projekt.
3. **Inštalácia.** Skopírujte príkaz a spustite ho na serveri. Kľúč na príjem dát je v ňom už doplnený.
4. **Overenie.** Kazami počká na prvé dáta od agenta a oznámi, keď sa host zobrazí.

![Sprievodca pridaním hosta](add-host.jpg)

> **Dôležité.** Aby agent videl kontajnery, potrebuje prístup k socketu Dockera. Ak na hoste žiadne nie sú, prístup mu dávať nemusíte: metriky systému budú chodiť aj tak.

### Čo agent robí

- **Iba číta.** Disky servera má pripojené bez práva na zápis a Dockera sa iba pýta. Spúšťať a zastavovať kontajnery môže len vtedy, keď to [povolíte](#ovládanie-kontajnerov) priamo na serveri.
- **Zvonka nič nečaká.** Dáta posiela do hubu sám, preto na serveri netreba otvárať žiadne porty.
- **Pri výpadku spojenia si dáta odloží.** Kým je hub nedostupný, agent zapisuje dáta na disk (najviac 256 MB) a pošle ich, keď sa spojenie obnoví. Na to slúži v príkaze zväzok `kazami-agent`, preto ho neodstraňujte.

Disk pripojený až po spustení agenta sa v grafoch zobrazí po príkaze `docker restart kazami-agent`.

### Nastavenia agenta

Sú to premenné prostredia v príkaze. Povinné sú iba prvé dve.

| Premenná | Význam |
| --- | --- |
| `KAZAMI_HUB` | Adresa hubu |
| `KAZAMI_TOKEN` | Kľúč zo sprievodcu |
| `KAZAMI_HOSTNAME` | Názov hosta v Kazami; ak chýba, použije sa hostname servera |
| `KAZAMI_TAGS` | Tagy oddelené čiarkami, najviac osem |
| `KAZAMI_PROJECT` | Krátky názov projektu, ak ho kľúč nemá |
| `KAZAMI_BUFFER_MB` | Koľko miesta na disku použiť, kým je hub nedostupný, predvolene 256 |
| `KAZAMI_CA_FILE` | Súbor s certifikátom vašej vlastnej autority, ak ju hub používa |
| `KAZAMI_HUB_PIN` | Odtlačok kľúča hubu, ktorý si certifikát podpísal sám |
| `KAZAMI_ACTIONS` | `true` umožní ľuďom spúšťať, zastavovať a reštartovať kontajnery tohto servera, pozri nižšie |
| `KAZAMI_DOCKER_SOCKET` | Kde hľadať Docker alebo Podman, predvolene `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Odkiaľ ešte môže agent čítať metriky, napríklad `10.0.5.0/24,10.0.7.3`. Predvolene iba z vlastného servera. `off` čítanie úplne zakáže |
| `KAZAMI_LOGS_ALLOW` | Ďalšie priečinky, kde môže agent čítať súbory s logmi, napríklad `/srv/shop/logs,/opt/app/logs`. Predvolene iba `/var/log`. `off` čítanie súborov úplne zakáže |
| `KAZAMI_CHECKS_ALLOW` | V ktorých ďalších privátnych sieťach môže agent [kontrolovať adresy](checks#kto-kontroluje), napríklad `10.0.5.0/24`. `off` kontroly úplne zakáže |
| `KAZAMI_PROCESSES` | Čo zbierať o [procesoch](#procesy): `on` sú názvy programov, to je predvolené; `args` pridá aj argumenty; `off` nezbiera nič |
| `KAZAMI_SMART` | `true` zisťuje stav diskov priamo od nich. Vyžaduje viac práv, pozri nižšie |
| `KAZAMI_WATCH_…` | Komu tento agent oznámi, [že prestal fungovať samotný hub](alerts#keď-prestane-fungovať-samotný-hub) |
| `KAZAMI_HUB_CONNECT` | Kam sa pripájať namiesto adresy hubu, napríklad `127.0.0.1:443` pre agenta vedľa hubu |

### Server bez Dockera

Agent je jediný program, preto môže bežať aj ako služba systemd. Vložte `kazami-agent` do `/usr/local/bin`, hotový súbor služby `kazami-agent.service` do `/etc/systemd/system` a adresu hubu a kľúč zapíšte do `/etc/kazami-agent.env`. Potom spustite `systemctl enable --now kazami-agent`.

### Podman

Kontajnery Podmanu 4 a novšieho vidí agent rovnako ako kontajnery Dockera. Najprv na serveri zapnite socket Podmanu a spúšťanie kontajnerov po reštarte servera:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Potom vezmite príkaz zo sprievodcu, `docker run` nahraďte za `sudo podman run` a riadky `--restart` a `docker.sock` týmito:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Riadok `label=disable` treba tam, kde je zapnutý SELinux: bez neho sa agent k socketu nedostane. Ak agent beží ako služba systemd, stačí `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` v `/etc/kazami-agent.env`.

**Kontajnery bežného používateľa.** Každý používateľ má vlastný Podman a agent sleduje iba jeden. Spustite pod týmto používateľom `systemctl --user enable --now podman.socket`, pripojte socket `/run/user/1000/podman/podman.sock` (namiesto 1000 dajte číslo používateľa) a do príkazu pridajte `--cap-add DAC_OVERRIDE`: bez tohto práva sa socket iného používateľa nedá otvoriť.

### Stav diskov

Polia mdraid a pooly ZFS vidí agent hneď: či pole neprišlo o disk a či práve prebieha jeho obnova. Ak sa má na stav (SMART) pýtať priamo disku, potrebuje viac práv, preto je to predvolene vypnuté.

- **Nový host** – zapnite v sprievodcovi **Stav diskov (SMART)**.
- **Server s hubom** – spustite inštalátor znova s `--smart`.
- **Agent už beží** – odstráňte kontajner a spustite ten istý príkaz doplnený o riadky nižšie. Kľúč aj zväzok zostanú rovnaké.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Pri službe systemd pridajte `KAZAMI_SMART=true` do `/etc/kazami-agent.env`, spustite `systemctl edit kazami-agent`, vložte riadky nižšie a službu reštartujte:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Dôležité.** `SYS_ADMIN` je široké právo, blízke právam správcu systému. Agent s ním iba číta, no ak je to na vás priveľa, nechajte SMART vypnutý: polia a pooly vidno aj bez neho.

Agent sa diskov pýta každých 10 minút a tie, ktoré spia, nebudí. Kým disk spí, vidíte jeho poslednú odpoveď. So SMART získate aj zaplnenie a chyby poolov ZFS.

Disky SAS a disky za hardvérovým radičom RAID nevidno. Virtuálne disky žiadny stav nemajú.

### Grafické karty

- **AMD a Intel** fungujú bez nastavovania. Pri karte Intel je vyťaženie podiel času, keď karta nespala.
- **NVIDIA** potrebuje ovládač a NVIDIA Container Toolkit. Zapnite v sprievodcovi **Grafická karta NVIDIA** alebo pridajte do príkazu `--gpus all`. Službe systemd stačí ovládač s programom `nvidia-smi`.

Kartu, ktorá zaspala, agent nebudí: jej vyťaženie je nula.

## Stránka hosta

Otvorte host zo zoznamu a uvidíte všetky jeho metriky: CPU, pamäť, disk, sieť, Load avg a teplotu. Ak ich server má, tak aj grafické karty, ventilátory a batériu. Obdobie grafov vyberiete hore na stránke (1 h, 6 h, 24 h, 7 d), dáta sa obnovujú samy.

![Stránka hosta: grafy a udalosti](host.jpg)

Potiahnutím po ktoromkoľvek grafe vyberiete časový úsek. Zvýrazní sa vo všetkých grafoch a tlačidlo **Logy z tohto úseku** otvorí logy hosta presne za tento čas.

Tlačidlo **Priblížiť** zobrazí iba vybraný úsek.

Grafy sú pod sebou na spoločnej časovej osi: ukážte na jeden z nich a uvidíte, čo sa v tej chvíli dialo v ostatných. Bodkovaná čiara je rovnaký čas včera, pri obdobiach dlhších ako deň pred týždňom. Ak host mlčal, tento čas je vo všetkých grafoch zvýraznený červenou.

Vpravo od grafov sú udalosti hosta, kontajnery, ktoré ho najviac zaťažujú, stav diskov, zbierané logy a údaje o serveri.

### Procesy

Pod grafmi CPU a pamäte vidíte, ktoré programy server zaťažovali. Vyberte v grafe špičku a zoznam ukáže, kto ju spôsobil, aj keby to bolo včera v noci. Bez výberu zobrazuje posledných päť minút.

- **Jeden riadok je jeden program.** Dvadsať procesov `php-fpm` v jednom kontajneri je jeden riadok s číslom 20.
- **Vedľa názvu** je kontajner s odkazom alebo jednotka systemd.
- **CPU** je priemer za vybraný čas, 100 % je jedno jadro. **Pamäť** je maximum za tento čas; čo majú procesy jedného programu spoločné, ráta sa raz.
- **Iba najnáročnejšie procesy.** Agent posiela prvých desať podľa CPU a prvých desať podľa pamäte, od 1 % jadra alebo 50 MB. Ak program v zozname nie je, na serveri môže bežať aj tak.
- **Krátke procesy**, napríklad kroky zostavovania, sa ukážu ako záťaž programu, ktorý ich spustil.

Rovnaký zoznam je na stránke kontajnera, ak v ňom beží viac programov. Pre dashboard sú pripravené metriky **CPU procesov** a **Pamäť procesov** a môžete sa opýtať aj Kazami AI: „Čo zaťažilo db-01 o tretej v noci?“

Predvolene agent posiela iba názvy programov, lebo v argumentoch môžu byť heslá. Ak argumenty potrebujete, nastavte priamo na serveri `KAZAMI_PROCESSES=args`. Čo vyzerá ako heslo, agent pred odoslaním skryje, no každý tajný údaj rozpoznať nedokáže nikto. `KAZAMI_PROCESSES=off` zbieranie vypne. Z hubu sa nedá zmeniť ani jedno.

Koľko procesy čítajú z diskov a zapisujú na ne, prezradí jadro iba s právom `SYS_PTRACE`: pridajte do príkazu agenta `--cap-add SYS_PTRACE`. Toto právo umožňuje čítať pamäť ktoréhokoľvek programu na serveri, preto ho nedávajte zbytočne.

### Logy zo súborov

Zapisuje program logy do súboru a nie na stdout kontajnera? Agent prečíta aj tie.

1. Na stránke hosta stlačte na karte **Logy** tlačidlo **Nastaviť**.
2. Vyberte súbor z tých, ktoré agent našiel, alebo stlačte **Pridať súbor** a zadajte úplnú cestu. Môže obsahovať `*` a `?`: `/var/log/nginx/*.log`.
3. Skontrolujte názov: pod ním budú riadky v sekcii **Logy**. Ak je to názov služby bez kontajnera, riadky uvidíte aj na jej stránke.
4. Uložte. Do pol minúty pri súbore uvidíte, či ho agent číta, a ak nie, prečo.

Zo súborov nginx, Postgres a MySQL číta Kazami polia hneď: môžete hľadať `status:>=500` alebo počítať riadky podľa `path`. Slúži na to prepínač pod súborom, stačí ho zapnúť raz.

- **Staré riadky** sa neposielajú: iba posledná hodina a potom všetko nové.
- **Pri rotácii** sa nestratí žiadny riadok. Pri `copytruncate` nekomprimujte kópiu hneď (`delaycompress`): agent z nej dočíta posledné riadky. Po reštarte pokračuje z toho istého miesta.
- **Viacriadkové záznamy**, napríklad chyba s výpisom zásobníka, prídu ako jeden riadok.
- **Komprimované súbory** (`.gz`) a binárne súbory sa nečítajú.
- Na jednom hoste môže byť najviac 20 ciest a 100 súborov.

**Ďalšie priečinky.** Agent číta iba `/var/log`: inak by ten, kto sa dostane do hubu, mohol prečítať ktorýkoľvek súbor na serveri. Ďalšie priečinky povoľuje vlastník servera priamo na ňom:

- **Nový host** – zadajte ich v sprievodcovi do poľa **Priečinky s logmi**.
- **Server s hubom** – pridajte riadok `KAZAMI_LOGS_ALLOW=/srv/shop/logs` do `/opt/kazami/.env` a spustite tam `docker compose up -d`.
- **Agent, ktorý už beží** – odstráňte jeho kontajner a spustite ten istý príkaz doplnený o `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. Kľúč aj zväzok zostanú rovnaké.

Odkaz, ktorý vedie mimo povoleného priečinka, agent neotvorí.

### Disky a polia

Sekcia sa zobrazí, keď agent vie o diskoch, poliach RAID alebo pooloch ZFS. Hore je to, čo vyžaduje pozornosť.

| Stav | Čo znamená | Čo robiť |
| --- | --- | --- |
| **v poriadku** | Všetko je v poriadku | — |
| **bez redundancie** | Pole alebo pool funguje, ale ďalšiu poruchu neprežije, prípadne má pool chyby | Vymeňte disk, ktorý vypadol |
| **pred zlyhaním** | Disk sám hlási, že je čas ho vymeniť | Skontrolujte zálohu a disk vymeňte |
| **porucha** | Pole alebo pool prestal fungovať | Obnovte dáta |
| **stav neznámy** | Disk svoj stav neoznamuje | — |

Sektory čakajúce na výmenu a nečitateľné sektory sú zlé znamenie, aj keď sa disk sám považuje za zdravý.

### Presun alebo odstránenie hosta

Tlačidlo **Spravovať** hore na stránke vidia ľudia, ktorí môžu hosty meniť.

- **Projekt hosta.** Nové dáta pôjdu do vybraného projektu, staré grafy zostanú v predošlom. Voľba na tomto mieste má prednosť pred kľúčom agenta: kľúč rozhoduje iba pri prvom pripojení.
- **Odstrániť host.** Host zmizne zo zoznamov a jeho agent prestane posielať dáta. Už zozbierané metriky zostanú, kým neuplynie ich doba uchovávania.

Ak zmeníte `KAZAMI_HOSTNAME`, je to stále ten istý host a staré odkazy naň fungujú ďalej. V grafoch zostanú dáta pod starým názvom oddelene.

## Služby

**Služba** je jeden program, napríklad API alebo databáza, bez ohľadu na to, koľko má kontajnerov. Netreba nič nastavovať, Kazami nájde služby samo:

- **Docker Compose a Podman** – služba zo súboru compose. Ak má na jednom serveri viac kontajnerov, je to stále jedna služba.
- **Docker Swarm** – služba zo stacku s kontajnermi na všetkých serveroch.
- **Kontajner bez Compose** – služba pomenovaná podľa kontajnera.
- **OTLP** – program, ktorý sám posiela metriky, logy a trasy, podľa svojho `service.name`.

Na stránke služby sú požiadavky, záťaž všetkých jej kontajnerov a logy na jednej časovej osi. Požiadavky, chyby a čas odozvy uvidíte, ak program posiela cez OTLP trasy alebo metriky HTTP. Pod grafmi sú časté chyby z logov, vpravo udalosti, hosty, kontajnery a zdroje dát. **„Beží 2 z 3 kontajnerov“** počíta kontajnery, ktoré Kazami našlo: odstránený sa neráta ani v jednom z čísel.

### Metriky databáz a nginx

**PostgreSQL**, **MySQL** a MariaDB, **Redis** a Valkey a tiež **nginx** rozpozná Kazami podľa image kontajnera. Majú hotové grafy a pravidlá: spojenia, dopyty, zásahy cache, pamäť, veľkosť databáz.

1. Otvorte službu a stlačte **Pripojiť metriky**.
2. Spustite zobrazený príkaz. Vytvorí používateľa, ktorý môže čítať iba štatistiky, s už pripraveným heslom. Pri nginx je to blok konfigurácie.
3. Stlačte **Overiť**. Ak niečo nie je v poriadku, Kazami to povie slovami: chýba spojenie, nesprávne heslo, chýba právo.
4. Stlačte **Zobraziť grafy**. Zapnú sa aj hotové pravidlá. Každé z nich platí pre všetky programy tohto typu v projekte.

Netreba nič inštalovať, databázu číta agent na tom istom hoste. Netreba ani publikovať jej port.

- **Program bez kontajnera.** V sekcii **Služby** stlačte **Pridať službu** a vyberte program a host.
- **Vlastný image.** Ak Kazami program nerozpoznalo, stlačte pod názvom služby jej typ a vyberte správny. To isté urobí štítok kontajnera `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`).
- **Exportér už máte.** Stlačte v okne **Zbiera už tieto metriky nejaký exportér?** a vyberte jeho zdroj.
- **Vlastné grafy.** **Kopírovať do dashboardov** vytvorí kópiu stránky, ktorú môžete meniť. Samotná stránka sa aktualizuje spolu s Kazami.

#### Kde je uložené heslo

Zvyčajne ho uchováva hub, zašifrované. Ak vám to nevyhovuje, vyberte **V súbore na hoste**: vložte heslo do súboru v `/etc/kazami/secrets` a Kazami zadajte iba názov súboru. Agent si ho prečíta a hubu ho nikdy neposiela. Pri zmene hesla stačí opraviť súbor.

#### Čo môže agent

- PostgreSQL, MySQL a Redis čítajú exportéry Prometheus. Sú priamo v image agenta a bežia len vtedy, keď je taká databáza pripojená. Ak agent beží ako služba systemd, rozbaľte archív `kazami-exporters` z vydania do `/usr/local/lib/kazami-agent`.
- Exportér nedostane práva agenta: súbory servera ani Docker nevidí. Treba na to Linux 5.13 alebo novší. Na jadrách starších ako 6.7 nie sú jeho odchádzajúce spojenia obmedzené na port databázy.
- Štatistiky jednotlivých tabuliek nie sú k dispozícii: vo veľkej databáze by to boli desaťtisíce sérií. Ak ich potrebujete, spustite si vlastný postgres_exporter a pripojte ho ako zdroj.
- Vlastné zostavenie exportéra sa nastavuje na serveri: `KAZAMI_EXPORTER_POSTGRES=/cesta/k/suboru`, podobne `MYSQL` a `REDIS`. Musí to byť statická binárka.

### Jedna služba na viacerých serveroch

Rovnaký súbor compose na dvoch serveroch zobrazuje Kazami ako dve služby: väčšinou ide o rôzne programy. Ak je to jeden program, kliknite na stránke služby na **Zlúčiť** a záťaž aj grafy budú spoločné. **Rozdeliť podľa hostov** to vráti späť. Staré odkazy fungujú v oboch prípadoch. Služby zo Swarmu sa zlučujú samy.

### Prepojenie dát OTLP s kontajnermi

Ak program posiela ID svojho kontajnera (atribút `container.id`, pridávajú ho mnohé SDK), Kazami zobrazí jeho dáta na stránke služby samo. Inak otvorte službu programu, kliknite na **Vybrať jej kontajnery** a vyberte správnu. Prepojenie zrušíte ikonou pri zdroji. Vaša voľba má prednosť pred automatickou.

### Služby alebo kontajnery v menu

V ľavom menu je jeden z dvoch zoznamov, druhý je na vedľajšej karte. Vyberiete ho v časti **Nastavenia → Všeobecné → Služby a kontajnery** pre celú organizáciu. Nové organizácie začínajú so sekciou **Služby**. Ak má každý program jeden kontajner, praktickejšie sú **Kontajnery**.

## Kontajnery

Dole na stránke hosta sú jeho kontajnery s hlavnými metrikami. Zoznam zo všetkých hostov nájdete v sekcii **Kontajnery**.

Stavy kontajnerov:

| Stav | Čo znamená |
| --- | --- |
| **Bežia** | Všetko je v poriadku. |
| **Unhealthy** | Kontajner beží, ale jeho healthcheck zlyháva. |
| **Slučka reštartov** | Kontajner stále padá a znova sa spúšťa. |
| **Spadnuté** | Kontajner sa skončil chybou. |
| **Zastavené** | Kontajner dobehol bez chyby alebo ho niekto zastavil. |
| **Offline** | Agent na hoste neodpovedá, stav preto nie je známy. |

Slučka reštartov znamená tri a viac reštartov za 10 minút. Koľko ich bolo za poslednú hodinu, vidíte v stĺpci **Reštarty**.

Pri spadnutom kontajneri uvidíte prečo: kód ukončenia, nedostatok pamäte a posledný riadok výstupu. Ak sa tento riadok nemá zobrazovať, dajte kontajneru štítok `kazami.logs=false`.

Odstránený kontajner zmizne zo zoznamov hneď. Ak pred odstránením spadol, zostane v nich ešte deň, aby vám neunikol.

Kliknite na kontajner a uvidíte podrobnosti, grafy, logy a **Udalosti**: spustenia, pády a reštarty za 30 dní. Ak kontajner práve zlyháva, čas od začiatku poruchy je zvýraznený vo všetkých grafoch.

### Ovládanie kontajnerov

Na stránke kontajnera sa dá kontajner **spustiť**, **zastaviť** a **reštartovať**. Predvolene je to vypnuté: povolenie dávate priamo na serveri a z Kazami to nezapne nikto, ani vlastník.

- **Nový host**: zapnite v sprievodcovi **Povoliť ovládanie**.
- **Server s hubom**: spustite inštalátor znova s `--actions`.
- **Agent už beží**: odstráňte kontajner agenta a spustite ten istý príkaz doplnený o `-e KAZAMI_ACTIONS=true`. Kľúč aj zväzok zostanú rovnaké.

Tlačidlá vidí vlastník, správcovia a ľudia, ktorých rola má právo **Ovládanie kontajnerov**. Technik ho predvolene nemá. API tokeny, Kazami AI ani asistenti cez MCP kontajnery ovládať nemôžu.

Zastavenie a reštart treba potvrdiť druhým kliknutím. Každá akcia sa zapíše do sekcie **Auditný log**: kto, čo a kedy urobil, a ak sa to nepodarilo, prečo. Ak agent do 10 sekúnd neodpovie, príkaz sa zruší a neskôr sa už nevykoná.

Ak to chcete pri jednom kontajneri zakázať, dajte mu štítok `kazami.actions=false`. Hub a agent ho už majú. Odstraňovať kontajnery, meniť ich nastavenia ani otvárať v nich terminál Kazami nevie.

> **Dôležité.** S týmto povolením môže kontajnery na serveri zastaviť každý, kto sa dostane do hubu. Zapnite ho len tam, kde ho naozaj potrebujete, a požiadajte ľudí, aby si zapli prihlásenie s kódom.

### Docker Swarm

Agenta nainštalujte na každý server klastra: vidí iba kontajnery vlastného servera. Nič ďalšie netreba nastavovať.

- Kontajner sa volá podľa svojho miesta v službe: `shop_api.2` je druhý kontajner služby `api` zo stacku `shop`. Keď ho Swarm nahradí novým, história a grafy pokračujú pod rovnakým názvom.
- V sekcii **Kontajnery** zoskupenie **Stack** spája stacky Swarmu a projekty Compose, zoskupenie **Služba** všetky kontajnery jednej služby.
- Swarm spadnutý kontajner nereštartuje, ale vytvorí nový. Kazami to ráta ako reštart, takže slučku reštartov uvidíte aj tu.
- Takéto kontajnery nemajú tlačidlá na ovládanie: namiesto zastaveného by Swarm hneď spustil nový. Meňte samotnú službu, napríklad príkazom `docker service update --force shop_api`.
- Ak chcete vidieť klaster ako celok, teda jeho servery, potrebný počet kontajnerov a čo neštartuje, zapnite [klastre](clusters). V tom istom článku sa dozviete, ako pripojiť Kubernetes.
