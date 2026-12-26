---
title: Clustery
description: Docker Swarm a Kubernetes jako celek. Servery, služby, kolik kontejnerů je potřeba a proč jich běží méně.
---

Agent na serveru vidí jen své vlastní kontejnery. Sekce **Clustery** přidává to, co ví samotný cluster: které servery do něj patří, kolik kontejnerů která služba potřebuje a co se nespouští. Kazami teď rozumí **Docker Swarmu** a **Kubernetes**: čistému, k3s, RKE2 i těm v cloudu.

## Zapnutí

Clustery jsou vypnuté, dokud si o ně neřeknete. Vlastník hubu je zapne v průvodci úvodním nastavením nebo později v **Nastavení → Data a zálohy**, v bloku **Funkce**. V menu se pak objeví sekce **Clustery**.

Dokud jsou vypnuté, agenti se na nic o clusteru neptají a hostitelé a služby z clusteru jsou vidět jako obvykle.

## Připojení Docker Swarmu

- **Agenti už na serverech jsou.** Nemusíte dělat nic: cluster se objeví do minuty. Stačí agent aspoň na jednom manageru.
- **Agenti tam ještě nejsou.** Stiskněte **Připojit cluster** a spusťte příkaz na manageru. Swarm nainstaluje agenta na každý server, i na ty, které přibudou později.

> Agent jen čte. V popisu služby jsou proměnné prostředí a v nich mohou být hesla: agent je zahazuje a hubu je nikdy neposílá.

### Když cluster nevidíte

O Swarmu vědí jen managery. Pokud je agent jen na workerech, stránka to řekne a vyjmenuje je. Nainstalujte agenta na kterýkoli manager.

Pokud je agent na více managerech, posílá data o clusteru jeden z nich. Když se odmlčí, hub se do minuty či dvou zeptá jiného.

## Připojení Kubernetes

Tady pracují dvě části jednoho agenta: pod na každém uzlu a ještě jeden, `kazami-cluster`, který posílá data o clusteru jako celku.

Otevřete **Clustery → Připojit cluster → Kubernetes**, zvolte projekt a kde cluster běží a spusťte příkaz tam, kde máte nastavený `kubectl`. Okno počká na první data a otevře stránku clusteru, obvykle do minuty.

- **Helm** je jeden příkaz. Stejným příkazem agenta i aktualizujete. Všechna nastavení jsou ve [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** je totéž bez Helmu: hotový soubor a klíč v Secretu.

> Agent jen čte. K Secrets a ConfigMaps nemá přístup, nemůže spouštět příkazy v podech a nic nemění. Proměnné a argumenty podů zahazuje a hubu je nikdy neposílá.

Agent uzlu potřebuje složky serveru: bere z nich metriky a logy. Pokud to cluster podům zakazuje, povolte to pro namespace `kazami`: příkaz je ve stejném okně.

- **GKE Autopilot, EKS Fargate.** Na uzly tu nikdo nic nainstalovat nemůže, funguje proto jen `kazami-cluster`. Stav, události a příčiny vidět jsou, zátěž uzlů a logy podů ne.
- **OpenShift.** Zvolte ho v okně: chart přidá potřebné oprávnění.

### V čem se liší od Swarmu

- **Názvy kontejnerů.** Názvy podů jsou náhodné, kontejner se proto jmenuje podle čísla svého místa: `shop_api.1`. Nový pod zaujme místo starého a grafy pokračují. Název podu je na stránce kontejneru a v lozích a jde podle něj hledat.
- **Varování z Kubernetes** se ukládají do logů, typ zdroje je **Kubernetes**. Samotný cluster si je pamatuje asi hodinu.
- **Aktualizace uvízla.** Pokud se nová verze nespouští a běží předchozí, stránka to řekne.
- **Svazky** ukazují, jak jsou zaplněné. **Naplánované úlohy** ukazují, jak dopadl poslední běh.
- **Label `cluster`** mají všechny metriky uzlů a podů.
- Spouštět a zastavovat kontejnery z Kazami tu nejde: v Kubernetes o tom rozhoduje samotný cluster.

### Když něco chybí

- **„O clusteru jako celku zatím nikdo nic neposlal“**: zkontrolujte pod `kazami-cluster` v namespace `kazami`.
- **„Cluster nedovoluje agentovi číst“**: role `kazami-cluster` byla omezena. Spusťte znovu příkaz z okna.
- **„Uzel sleduje ještě jeden agent“**: na serveru zůstal agent v Dockeru. Odeberte ho, jinak data přicházejí dvakrát.
- **Kontejnery nemají grafy**: agent uzlu se nemůže dotázat kubeletu. Důvod je na stránce hostitele.

## Stránka clusteru

Nahoře je stav jednou větou: „Funguje, ale 2 služby neběží v plném počtu“. Pod ním:

- **Co se nespouští**: služba, příčina a kolik kontejnerů chybí.
- **Souhrn**: servery, potřebný a běžící počet kontejnerů a zátěž serverů na jedné časové ose. Vedle jsou události clusteru za 30 dní.
- **Servery**: role, stav, zátěž. Server v údržbě je označený.
- **Služby**: kolik kontejnerů běží z těch potřebných. Je tu i služba, které neběží ani jeden.
- **Svazky**: které svazky služby potřebují a kde tyto služby běží.

| Příčina | Co zkontrolovat |
| --- | --- |
| Žádný vhodný server | Jestli je dost paměti a jader a jestli nejsou příliš přísná omezení umístění |
| Image nejde stáhnout | Název a tag image, přístup serverů k registru |
| Padá při startu | Poslední řádky logu služby, kód ukončení |
| Healthcheck selhává | Samotný healthcheck a čas, který program potřebuje na start |
| Nespouští se | Svazky, porty a sítě v popisu služby |

Na stránce služby přibude „běží 2 z 3 potřebných“, na stránce hostitele jeho role v clusteru. Seznamy hostitelů a služeb jde filtrovat podle clusteru.

## Alerty

Pravidla jsou připravená od začátku, jedno na každý druh potíží. Ve zprávě je příčina, kód ukončení a poslední řádek, který program napsal:

- **Pro službu není server** déle než dvě minuty.
- **Kontejner opakovaně padá**: tři pády za 10 minut.
- **Služba neběží v plném počtu** déle než pět minut. Běžná aktualizace trvá kratší dobu.
- **Image nejde stáhnout** déle než dvě minuty.
- **Aktualizace uvízla**: nová verze se nespouští déle než pět minut a běží předchozí.
- **Svazek se zaplňuje**: déle než pět minut je obsazeno přes 90 %. Svazek na disku uzlu se nepočítá, ten hlídá pravidlo pro disky.
- **Úloha selhala**: poslední běh skončil s chybou.
- **Server clusteru neodpovídá** déle než dvě minuty. Pokud se neozývá ani jeho agent, dostanete jeden alert, a to o hostiteli.

Jedna potíž znamená jeden alert: když se pod často restartuje nebo neprochází jeho probe, nepřijde zvláštní alert o tom, že služba neběží v plném počtu.

Server, který jste vyřadili z clusteru a vypnuli, není incident: ze seznamu hostitelů zmizí bez alertu. Když ho zase zapnete, vrátí se sám i s celou historií.

Ve vlastních pravidlech a grafech můžete použít metriky `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` a `cluster_node_ready` s labely `cluster`, `namespace` a `service`.

## Kazami AI

Ptejte se vlastními slovy: „proč se v produkci nespouští api?“. Asistent vidí stav clusteru, příčiny, svazky, úlohy a události, a to v rozsahu, v jakém je smíte vidět vy.

## Název a odebrání

První cluster se jmenuje `swarm` nebo `kubernetes`. Přejmenujete ho v menu na jeho stránce: metriky a alerty pokračují pod novým názvem.

Odebrat můžete cluster, který už nějakou dobu neposílá data. Hostitelé, služby a metriky zůstanou.
