---
title: Klaszterek
description: A Docker Swarm és a Kubernetes egészében. Szerverek, szolgáltatások, hány konténer kell, és miért fut kevesebb.
---

A szerveren futó ügynök csak a saját konténereit látja. A **Klaszterek** szakasz ehhez hozzáteszi, amit maga a klaszter tud: mely szerverek tartoznak hozzá, hány konténer kell az egyes szolgáltatásoknak, és mi nem indul el. A Kazami jelenleg a **Docker Swarmot** és a **Kubernetest** ismeri: a sima Kubernetest, a k3s-t, az RKE2-t és a felhőszolgáltatókét.

## Bekapcsolás

A klaszterek alapértelmezés szerint ki vannak kapcsolva. A hub tulajdonosa a kezdeti beállítás varázslójában vagy később a **Beállítások → Adatok és mentések** oldalon, a **Funkciók** blokkban kapcsolhatja be őket. A menüben ekkor megjelenik a **Klaszterek** pont.

Amíg ki vannak kapcsolva, az ügynökök semmit sem kérdeznek a klaszterről, a gazdagépei és a szolgáltatásai pedig a szokásos módon láthatók.

## Docker Swarm csatlakoztatása

- **Az ügynökök már a szervereken vannak.** Nincs teendő: a klaszter egy percen belül megjelenik. Elég, ha legalább egy manageren fut ügynök.
- **Még nincsenek ügynökök.** Kattintson a **Klaszter csatlakoztatása** gombra, és futtassa a parancsot az egyik manageren. A Swarm minden szerverre telepíti az ügynököt, a később csatlakozókra is.

> Az ügynök csak olvas. A szolgáltatások leírásában környezeti változók is vannak, ezekben pedig jelszavak lehetnek: az ügynök eldobja őket, és soha nem küldi el a hubnak.

### Ha a klaszter nem látszik

A Swarmról csak a managerek tudnak. Ha az ügynök csak workereken fut, az oldal ezt jelzi, és meg is nevezi őket. Telepítse az ügynököt bármelyik managerre.

Ha több manageren is fut ügynök, közülük egy ad adatot a klaszterről. Ha ez elhallgat, a hub egy-két percen belül egy másikat kérdez.

## Kubernetes csatlakoztatása

Itt ugyanannak az ügynöknek két része dolgozik: egy-egy pod minden node-on, és még egy, a `kazami-cluster`, amely a klaszter egészéről ad adatot.

Nyissa meg a **Klaszterek → Klaszter csatlakoztatása → Kubernetes** ablakot, válassza ki a projektet és azt, hogy hol fut a klaszter, majd futtassa a parancsot ott, ahol a `kubectl` be van állítva. Az ablak megvárja az első adatokat, és megnyitja a klaszter oldalát, általában egy percen belül.

- **Helm** — egyetlen parancs. Az ügynök frissítése is ezzel történik. Az összes beállítás a [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml) fájlban van.
- **kubectl** — ugyanez Helm nélkül: egy kész fájl, a kulcs pedig egy Secretben.

> Az ügynök csak olvas. A Secretekhez és a ConfigMapekhez nem fér hozzá, a podokban nem tud parancsot futtatni, és semmit sem módosít. A podok változóit és argumentumait eldobja, soha nem küldi el a hubnak.

A node ügynökének szüksége van a szerver mappáira: ezekből veszi a metrikákat és a naplókat. Ha a klaszter ezt megtiltja a podoknak, engedélyezze a `kazami` namespace számára: a parancs ugyanabban az ablakban van.

- **GKE Autopilot, EKS Fargate.** Itt senki sem telepíthet semmit a node-okra, ezért csak a `kazami-cluster` működik. Az állapot, az események és az okok láthatók, a node-ok terhelése és a podok naplói nem.
- **OpenShift.** Válassza ki az ablakban: a chart megadja a szükséges engedélyt.

### Miben más, mint a Swarm

- **A konténerek neve.** A podok neve véletlenszerű, ezért a konténert a helyének a száma nevezi meg: `shop_api.1`. A régi pod helyére új lép, és a grafikonok folytatódnak. A pod neve a konténer oldalán és a naplókban látható, keresni is lehet rá.
- **A Kubernetes figyelmeztetései** a naplókba kerülnek, a forrás típusa **Kubernetes**. Maga a klaszter nagyjából egy óráig emlékszik rájuk.
- **Elakadt frissítés.** Ha az új verzió nem indul el, a régi viszont működik, az oldal ezt jelzi.
- **A köteteknél** látszik, mennyire teltek meg. **Az ütemezett feladatoknál** az, hogyan végződött az utolsó futás.
- **A `cluster` címke** a node-ok és a podok minden metrikáján rajta van.
- A konténerek a Kazamiból nem indíthatók és nem állíthatók le: a Kubernetesben erről maga a klaszter dönt.

### Ha valami hiányzik

- **„A teljes klaszterről még nem érkezett adat”**: ellenőrizze a `kazami-cluster` podot a `kazami` namespace-ben.
- **„A klaszter nem engedi az ügynöknek olvasni ezt”**: a `kazami-cluster` szerepkörét szűkítették. Futtassa újra az ablakban látható parancsot.
- **„Ezt a node-ot egy Kubernetesen kívüli ügynök is figyeli”**: a szerveren még ott van egy Dockerben futó ügynök. Távolítsa el, különben az adatok duplán érkeznek.
- **A konténereknek nincsenek grafikonjaik**: a node ügynöke nem éri el a kubeletet. Az ok a gazdagép oldalán látható.

## A klaszter oldala

Felül egy mondatban az állapot olvasható: „Működik, de 2 szolgáltatás hiányos”. Alatta:

- **Mi nem indul el**: a szolgáltatás, az ok, és hogy hány konténer hiányzik.
- **Összegzés**: a szerverek, a szükséges és a futó konténerek száma, valamint a szerverek terhelése egy időtengelyen. Mellette a klaszter eseményei az utolsó 30 napból.
- **Szerverek**: szerepkör, állapot, terhelés. A karbantartás alatt álló szerver meg van jelölve.
- **Szolgáltatások**: hány konténer fut a szükségesek közül. Az a szolgáltatás is itt van, amelynek egyetlen konténere sincs.
- **Kötetek**: mely kötetekre van szükségük a szolgáltatásoknak, és hol futnak ezek a szolgáltatások.

| Ok | Mit ellenőrizzen |
| --- | --- |
| Nincs megfelelő szerver | Van-e elég memória és mag, nem túl szigorúak-e az elhelyezési feltételek |
| Az image nem tölthető le | Az image neve és tagje, elérik-e a szerverek a registryt |
| Induláskor összeomlik | A szolgáltatás naplójának utolsó sorai, a kilépési kód |
| Az állapotellenőrzés sikertelen | Maga az állapotellenőrzés, és hogy mennyi idő kell a programnak az induláshoz |
| Nem indul el | A kötetek, a portok és a hálózatok a szolgáltatás leírásában |

A szolgáltatás oldalán megjelenik, hogy „2 fut a szükséges 3 közül”, a gazdagép oldalán pedig a klaszterben betöltött szerepköre. A gazdagépek és a szolgáltatások listája klaszter szerint is szűrhető.

## Riasztások

A szabályok kezdettől készen állnak, minden hibafajtához egy. Az üzenetben benne van az ok, a kilépési kód és a program által írt utolsó sor:

- **Nincs szerver egy szolgáltatáshoz** — több mint két perce.
- **Folyton összeomló konténer** — három összeomlás 10 percen belül.
- **Hiányos szolgáltatás** — több mint öt perce. Egy szokásos frissítés ennél rövidebb.
- **Egy image nem tölthető le** — több mint két perce.
- **Elakadt egy frissítés** — az új verzió több mint öt perce nem indul el, a régi működik.
- **Megtelik egy kötet** — több mint öt perce 90% felett foglalt. A node lemezén lévő kötet nem számít, arról a lemezek szabálya szól.
- **Egy feladat nem sikerült** — az utolsó futás hibával ért véget.
- **A klaszter egyik szervere nem válaszol** — több mint két perce. Ha az ügynöke sem jelentkezik, csak egy riasztás jön, a gazdagépről.

Egy hibából egy riasztás lesz: ha egy pod gyakran újraindul, vagy nem felel meg a próbának, a hiányos szolgáltatásról már nem jön külön riasztás.

Az a szerver, amelyet kivett a klaszterből és kikapcsolt, nem incidens: riasztás nélkül lekerül a gazdagépek listájáról. Kapcsolja be újra, és magától visszakerül, az összes előzményével együtt.

A saját szabályaiban és grafikonjain ezeket a metrikákat használhatja: `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` és `cluster_node_ready`, a `cluster`, `namespace` és `service` címkékkel.

## Kazami AI

Kérdezzen a saját szavaival: „miért nem indul el az api a productionben?”. Az asszisztens látja a klaszter állapotát, az okokat, a köteteket, a feladatokat és az eseményeket, pontosan annyit, amennyit Ön is láthat.

## Név és eltávolítás

Az első klaszter neve `swarm` vagy `kubernetes`. Az oldalán, a menüben nevezheti át: a metrikák és a riasztások az új néven folytatódnak.

Az a klaszter, amely egy ideje nem küldött adatot, eltávolítható. A gazdagépek, a szolgáltatások és a metrikák megmaradnak.
