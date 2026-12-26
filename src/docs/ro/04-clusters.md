---
title: Clustere
description: Docker Swarm și Kubernetes în ansamblu. Servere, servicii, câte containere sunt necesare și de ce sunt mai puține.
---

Agentul de pe un server vede numai containerele de acolo. Secțiunea **Clustere** adaugă ce știe clusterul însuși: ce servere fac parte din el, câte containere îi trebuie fiecărui serviciu și ce nu pornește. Kazami înțelege acum **Docker Swarm** și **Kubernetes**: varianta obișnuită, k3s, RKE2 și clusterele din cloud.

## Activare

Clusterele sunt dezactivate până când le cereți. Proprietarul hubului le activează în asistentul de configurare sau mai târziu, în **Setări → Date**, blocul **Funcții**. În meniu apare secțiunea **Clustere**.

Cât timp sunt dezactivate, agenții nu întreabă nimic despre cluster, iar hosturile și serviciile lui se văd ca de obicei.

## Conectarea Docker Swarm

- **Agenții sunt deja pe servere.** Nu trebuie făcut nimic: clusterul apare în cel mult un minut. Este suficient un agent pe cel puțin un manager.
- **Încă nu există agenți.** Apăsați **Conectează un cluster** și rulați comanda pe un manager. Swarm instalează agentul pe fiecare server, inclusiv pe cele adăugate mai târziu.

> Agentul doar citește. Descrierea unui serviciu conține variabile de mediu, în care pot fi parole: agentul le ignoră și nu le trimite niciodată hubului.

### Dacă nu vedeți clusterul

Despre Swarm știu numai managerii. Dacă agentul este doar pe workeri, pagina vă spune acest lucru și îi enumeră. Instalați agentul pe oricare dintre manageri.

Dacă agentul rulează pe mai mulți manageri, despre cluster transmite date unul singur. Când acesta nu mai răspunde, hubul întreabă altul într-un minut sau două.

## Conectarea Kubernetes

Aici lucrează două părți ale aceluiași agent: câte un pod pe fiecare nod și încă unul, `kazami-cluster`, care transmite date despre cluster în ansamblu.

Deschideți **Clustere → Conectează un cluster → Kubernetes**, alegeți proiectul și locul în care rulează clusterul, apoi rulați comanda acolo unde este configurat `kubectl`. Fereastra așteaptă primele date și deschide pagina clusterului, de obicei în mai puțin de un minut.

- **Helm** înseamnă o singură comandă. Tot ea actualizează agentul. Toate setările sunt în [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** face același lucru fără Helm: un fișier pregătit și cheia într-un Secret.

> Agentul doar citește. Nu are acces la Secrets și ConfigMaps, nu poate rula comenzi în poduri și nu modifică nimic. Variabilele și argumentele podurilor le ignoră și nu le trimite niciodată hubului.

Agentul unui nod are nevoie de folderele serverului: din ele ia metricile și logurile. Dacă clusterul nu le permite podurilor acest lucru, permiteți-l pentru namespace-ul `kazami`: comanda este în aceeași fereastră.

- **GKE Autopilot, EKS Fargate.** Nu permit nimănui să instaleze ceva pe noduri, așa că funcționează numai `kazami-cluster`. Se văd starea, evenimentele și cauzele, dar nu și încărcarea nodurilor sau logurile podurilor.
- **OpenShift.** Alegeți-l în fereastră: chartul adaugă permisiunea necesară.

### Ce diferă față de Swarm

- **Numele containerelor.** Numele podurilor sunt aleatorii, de aceea un container este numit după numărul locului său: `shop_api.1`. Un pod nou ia locul celui vechi, iar graficele continuă. Numele podului este pe pagina containerului și în loguri și poate fi căutat.
- **Avertismentele Kubernetes** se păstrează în loguri, cu tipul sursei **Kubernetes**. Clusterul însuși le ține minte cam o oră.
- **O actualizare s-a blocat.** Dacă versiunea nouă nu pornește, iar cea veche funcționează, pagina spune acest lucru.
- **Volumele** arată cât sunt de pline. **Joburile programate** arată cum s-a încheiat ultima rulare.
- **Eticheta `cluster`** apare pe toate metricile nodurilor și podurilor.
- Pornirea și oprirea containerelor din Kazami sunt dezactivate: în Kubernetes, de asta se ocupă clusterul.

### Dacă lipsește ceva

- **„Despre întregul cluster nu a transmis încă nimeni date”**: verificați podul `kazami-cluster` din namespace-ul `kazami`.
- **„Clusterul nu îi permite agentului să citească”**: rolul `kazami-cluster` are mai puține drepturi decât trebuie. Rulați încă o dată comanda din fereastră.
- **„Nodul este urmărit și de un agent din afara Kubernetes”**: pe server a rămas un agent în Docker. Eliminați-l, altfel datele sosesc de două ori.
- **Containerele nu au grafice**: agentul nodului nu poate interoga kubelet. Cauza este scrisă pe pagina hostului.

## Pagina unui cluster

Sus este starea, într-o singură propoziție: „Funcționează, dar 2 servicii sunt incomplete”. Mai jos:

- **Ce nu pornește**: serviciul, cauza și câte containere lipsesc.
- **Rezumat**: serverele, numărul de containere necesare și pornite și încărcarea serverelor pe o singură axă de timp. Alături sunt evenimentele clusterului din ultimele 30 de zile.
- **Servere**: rol, stare, încărcare. Un server aflat în mentenanță este marcat.
- **Servicii**: câte containere rulează din cele necesare. Apare aici și un serviciu fără niciun container.
- **Volume**: ce volume le trebuie serviciilor și unde rulează aceste servicii.

| Cauză | Ce verificați |
| --- | --- |
| Niciun server potrivit | Dacă ajung memoria și nucleele, dacă nu sunt prea stricte condițiile de plasare |
| Imaginea nu poate fi descărcată | Numele și tagul imaginii, accesul serverelor la registry |
| Cade la pornire | Ultimele linii din logul serviciului, codul de ieșire |
| Healthcheckul eșuează | Healthcheckul însuși și timpul de care are nevoie programul pentru a porni |
| Nu pornește | Volumele, porturile și rețelele din descrierea serviciului |

Pe pagina unui serviciu apare în plus „pornite: 2 din 3 necesare”, iar pe pagina unui host, rolul lui în cluster. Listele de hosturi și de servicii pot fi filtrate după cluster.

## Alerte

Regulile există de la început, câte una pentru fiecare fel de problemă. Mesajul conține cauza, codul de ieșire și ultima linie scrisă de program:

- **Niciun server pentru un serviciu**, timp de peste două minute.
- **Un container cade mereu**: trei căderi în 10 minute.
- **Un serviciu este incomplet**, timp de peste cinci minute. O actualizare obișnuită durează mai puțin.
- **O imagine nu poate fi descărcată**, timp de peste două minute.
- **O actualizare s-a blocat**: versiunea nouă nu pornește de peste cinci minute, iar cea veche funcționează.
- **Un volum se umple**: este ocupat peste 90%, timp de peste cinci minute. Un volum de pe discul unui nod nu se pune la socoteală, despre el anunță regula pentru discuri.
- **Un job a eșuat**: ultima rulare s-a încheiat cu eroare.
- **Un server din cluster nu răspunde**, timp de peste două minute. Dacă nu răspunde nici agentul lui, primiți o singură alertă, despre host.

O problemă înseamnă o singură alertă: dacă un pod repornește des sau nu trece healthcheckul, nu mai primiți separat și alerta că serviciul este incomplet.

Un server pe care l-ați scos din cluster și l-ați oprit nu este un incident: dispare din lista de hosturi fără alertă. Porniți-l din nou și revine singur, cu tot istoricul.

În regulile și graficele proprii puteți folosi metricile `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` și `cluster_node_ready`, cu etichetele `cluster`, `namespace` și `service`.

## Kazami AI

Întrebați în cuvinte obișnuite: „de ce nu pornește api în producție?”. Asistentul vede starea clusterului, cauzele, volumele, joburile și evenimentele, în limita drepturilor dvs.

## Redenumire și eliminare

Primul cluster se numește `swarm` sau `kubernetes`. Îl puteți redenumi din meniul paginii lui: metricile și alertele continuă sub noul nume.

Puteți elimina un cluster care nu a mai trimis date de o vreme. Hosturile, serviciile și metricile rămân.
