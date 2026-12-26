---
title: Klastre
description: Docker Swarm a Kubernetes ako celok. Servery, služby, koľko kontajnerov treba a prečo ich je menej.
---

Agent na serveri vidí iba vlastné kontajnery. Sekcia **Klastre** k tomu pridáva, čo vie samotný klaster: ktoré servery doň patria, koľko kontajnerov potrebuje každá služba a čo neštartuje. Kazami zatiaľ pozná **Docker Swarm** a **Kubernetes**: vlastný, k3s, RKE2 aj cloudový.

## Zapnutie

Klastre sú vypnuté, kým o ne nepožiadate. Zapína ich vlastník hubu v sprievodcovi prvotným nastavením alebo neskôr v časti **Nastavenia → Dáta a zálohy**, v bloku **Funkcie**. V menu pribudne sekcia **Klastre**.

Kým sú vypnuté, agenty sa na klaster nepýtajú a jeho hosty a služby vidíte ako obvykle.

## Pripojenie Docker Swarmu

- **Na serveroch už agenty sú.** Netreba robiť nič, klaster sa zobrazí do minúty. Stačí agent aspoň na jednom manageri.
- **Agenty ešte nemáte.** Stlačte **Pripojiť klaster** a spustite príkaz na manageri. Swarm nainštaluje agenta na každý server, aj na tie, ktoré pribudnú neskôr.

> Agent iba číta. V popise služby sú premenné prostredia a v nich môžu byť heslá: agent ich zahadzuje a hubu ich nikdy neposiela.

### Ak klaster nevidíte

O Swarme vedia iba managery. Ak je agent len na workeroch, stránka to oznámi a vymenuje ich. Nainštalujte agenta na ktorýkoľvek manager.

Ak je agent na viacerých manageroch, o klastri informuje jeden z nich. Keď sa odmlčí, hub sa do minúty či dvoch opýta iného.

## Pripojenie Kubernetes

Fungujú tam dve časti jedného agenta: pod na každom uzle a jeden navyše, `kazami-cluster`, ktorý informuje o klastri ako celku.

Otvorte **Klastre → Pripojiť klaster → Kubernetes**, vyberte projekt a miesto, kde klaster beží, a spustite príkaz tam, kde máte nastavený `kubectl`. Okno počká na prvé dáta a otvorí stránku klastra, zvyčajne do minúty.

- **Helm** je jeden príkaz. Aktualizuje aj agenta. Všetky nastavenia sú vo [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** je to isté bez Helmu: hotový súbor a kľúč v Secrete.

> Agent iba číta. K Secrets a ConfigMaps nemá prístup, nemôže spúšťať príkazy v podoch a nič nemení. Premenné a argumenty podov zahadzuje a hubu ich nikdy neposiela.

Agent na uzle potrebuje priečinky servera: berie z nich metriky a logy. Ak ich klaster podom zakazuje, povoľte ich pre namespace `kazami`: príkaz je v tom istom okne.

- **GKE Autopilot, EKS Fargate.** Na uzly nedovolia nič inštalovať, preto funguje iba `kazami-cluster`. Stav, udalosti a príčiny vidno, záťaž uzlov a logy podov nie.
- **OpenShift.** Vyberte ho v okne: chart pridá povolenie, ktoré potrebuje.

### Čím sa líši od Swarmu

- **Názvy kontajnerov.** Názvy podov sú náhodné, preto sa kontajner volá podľa poradového čísla svojho miesta: `shop_api.1`. Nový pod zaujme miesto starého a grafy pokračujú. Názov podu je na stránke kontajnera a v logoch, dá sa podľa neho hľadať.
- **Varovania Kubernetes** sa ukladajú do logov, typ zdroja je **Kubernetes**. Samotný klaster si ich pamätá asi hodinu.
- **Aktualizácia sa zasekla.** Ak nová verzia neštartuje a stará funguje, stránka to oznámi.
- **Zväzky** ukazujú, ako sú zaplnené. **Plánované úlohy** ukazujú, ako sa skončil posledný beh.
- **Štítok `cluster`** majú všetky metriky uzlov a podov.
- Spúšťať a zastavovať kontajnery z Kazami sa tu nedá: v Kubernetes o tom rozhoduje sám klaster.

### Ak niečo chýba

- **„O celom klastri zatiaľ nikto nič neoznámil“**: skontrolujte pod `kazami-cluster` v namespace `kazami`.
- **„Klaster nedovolí agentovi čítať“**: rola `kazami-cluster` má obmedzené práva. Spustite príkaz z okna ešte raz.
- **„Uzol sleduje ešte jeden agent“**: na serveri zostal agent v Dockeri. Odstráňte ho, inak dáta prichádzajú dvakrát.
- **Kontajnery nemajú grafy**: agent na uzle sa nedostane ku kubeletu. Príčina je na stránke hosta.

## Stránka klastra

Hore je stav v jednej vete: „Funguje, ale 2 služby nebežia v plnom počte“. Pod ním:

- **Čo neštartuje**: služba, príčina a koľko kontajnerov chýba.
- **Súhrn**: servery, potrebný a skutočný počet kontajnerov a záťaž serverov na jednej časovej osi. Vedľa sú udalosti klastra za 30 dní.
- **Servery**: rola, stav, záťaž. Server v údržbe je označený.
- **Služby**: koľko kontajnerov beží z tých, ktoré treba. Je tu aj služba, ktorá nemá ani jeden.
- **Zväzky**: ktoré zväzky služby potrebujú a kde tieto služby bežia.

| Príčina | Čo skontrolovať |
| --- | --- |
| Žiadny vhodný server | Či je dosť pamäte a jadier a či nie sú obmedzenia umiestnenia príliš prísne |
| Image sa nedá stiahnuť | Názov a tag image, prístup k registry zo serverov |
| Padá pri štarte | Posledné riadky logu služby, kód ukončenia |
| Healthcheck zlyháva | Samotný healthcheck a čas, ktorý program potrebuje na štart |
| Neštartuje | Zväzky, porty a siete v popise služby |

Na stránke služby pribudne „beží 2 z 3 potrebných“, na stránke hosta jeho rola v klastri. Zoznamy hostov a služieb sa dajú filtrovať podľa klastra.

## Alerty

Pravidlá sú pripravené od začiatku, na každý druh problému jedno. V správe je príčina, kód ukončenia a posledný riadok, ktorý program vypísal:

- **Pre službu nie je server** dlhšie ako dve minúty.
- **Kontajner stále padá**: tri pády za 10 minút.
- **Služba nebeží v plnom počte** dlhšie ako päť minút. Bežná aktualizácia trvá kratšie.
- **Image sa nedá stiahnuť** dlhšie ako dve minúty.
- **Aktualizácia sa zasekla**: nová verzia neštartuje dlhšie ako päť minút a stará funguje.
- **Zväzok sa zapĺňa**: viac ako 90 % je obsadených dlhšie ako päť minút. Zväzok na disku uzla sa neráta, na ten upozorní pravidlo o diskoch.
- **Úloha zlyhala**: posledný beh sa skončil chybou.
- **Server klastra neodpovedá** dlhšie ako dve minúty. Ak mlčí aj jeho agent, dostanete jeden alert, a to o hoste.

Jeden problém znamená jeden alert: ak sa pod často reštartuje alebo mu zlyháva probe, samostatný alert o neúplnom počte nepríde.

Server, ktorý ste vyradili z klastra a vypli, nie je incident: zo zoznamu hostov zmizne bez alertu. Keď ho znova zapnete, vráti sa sám aj s celou históriou.

Vo vlastných pravidlách a grafoch môžete použiť metriky `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` a `cluster_node_ready` so štítkami `cluster`, `namespace` a `service`.

## Kazami AI

Opýtajte sa bežnou rečou: „Prečo v produkcii neštartuje api?“ Asistent vidí stav klastra, príčiny, zväzky, úlohy a udalosti, presne v tom rozsahu, v akom ich môžete vidieť vy.

## Názov a odstránenie

Prvý klaster sa volá `swarm` alebo `kubernetes`. Premenujete ho v menu na jeho stránke: metriky a alerty budú pokračovať pod novým názvom.

Klaster, ktorý už nejaký čas neposiela dáta, môžete odstrániť. Hosty, služby a metriky zostanú.
