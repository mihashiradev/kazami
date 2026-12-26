---
title: Hostitelé, služby a kontejnery
description: Jak přidat server a kde najít jeho grafy, programy, kontejnery a logy.
---

## Seznam hostitelů

Sekce **Hostitelé** ukazuje všechny stroje, na kterých běží agent. Nahoře vidíte, kolik jich je online a kolik offline.

![Seznam hostitelů jako karty](hosts.jpg)

- **Karty**, **Tabulka** nebo **Mapa** – tři zobrazení téhož seznamu. Na mapě je každý hostitel dlaždice obarvená podle zvolené metriky.
- Filtry: podle projektu, **Vyžadují pozornost**, **Offline**. Hledat můžete podle názvu, OS, IP a štítků.
- Pozornost vyžaduje hostitel, který se neozývá nebo na kterém nejsou některé kontejnery v pořádku.

Seznam se obnovuje sám: spadlý kontejner je vidět za pár sekund. Hostitel je **offline**, když jeho agent 90 sekund nic neposlal.

## Přidání hostitele

Tlačítko **Přidat hostitele** otevře průvodce se čtyřmi kroky.

1. **Způsob.** `docker run` – jeden příkaz na serveru. **Docker Compose** – služba do vašeho souboru Compose. **Vlastní zdroj OTLP** – pokud už vám běží OpenTelemetry Collector nebo SDK.
2. **Údaje.** Název hostitele (obvykle stejný jako jeho hostname) a projekt.
3. **Instalace.** Zkopírujte příkaz a spusťte ho na serveru. Klíč pro příjem dat už v něm je.
4. **Ověření.** Kazami čeká na první data od agenta a dá vědět, jakmile se hostitel objeví.

![Průvodce přidáním hostitele](add-host.jpg)

> **Důležité.** Aby agent viděl kontejnery, potřebuje přístup k socketu Dockeru. Pokud na hostiteli žádné nejsou, přístup dávat nemusíte: metriky systému budou chodit i tak.

### Co agent dělá

- **Jen čte.** Disky serveru má připojené bez práva zápisu a Dockeru klade jen dotazy. Kontejnery spouští a zastavuje, jen když mu to přímo na serveru [povolíte](#ovládání-kontejnerů).
- **Zvenku na nic nečeká.** Data posílá do hubu sám, takže na serveru nemusíte otevírat žádné porty.
- **Při výpadku spojení data uchová.** Když je hub nedostupný, agent ukládá data na disk (nejvýše 256 MB) a po obnovení spojení je odešle. K tomu slouží svazek `kazami-agent` v příkazu, proto ho neodebírejte.

Disk připojený až po spuštění agenta se v grafech objeví po `docker restart kazami-agent`.

### Nastavení agenta

Jsou to proměnné prostředí v příkazu. Povinné jsou jen první dvě.

| Proměnná | Význam |
| --- | --- |
| `KAZAMI_HUB` | Adresa hubu |
| `KAZAMI_TOKEN` | Klíč z průvodce |
| `KAZAMI_HOSTNAME` | Název hostitele v Kazami; když chybí, použije se hostname serveru |
| `KAZAMI_TAGS` | Štítky oddělené čárkami, nejvýše osm |
| `KAZAMI_PROJECT` | Krátký název projektu, pokud ho neurčuje klíč |
| `KAZAMI_BUFFER_MB` | Kolik místa na disku použít, když je hub nedostupný, výchozí je 256 |
| `KAZAMI_CA_FILE` | Soubor s certifikátem vaší vlastní autority, pokud ji hub používá |
| `KAZAMI_HUB_PIN` | Otisk klíče hubu, který si certifikát podepsal sám |
| `KAZAMI_ACTIONS` | `true` dovolí lidem spouštět, zastavovat a restartovat kontejnery na tomto serveru, viz níže |
| `KAZAMI_DOCKER_SOCKET` | Kde hledat Docker nebo Podman, výchozí je `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Na co dalšího se agent smí dotazovat, například `10.0.5.0/24,10.0.7.3`. Bez této proměnné jen na vlastní server. `off` dotazování úplně zakáže |
| `KAZAMI_LOGS_ALLOW` | Další složky, ve kterých agent smí číst soubory s logy, například `/srv/shop/logs,/opt/app/logs`. Bez této proměnné jen `/var/log`. `off` čtení souborů úplně zakáže |
| `KAZAMI_CHECKS_ALLOW` | Ve kterých dalších privátních sítích smí agent [kontrolovat adresy](checks#kdo-kontroluje), například `10.0.5.0/24`. `off` kontroly úplně zakáže |
| `KAZAMI_PROCESSES` | Co sbírat o [procesech](#procesy): `on` jsou názvy programů, to je výchozí; `args` přidá i argumenty; `off` nesbírá nic |
| `KAZAMI_SMART` | `true` zapne dotazy na stav disků. Potřebuje víc práv, viz níže |
| `KAZAMI_WATCH_…` | Komu tento agent oznámí, [že přestal fungovat samotný hub](alerts#když-přestane-fungovat-samotný-hub) |
| `KAZAMI_HUB_CONNECT` | Kam se připojovat místo adresy hubu, například `127.0.0.1:443` pro agenta na stejném stroji jako hub |

### Server bez Dockeru

Agent je jediný program, může proto běžet i jako služba systemd. Dejte `kazami-agent` do `/usr/local/bin`, hotový soubor služby `kazami-agent.service` do `/etc/systemd/system` a adresu hubu s klíčem zapište do `/etc/kazami-agent.env`. Pak spusťte `systemctl enable --now kazami-agent`.

### Podman

Kontejnery v Podmanu 4 a novějším vidí agent stejně jako kontejnery v Dockeru. Nejdřív na serveru zapněte socket Podmanu a spouštění kontejnerů po restartu stroje:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Pak vezměte příkaz z průvodce, nahraďte `docker run` za `sudo podman run` a řádky `--restart` a `docker.sock` těmito:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Řádek `label=disable` je potřeba tam, kde je zapnutý SELinux: bez něj se agent k socketu nedostane. Pokud agent běží jako služba systemd, stačí `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` v `/etc/kazami-agent.env`.

**Kontejnery běžného uživatele.** Každý uživatel má svůj Podman a agent se dívá jen do jednoho. Spusťte pod tímto uživatelem `systemctl --user enable --now podman.socket`, připojte socket `/run/user/1000/podman/podman.sock` (místo 1000 dejte číslo uživatele) a přidejte do příkazu `--cap-add DAC_OVERRIDE`: bez tohoto práva cizí socket otevřít nejde.

### Stav disků

Pole mdraid a pooly ZFS vidí agent rovnou: jestli z pole nevypadl disk a jestli neprobíhá obnova. Aby se mohl na stav (SMART) zeptat samotného disku, potřebuje víc práv, proto je to ve výchozím stavu vypnuté.

- **Nový hostitel** – zapněte v průvodci **Stav disků (SMART)**.
- **Server s hubem** – spusťte instalační skript znovu s `--smart`.
- **Agent už běží** – odstraňte kontejner a spusťte stejný příkaz doplněný o řádky níže. Klíč i svazek zůstanou stejné.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

U služby systemd přidejte `KAZAMI_SMART=true` do `/etc/kazami-agent.env`, spusťte `systemctl edit kazami-agent`, zapište řádky níže a službu restartujte:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Důležité.** `SYS_ADMIN` je široké právo, blízké právům správce systému. Agent s ním jen čte, ale pokud je to na vás moc, nechte SMART vypnutý: pole a pooly jsou vidět i bez něj.

Agent se disků ptá každých 10 minut a ty, které spí, nebudí. Dokud disk spí, vidíte jeho poslední odpověď. Se SMARTem získáte také zaplnění a chyby poolů ZFS.

Disky SAS a disky za hardwarovým řadičem RAID vidět nejsou. Virtuální disky žádný stav nehlásí.

### Grafické karty

- **AMD a Intel** fungují bez nastavování. U Intelu je využití podíl času, kdy karta nespala.
- **NVIDIA** potřebuje ovladač a NVIDIA Container Toolkit. Zapněte v průvodci **Grafická karta NVIDIA**, nebo přidejte do příkazu `--gpus all`. Službě systemd stačí ovladač s programem `nvidia-smi`.

Kartu, která usnula, agent nebudí: její využití je nula.

## Stránka hostitele

Otevřete hostitele ze seznamu a uvidíte všechny jeho metriky: CPU, paměť, disk, síť, Load average a teplotu. Pokud je server má, také grafické karty, ventilátory a baterii. Období grafů zvolíte nahoře na stránce (1 h, 6 h, 24 h, 7 d), data se obnovují sama.

![Stránka hostitele: grafy a události](host.jpg)

Tažením přes kterýkoli graf vyberete časový úsek. Zvýrazní se ve všech grafech a tlačítko **Logy za tento úsek** otevře logy hostitele přesně za tu dobu.

Tlačítko **Přiblížit** zobrazí jen vybraný úsek.

Grafy jsou pod sebou na společné časové ose: najeďte na jeden a uvidíte, co se v tu chvíli dělo v ostatních. Tečkovaná čára je stejná doba včera, u období delších než den před týdnem. Pokud se hostitel přestal ozývat, je tento čas ve všech grafech vyznačený červeně.

Vpravo od grafů jsou události hostitele, kontejnery, které ho nejvíc zatěžují, stav jeho disků, sbírané logy a údaje o serveru.

### Procesy

Pod grafy CPU a paměti vidíte, které programy server zatěžovaly. Přetáhněte myší přes špičku a seznam ukáže, kdo ji způsobil, i když to bylo včera v noci. Bez výběru ukazuje posledních pět minut.

- **Jeden řádek je jeden program.** Dvacet procesů `php-fpm` v jednom kontejneru je jeden řádek s číslem 20.
- **Vedle názvu** je kontejner s odkazem nebo jednotka systemd.
- **CPU** je průměr za zvolenou dobu, 100 % je jedno jádro. **Paměť** je maximum za tuto dobu; co procesy jednoho programu sdílejí, se počítá jen jednou.
- **Jen to, co stojí za řeč.** Agent posílá prvních deset programů podle CPU a prvních deset podle paměti, a to od 1 % jádra nebo 50 MB. Program, který v seznamu není, na serveru přesto běžet může.
- **Krátké procesy**, třeba kroky buildu, se počítají do zátěže programu, který je spustil.

Stejný seznam má i stránka kontejneru, pokud v něm běží víc programů. Pro dashboard jsou připravené metriky **CPU procesů** a **Paměť procesů** a zeptat se můžete i Kazami AI: „co ve tři ráno zatěžovalo db-01?“.

Agent posílá jen názvy programů, protože v argumentech mohou být hesla. Pokud argumenty potřebujete, nastavte přímo na serveru `KAZAMI_PROCESSES=args`. Agent před odesláním skryje, co vypadá jako heslo, ale každý tajný údaj nepozná nikdo. `KAZAMI_PROCESSES=off` sběr vypne. Z hubu nejde změnit ani jedno.

Kolik procesy čtou z disků a zapisují na ně, sdělí jádro jen s právem `SYS_PTRACE`: přidejte do příkazu agenta `--cap-add SYS_PTRACE`. Toto právo dovoluje číst paměť kteréhokoli programu na serveru, proto ho nedávejte bez důvodu.

### Logy ze souborů

Zapisuje program logy do souboru, a ne na stdout kontejneru? Agent umí číst i ty.

1. Na stránce hostitele stiskněte na kartě **Logy** tlačítko **Nastavit**.
2. Vyberte některý ze souborů, které agent našel, nebo stiskněte **Přidat soubor** a zadejte úplnou cestu. Může obsahovat `*` a `?`: `/var/log/nginx/*.log`.
3. Zkontrolujte název: pod ním řádky najdete v sekci **Logy**. Pokud je to název služby bez kontejneru, budou i na její stránce.
4. Uložte. Do půl minuty uvidíte u souboru, jestli ho agent čte, a pokud ne, tak proč.

Soubory nginx, Postgresu a MySQL Kazami rovnou rozebere na pole: můžete hledat `status:>=500` nebo počítat řádky podle `path`. Slouží k tomu přepínač pod souborem, stačí ho zapnout jednou.

- **Staré řádky** agent neposílá: jen poslední hodinu a pak všechno nové.
- **Rotace** žádné řádky neztratí. S `copytruncate` kopii nekomprimujte hned (`delaycompress`): agent z ní dočítá poslední řádky. Po restartu pokračuje od stejného místa.
- **Víceřádkové záznamy**, třeba chyba s výpisem zásobníku, přijdou jako jeden řádek.
- **Komprimované soubory** (`.gz`) a binární soubory agent nečte.
- Hostitel může mít nejvýše 20 cest a 100 souborů.

**Další složky.** Agent čte jen `/var/log`: jinak by ten, kdo se dostane do hubu, mohl přečíst kterýkoli soubor na serveru. Další složky povoluje vlastník serveru, a to přímo na něm:

- **Nový hostitel** – zadejte je v průvodci do pole **Složky s logy**.
- **Server s hubem** – přidejte do `/opt/kazami/.env` řádek `KAZAMI_LOGS_ALLOW=/srv/shop/logs` a spusťte tam `docker compose up -d`.
- **Agent už běží** – odstraňte jeho kontejner a spusťte stejný příkaz doplněný o `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. Klíč i svazek zůstanou stejné.

Odkaz, který vede mimo povolenou složku, agent neotevře.

### Disky a pole

Tato část se objeví, když agent ví o discích, polích RAID nebo poolech ZFS. První je to, co vyžaduje pozornost.

| Stav | Co znamená | Co dělat |
| --- | --- | --- |
| **v pořádku** | Všechno je dobré | – |
| **bez redundance** | Pole nebo pool funguje, ale další poruchu nepřežije, případně má pool chyby | Vyměňte disk, který vypadl |
| **brzy selže** | Disk sám hlásí, že je čas ho vyměnit | Zkontrolujte zálohu a disk vyměňte |
| **vadný** | Pole nebo pool se zastavil | Obnovte data |
| **nehlásí stav** | Disk o svém stavu nic nesděluje | – |

Sektory čekající na přemapování a nečitelné sektory jsou špatné znamení, i když se disk sám považuje za zdravý.

### Přesun nebo odebrání hostitele

Tlačítko **Spravovat** nahoře na stránce vidí lidé, kteří smějí hostitele měnit.

- **Projekt hostitele.** Nová data půjdou do zvoleného projektu, staré grafy zůstanou v předchozím. Volba na tomto místě má přednost před klíčem agenta: ten rozhoduje jen při prvním připojení.
- **Odebrat hostitele.** Hostitel zmizí ze seznamů a jeho agent přestane posílat data. Už nasbírané metriky zůstanou do konce doby uchovávání.

Když změníte `KAZAMI_HOSTNAME`, je to pořád týž hostitel a staré odkazy na něj fungují dál. V grafech zůstanou data pod starým názvem zvlášť.

## Služby

**Služba** je jeden program, třeba API nebo databáze, ať má kontejnerů kolik chce. Nic se nenastavuje, služby najde Kazami samo:

- **Docker Compose a Podman** – služba ze souboru Compose. Několik jejích kontejnerů na jednom serveru je jedna služba.
- **Docker Swarm** – služba stacku s kontejnery na všech serverech.
- **Kontejner bez Compose** – služba pojmenovaná podle kontejneru.
- **OTLP** – program, který sám posílá metriky, logy a trasování, podle `service.name`.

Na stránce služby jsou na jedné časové ose požadavky, zátěž všech jejích kontejnerů a logy. Požadavky, chyby a dobu odezvy uvidíte, pokud program posílá přes OTLP trasování nebo metriky HTTP. Pod grafy jsou časté chyby z logů, vpravo události, hostitelé, kontejnery a zdroje dat. **„běží 2 z 3 kontejnerů“** počítá kontejnery, které Kazami našlo: odstraněný kontejner zmizí z obou čísel.

### Metriky databází a nginx

Kazami pozná **PostgreSQL**, **MySQL** a MariaDB, **Redis** a Valkey a **nginx** podle image kontejneru. Má pro ně hotové grafy a pravidla: spojení, dotazy, úspěšnost cache, paměť, velikost databází.

1. Otevřete službu a stiskněte **Připojit metriky**.
2. Spusťte příkaz, který se zobrazí. Vytvoří uživatele, který smí jen číst statistiky, i s připraveným heslem. U nginx je to blok konfigurace.
3. Stiskněte **Ověřit**. Když něco nesedí, Kazami to řekne slovy: chybí spojení, heslo je špatné, chybí oprávnění.
4. Stiskněte **Zobrazit grafy**. Zároveň se zapnou hotová pravidla. Každé z nich pokrývá všechny programy tohoto typu v projektu.

Nic neinstalujete: databázi čte agent na stejném hostiteli. Nemusíte ani publikovat její port.

- **Program bez kontejneru.** V sekci **Služby** stiskněte **Přidat službu** a vyberte program a hostitele.
- **Vlastní image.** Pokud Kazami program nepoznalo, klikněte na jeho typ pod názvem služby a vyberte správný. Totéž udělá label kontejneru `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`).
- **Exportér už máte.** Stiskněte v okně **Sbírá už metriky nějaký exportér?** a vyberte jeho zdroj.
- **Vlastní grafy.** **Kopírovat do dashboardů** vytvoří kopii stránky, kterou můžete měnit. Samotná stránka se aktualizuje spolu s Kazami.

#### Kde je uložené heslo

Obvykle ho uchovává hub, a to šifrovaně. Pokud vám to nevyhovuje, zvolte **Do souboru na hostiteli**: uložte heslo do souboru v `/etc/kazami/secrets` a Kazami dejte jen název souboru. Agent ho přečte a hubu ho nikdy neposílá. Po změně hesla stačí upravit soubor.

#### Co agent umí

- PostgreSQL, MySQL a Redis čtou exportéry Prometheus. V image agenta už jsou a běží, jen když je taková databáze připojená. Pokud agent běží jako služba systemd, rozbalte archiv `kazami-exporters` z vydání do `/usr/local/lib/kazami-agent`.
- Exportér nedostane práva agenta: soubory serveru ani Docker nevidí. Je k tomu potřeba Linux 5.13 nebo novější. Na jádrech starších než 6.7 nejsou jeho odchozí spojení omezená na port databáze.
- Statistiky jednotlivých tabulek chybí: ve velké databázi by to byly desítky tisíc řad. Pokud je potřebujete, spusťte vlastní postgres_exporter a připojte ho jako zdroj.
- Vlastní build exportéru se nastavuje na serveru: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, podobně `MYSQL` a `REDIS`. Musí to být staticky slinkovaný soubor.

### Jedna služba na více serverech

Stejný soubor Compose na dvou serverech ukazuje Kazami jako dvě služby: nejčastěji jsou to různé programy. Pokud jde o jeden, stiskněte na stránce služby **Sloučit** a zátěž i grafy budou společné. **Rozdělit podle hostitelů** to vrátí. Staré odkazy fungují v obou případech. Služby ze Swarmu se slučují samy.

### Propojení dat OTLP s kontejnery

Pokud program posílá id svého kontejneru (atribut `container.id`, mnoho SDK ho přidává), ukáže Kazami jeho data na stránce služby samo. Jinak otevřete službu programu, stiskněte **Vybrat kontejnery** a zvolte správnou službu. Propojení zrušíte ikonou vedle zdroje. Vaše volba má přednost před automatickou.

### Služby, nebo kontejnery v menu

V levém menu je jeden z obou seznamů, druhý je na vedlejší záložce. Volí se v **Nastavení → Obecné → Služby a kontejnery** pro celou organizaci. Nové organizace začínají se **Službami**. Pokud má každý program jeden kontejner, jsou praktičtější **Kontejnery**.

## Kontejnery

Dole na stránce hostitele jsou jeho kontejnery s hlavními metrikami. Seznam ze všech hostitelů najdete v sekci **Kontejnery**.

Stavy kontejneru:

| Stav | Co znamená |
| --- | --- |
| **Běží** | Všechno je v pořádku. |
| **Unhealthy** | Kontejner běží, ale healthcheck selhává. |
| **Smyčka restartů** | Kontejner opakovaně padá a znovu se spouští. |
| **Ukončen** | Kontejner skončil s chybou. |
| **Zastaven** | Kontejner skončil bez chyby nebo ho někdo zastavil ručně. |
| **Offline** | Agent na hostiteli se neozývá, stav proto není známý. |

Smyčka restartů znamená tři a více restartů za 10 minut. Kolik jich bylo za poslední hodinu, ukazuje sloupec **Restarty**.

U spadlého kontejneru vidíte, proč spadl: kód ukončení, nedostatek paměti a poslední řádek výstupu. Pokud se tento řádek zobrazovat nemá, dejte kontejneru label `kazami.logs=false`.

Odstraněný kontejner zmizí ze seznamů hned. Ten, který spadl a pak byl odstraněn, zůstane ještě den, abyste ho nepřehlédli.

Klikněte na kontejner a uvidíte podrobnosti, grafy, logy a **Události**: spuštění, pády a restarty za 30 dní. Pokud kontejner právě selhává, je doba od začátku výpadku vyznačená ve všech grafech.

### Ovládání kontejnerů

Kontejner můžete z jeho stránky **spustit**, **zastavit** a **restartovat**. Ve výchozím stavu je to vypnuté: povolení dáváte přímo na serveru a z Kazami ho nezapne nikdo, ani vlastník.

- **Nový hostitel**: zapněte v průvodci **Povolit ovládání**.
- **Server s hubem**: spusťte instalační skript znovu s `--actions`.
- **Agent už běží**: odstraňte kontejner agenta a spusťte stejný příkaz doplněný o `-e KAZAMI_ACTIONS=true`. Klíč i svazek zůstanou stejné.

Tlačítka vidí vlastník, správci a lidé, jejichž role má oprávnění **Ovládání kontejnerů**. Inženýr ho ve výchozím nastavení nemá. API tokeny, Kazami AI ani asistenti přes MCP kontejnery ovládat nemohou.

Zastavení a restart je potřeba potvrdit druhým kliknutím. Každá akce se zapíše do sekce **Auditní log**: kdo, co a kdy udělal, a pokud to nevyšlo, tak proč. Když agent do 10 sekund neodpoví, příkaz se zruší a později se už neprovede.

Pokud to chcete zakázat u jednoho kontejneru, dejte mu label `kazami.actions=false`. Hub i agent ho už mají. Odstraňovat kontejnery, měnit jejich nastavení ani otevírat v nich terminál Kazami neumí.

> **Důležité.** S tímto povolením může kontejnery na serveru zastavit každý, kdo se dostane do hubu. Zapínejte ho jen tam, kde ho opravdu potřebujete, a požádejte lidi, ať si zapnou přihlášení s kódem.

### Docker Swarm

Dejte agenta na každý server clusteru: vidí jen kontejnery svého serveru. Nic dalšího se nenastavuje.

- Kontejner se jmenuje podle svého místa ve službě: `shop_api.2` je druhý kontejner služby `api` ze stacku `shop`. Když ho Swarm nahradí novým, historie a grafy pokračují pod stejným názvem.
- V sekci **Kontejnery** spojí seskupení **Stack** stacky ze Swarmu a projekty Compose, **Služba** všechny kontejnery jedné služby.
- Swarm spadlý kontejner nerestartuje, ale vytvoří nový. Kazami to počítá jako restart, takže smyčka restartů je vidět i tady.
- Tlačítka pro ovládání tyto kontejnery nemají: místo zastaveného by Swarm hned spustil nový. Změňte přímo službu, například příkazem `docker service update --force shop_api`.
- Pokud chcete vidět cluster jako celek, tedy servery, potřebný počet kontejnerů a co se nespouští, zapněte [clustery](clusters). Stejný článek popisuje, jak připojit Kubernetes.
