---
title: Surse de date
description: Cum conectați OpenTelemetry, Prometheus și syslog fără agent.
---

Agentul nu este singura cale prin care ajung datele în Kazami. Orice trimite singur telemetrie este o **sursă**. Sursele se află în **Setări → Surse de date**.

![Sursele de date din setări](sources.jpg)

## Metode de conectare

| Metodă | Când o folosiți |
| --- | --- |
| **OTLP** | Un OpenTelemetry Collector sau un SDK din serviciul dvs. trimite hubului metrici, loguri și trace-uri. |
| **Citire Prometheus** | Hubul sau agentul de pe un host citește `/metrics` de la un program sau de la un exporter. |
| **remote_write** | Prometheus, VictoriaMetrics sau Grafana Alloy retrimit metrici către Kazami. |
| **Syslog** | Echipamentele de rețea și sistemele vechi trimit loguri prin UDP sau TCP. |

Apăsați **Conectează**: asistentul arată adresa hubului și un fragment de configurație gata de folosit.

## Citirea /metrics de către agent

Dacă un program rulează pe un server cu agent, alegeți în asistent **Citește → Agentul de pe un host**. Agentul vede containerele și adresele de pe serverul lui, așa că nu trebuie deschis niciun port. Cât timp hubul nu este disponibil, metricile așteaptă pe discul agentului și sosesc mai târziu.

- **Container**: îl alegeți din listă. Portul exporterelor cunoscute se completează singur.
- **Adresă**: pentru un program fără container, de exemplu `http://127.0.0.1:9100/metrics`.

După conectare, asistentul așteaptă prima citire, de obicei mai puțin de un minut. Dacă nu reușește, vedeți cauza și puteți corecta pe loc. Mai târziu, adresa și intervalul se modifică pe pagina sursei, în tabul **Conexiune**.

Dacă Kazami recunoaște un exporter într-un container, **Surse de date** vă propune să îl conectați. Fără acordul dvs. nu se citește nimic.

### Etichetele containerului

Citirea se poate cere direct din Compose. Sursa apare atunci singură, în proiectul hostului:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # poate lipsi
```

În Docker Swarm folosiți `labels` ale serviciului însuși, nu `deploy.labels`. Dacă ștergeți eticheta, citirea se oprește.

### Etichetele metricilor

Kazami adaugă `host`, `job` și `instance`, iar pentru containere și `container` și `service`. Eticheta `service` este numele serviciului. O au și încărcarea containerelor, logurile și datele OTLP, așa că este comodă pentru grafice și reguli. Dacă programul trimite el însuși o etichetă cu un astfel de nume, ea devine `exported_host`, `exported_service` și așa mai departe.

Metrica `up` este 1 dacă citirea a reușit și 0 dacă nu. Pe ea o urmărește regula predefinită **Programul nu oferă metrici**. În organizațiile create mai demult, adăugați-o din șablon când creați o regulă.

### Ce nu are voie agentul

- Agentul citește numai propriul server și containerele de pe el. Alte adrese le permite variabila `KAZAMI_SCRAPE_ALLOW`, setată chiar pe server; din Kazami nu poate fi schimbată.
- Adresele de metadate din cloud (`169.254.169.254`) sunt întotdeauna închise, iar agentul nu urmează redirecționările.
- Un răspuns are cel mult 5 MB și 20.000 de serii, un host are cel mult 200 de surse.
- La hub ajung numai metrici. Dacă răspunsul nu seamănă cu niște metrici, textul lui nu ajunge nicăieri.

## Trace-uri

Trace-urile ajung în același loc ca metricile și logurile trimise prin OTLP, nu există o adresă separată. Un program deja conectat cu un SDK cel mai probabil le trimite: verificați să nu aibă în mediu `OTEL_TRACES_EXPORTER=none`. În Collector adăugați linia `traces` în `pipelines`; în configurația din asistent există deja.

Hubul calculează din trace-uri cererile, erorile și timpul de răspuns al fiecărui serviciu. De aceea, graficele de pe pagina lui apar chiar dacă programul nu trimite metrici HTTP.

### Dacă cererile sunt foarte multe

Hubul păstrează tot ce primește. Ca să nu umpleți discul cu cereri reușite, toate la fel, păstrați în Collector numai ce este util. Exemplul de mai jos lasă toate erorile, toate cererile mai lungi de o secundă și una din zece dintre celelalte:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # tot ce are o eroare
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # mai lungi de o secundă
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # una din zece dintre celelalte
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Este nevoie de `otelcol-contrib`. Graficele cererilor se calculează atunci din ce a sosit. Ca să se numere tot, adăugați în Collector `spanmetrics`: hubul va lua valorile lui în locul celor proprii.

Limita este de 20.000 de spanuri pe secundă pentru un proiect. Ce depășește este respins de hub, iar programul este anunțat.

## Ce se consideră o sursă

- **OTLP**: fiecare serviciu (`service.name`). Dacă zece servicii trimit date printr-un singur collector, vedeți zece surse și le puteți atribui unor proiecte diferite.
- **remote_write**: un Prometheus sau un Alloy. Dacă mai multe folosesc aceeași cheie, adăugați în `external_labels` eticheta `cluster`, ca să le deosebiți.
- **Citire Prometheus**: o adresă `/metrics` sau un container. Mai multe containere ale unui serviciu pe același host sunt o singură sursă.
- **Syslog**: adresa sau rețeaua expeditorului.

## Surse necunoscute

Dacă sosesc date de la o sursă care nu este atribuită unui proiect, ea ajunge la **Necunoscute**. Datele se salvează, dar alertele proiectelor nu se declanșează pentru ele.

Atribuiți sursa unui proiect din listă sau de pe pagina ei. Numărul surselor necunoscute apare în meniul din stânga, lângă **Setări**.

> **Important.** În proiect ajung numai datele noi. Ce a sosit înainte rămâne la nivelul organizației.

## Pauză, respingere și filtre

- **Pune în pauză**: hubul nu salvează o vreme datele sursei.
- **Respinge**: sursa dispare din listă, iar datele ei nu se mai primesc. O puteți readuce din partea de jos a listei de surse.
- **Filtre**, pe pagina sursei, elimină înainte de salvare ce nu vă trebuie: metrici după nume (`go_*`) sau o etichetă din toate metricile. Sunt utile când o etichetă îi aduce unei metrici mii de serii.

## Syslog

Syslog nu poate transmite o cheie, așa că hubul recunoaște expeditorul după adresa IP. Introduceți în asistent adrese sau rețele, de exemplu `10.0.4.12` sau `10.0.5.0/24`.

Liniile de la alte adrese devin surse necunoscute ale primei organizații de pe hub. Puteți dezactiva acest lucru în partea de jos a secțiunii **Surse**.

Hubul ascultă pe portul 514, prin UDP și TCP. Dacă rulează în Docker, publicați portul: `-p 514:514/udp -p 514:514/tcp`.

## Chei de ingestie

Fiecare agent și fiecare sursă trimite datele cu o cheie. Cheile se creează în tabul **Chei de ingestie** din **Surse** sau în asistentul de adăugare a unui host.

- O cheie poate aparține unui proiect: atunci tot ce se trimite cu ea ajunge direct în acel proiect.
- **Revocă** oprește cheia: sursele care o folosesc nu mai pot trimite date. Revocați o cheie dacă este posibil să fi ajuns la altcineva.

> **Sfat.** Cheia completă este afișată o singură dată, la creare. Salvați-o în secretele din CI sau într-un manager de parole.
