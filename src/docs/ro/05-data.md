---
title: Metrici, loguri, trace-uri și dashboarduri
description: Unde găsiți datele, cum filtrați logurile, cum analizați o cerere lentă și cum vă construiți un dashboard.
---

## Metrici

Tabul **Metrici** din **Dashboarduri** este un explorator pentru toate metricile pe care le primește hubul. Interogările se scriu în PromQL, limbajul de interogare din Prometheus. Editorul sugerează nume de metrici și de etichete pe măsură ce scrieți.

Nu știți PromQL? Începeți cu catalogul de metrici din stânga: alegeți o metrică și Kazami scrie interogarea pentru dvs. O puteți modifica tot fără PromQL: butonul **Constructor** din linia interogării deschide câmpurile Metrică, Condiții, Funcție și Combină. Câmpurile și textul sunt legate: când se schimbă unul, se schimbă și celălalt. O interogare prea complexă pentru constructor rămâne text.

## Loguri

**Loguri** adună linii de log de pe hosturi, din containere și de la surse OTLP.

![Căutare în loguri](logs.jpg)

- **Niveluri**: Erori, Avertismente, Info, Debug. De obicei se începe cu erorile.
- **Filtrele** din stânga: hosturi, containere și surse. Numărul de lângă fiecare arată câte linii corespund.
- **Histograma** de sus arată când au fost cele mai multe linii. Selectați un interval pentru a restrânge căutarea la acel timp.
- Apăsați pe o linie și în dreapta se deschid câmpurile ei și liniile din jur.

### Cum căutați

Căutarea merge după cuvinte întregi. O linie trebuie să conțină toate cuvintele din interogare.

| Interogare | Ce găsește |
| --- | --- |
| `timeout db` | Liniile cu ambele cuvinte |
| `"connection reset"` | Expresia exactă |
| `time*` | Cuvintele care încep cu time |
| `*eout` | O parte de cuvânt, oriunde. Este mai lent, așa că alegeți o perioadă mai scurtă |
| `-healthcheck` | Liniile fără acest cuvânt |
| `host:db-01,db-02 level:error` | Filtre: `host`, `level`, `project`, `type`, `name`. Cu minus în față, filtrul exclude |
| `trace_id:4bf92f…` | Toate liniile unei cereri |
| `status:>=500 took:>1.5s` | Liniile în care un câmp este mai mare sau mai mic: `>`, `>=`, `<`, `<=`. Sunt înțelese `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Câmpul are exact această valoare. `path:*` înseamnă că există câmpul |
| `/time.?out/` | O expresie regulată, tot lent |

La cuvintele scrise obișnuit nu contează literele mari și mici: `timeout`, `Timeout` și `TIMEOUT` sunt același lucru. Un cuvânt ca `PaymentError` se scrie exact cum apare în log.

### Cum numărați liniile

Comutatorul **Numărare** de lângă căutare arată numere în loc de linii: câte sunt, cine are cele mai multe și cum s-au schimbat. Alegeți ce se **arată**, după ce câmp se **împarte** și **perioada**. Același lucru se poate scrie în câmpul de căutare, după `|`, urmat de Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Pas | Ce face |
| --- | --- |
| `count` | Numărul de linii. `count(câmp)` ia numai liniile care au câmpul |
| `uniq(câmp)` | Numărul de valori diferite |
| `sum`, `avg`, `min`, `max` | Suma, media, minimul și maximul numerelor dintr-un câmp |
| `p50` … `p99` | Percentile: `p95(duration)` este valoarea pe care nu o depășesc 95% din linii |
| `by câmp, câmp` | Împarte după câmpuri, cel mult patru deodată |
| `every 5m` | Arată evoluția în timp: `30s`, `5m`, `1h`, `1d` sau `auto` |
| `top 10 câmp` | Cele mai frecvente zece valori |
| `sort by count asc`, `limit 20` | Ordinea și numărul de rânduri din rezultat |

Rezultatul este un număr, bare, un tabel sau linii în timp. Apăsați pe un rând sau pe o bară pentru a deschide chiar logurile cu această condiție.

O numărare pe toate logurile dintr-o perioadă lungă durează până la o jumătate de minut. Un filtru după container, host sau nivel o face de câteva ori mai rapidă.

### Ce faceți cu o numărare

Butonul **Salvează** de lângă căutare transformă o interogare în ceva care lucrează fără dvs.:

- **Interogare**: se deschide din lista **Salvate**, împreună cu filtrele ei. O vedeți numai dvs., membrii unui proiect sau toată organizația.
- **Widget în dashboard**: aceeași numărare, lângă graficele dvs. Se calculează pentru perioada dashboardului.
- **Alertă**: vă anunță când numărul trece de un prag, de exemplu „p95 depășește 2 secunde”, „peste 100 de erori în 5 minute”.
- **Metrică**: hubul numără liniile noi pe măsură ce sosesc și păstrează numerele ca metrică obișnuită a proiectului.

O metrică trăiește mai mult decât logurile, iar graficul ei se deschide imediat chiar și pentru o lună. Numărul de linii și suma devin un contor: creșterea lui o arată `increase(log_errors_total[5m])`. Celelalte funcții dau câte o valoare pe minut. Metrica începe din momentul creării, liniile vechi nu intră în ea. Un proiect poate avea cel mult 20 de astfel de metrici, fiecare cu cel mult 1000 de serii: nu împărțiți după câmpuri ca `request_id`. Pentru a crea metrici este nevoie de dreptul de a modifica metricile și logurile.

Pictograma de descărcare de deasupra rezultatului îl salvează ca CSV sau JSON.

### Câmpurile din linii

Kazami citește singur câmpurile din JSON și din perechile `cheie=valoare`. După ele puteți căuta și număra imediat, inclusiv în liniile vechi. Toate câmpurile apar în detaliile liniei: pictograma pâlnie păstrează liniile cu aceeași valoare, iar semnul sumă numără liniile după acel câmp.

Dacă linia este text simplu, explicați o singură dată ce se află unde:

1. Deschideți linia și apăsați **Câmpuri din linie**.
2. Faceți clic pe un cuvânt sau selectați cu mouse-ul o parte a liniei și dați-i un nume: `ip`, `path`, `status`.
3. Verificați tabelul de mai jos: arată ce se va găsi în liniile din apropiere. Salvați.

Rezultă un model, de exemplu `<ip> - "<method> <path>" <status>`. El se aplică tuturor liniilor acestui container, fișier sau serviciu din proiect. Pentru liniile obișnuite din nginx, Postgres și MySQL există un model predefinit, pe care Kazami îl propune în aceeași fereastră. Pentru a crea modele este nevoie de dreptul de a modifica metricile și logurile.

### Ce loguri se colectează

Agentul trimite logurile containerelor și jurnalul de sistem al serverului din momentul în care s-a conectat. Oricare dintre ele poate fi dezactivat pe pagina hostului: **Loguri → Configurează**. Tot acolo se aleg și [fișierele cu loguri](hosts#loguri-din-fișiere). Eticheta `kazami.logs=false` exclude un anumit container.

Programele fără agent trimit loguri prin OTLP, cu o cheie din **Surse**.

Când hubul are mai puțin de 1 GB liber pe disc, nu mai primește loguri și trace-uri, dar scrie în continuare metrici. Agenții păstrează liniile la ei și le trimit când apare spațiu.

> **Sfat.** Erorile din loguri din ultima oră se văd direct în Sumar. Apăsați pe contor și această secțiune se deschide cu filtrul potrivit.

## Trace-uri

Un **trace** este drumul unei cereri prin programele dvs. Este format din pași numiți **spanuri**: primirea cererii, interogarea bazei de date, apelul către alt serviciu. Din trace se vede ce pas a fost lent sau a eșuat.

Trace-urile vin de la programe cu OpenTelemetry; cum se conectează găsiți în [Surse de date](sources#trace-uri). Dacă trace-urile sunt dezactivate pe hub, secțiunea nu apare în meniu.

### Cum găsiți o cerere

Harta de sus arată cererile în timp: cu cât un pătrat este mai sus, cu atât cererile au durat mai mult; cu cât este mai închis, cu atât sunt mai multe; cele roșii au erori. Trageți cu mouse-ul peste hartă și lista se restrânge la acel timp și la acea durată.

- **Cereri** înseamnă numai începutul lucrului în fiecare program. **Toate spanurile** adaugă și pașii din interior: interogări către baza de date, apeluri către alte servicii.
- **Cele mai lente** pune primele cererile cu durata cea mai mare.
- **Operații** este un rezumat: de câte ori a rulat fiecare, ponderea erorilor și timpul de răspuns.

| Căutare | Ce găsește |
| --- | --- |
| `orders` | Operațiile care au acest cuvânt în nume |
| `http.route:/cart` | Valoarea unui atribut. `*` la sfârșit înseamnă orice continuare, `db.query.text:*` înseamnă că atributul există |
| `duration:>500ms` | Spanurile mai lungi de o jumătate de secundă |
| `http.response.status_code:>=500` | Răspunsurile cu codul 500 sau mai mare |
| `status:error -service:auth` | Cu eroare, dar nu în serviciul auth |

### Cum citiți un trace

Fiecare rând este un pas, iar bara lui arată când a început și cât a durat. Pașii din interiorul altui pas sunt deplasați spre dreapta, culoarea reprezintă serviciul. Bara **Timp propriu** arată pe ce s-a dus timpul: așteptarea altor servicii nu intră în ea.

Apăsați pe un pas pentru a-i vedea eroarea, textul interogării către baza de date și toate atributele. Butonul **Mergi la eroare** duce la primul pas eșuat. Trageți cu mouse-ul peste scala de sus pentru a mări o parte a cererii.

Dacă cererea a trecut printr-un proiect la care nu aveți acces, pașii de acolo nu se văd, iar în locul lor apare un marcaj.

### De la trace la loguri și înapoi

Sub pași se află liniile de log ale acestei cereri, dacă programul scrie în ele `trace_id`. OpenTelemetry face asta singur când și logurile trec prin el. În secțiunea **Loguri**, o astfel de linie are butonul **Trace**.

Pe pagina unui serviciu, selectați cu mouse-ul o parte a unui grafic și apăsați **Trace-uri** pentru a deschide cererile din acel interval.

## Dashboarduri

Un dashboard este pagina dvs. cu grafice pentru un scop anume: „Postgres pe db-01”, „Vânzări în producție”.

1. **Dashboarduri → Dashboard nou**, apoi alegeți numele și tagurile.
2. **Adaugă widget**: grafic, valoare, cadran, tabel, top, loguri sau text.
3. Alegeți pentru widget o metrică predefinită, scrieți PromQL sau numărați linii de log. Etichetele și unitățile se completează singure.

Steaua adaugă dashboardul la **Favorite**, iar el apare în meniul din stânga.

### Dashboarduri predefinite

Fiecare organizație are deja trei dashboarduri construite pe datele agentului: **Toate hosturile**, **Host** și **Containere**. Le puteți modifica sau șterge, iar cele șterse nu reapar. În asistentul de configurare și la crearea unei organizații puteți renunța la ele.

### Secțiuni

Widgetul **Titlu** este numele unei secțiuni pe toată lățimea, sub care stau celelalte widgeturi. Este util când widgeturile sunt multe.

### Alegerea hostului deasupra dashboardului

În **Proprietăți și variabile** adăugați o variabilă, de exemplu **Host**. Deasupra dashboardului apare o listă, iar interogările widgeturilor o folosesc ca `host=~"$host"`, numărările din loguri ca `host:$host`. Valoarea aleasă ajunge în adresa paginii, așa că puteți trimite linkul unui coleg.

Se poate alege și după orice altă etichetă. Luați **Valorile unei etichete**, introduceți eticheta, de exemplu `instance`, și metrica în care se caută: `node_uname_info`. Condițiile metricii pot folosi variabilele de deasupra: `node_uname_info{job="$job"}` oferă numai mașinile din `job`-ul ales.

Alte două variabile există întotdeauna: `$window` este intervalul potrivit pentru `rate`, iar `$range` este toată perioada de pe ecran.

### Cine vede un dashboard

Un dashboard fără proiect este vizibil pentru toți cei care pot vedea dashboarduri în organizație. Dacă alegeți un **Proiect**, îl văd numai cei cu acces la acel proiect. Datele din widgeturi sunt întotdeauna limitate de drepturile celui care se uită, așa că două persoane pot vedea hosturi diferite pe același dashboard.

### Mutarea unui dashboard pe alt hub

**Descarcă fișierul** din meniul dashboardului îl salvează ca JSON, iar **Descarcă toate** din listă salvează toate dashboardurile pe care le vedeți. Fișierul nu conține autori sau date, ci numai felul în care este construit dashboardul.

**Importă** din lista de dashboarduri primește un astfel de fișier. Îl puteți și trage pe pagină sau îi puteți lipi conținutul. Înainte de salvare vedeți cum arată dashboardul cu datele dvs. și ce lipsește aici:

- **Un proiect, un host, un container, un serviciu sau o sursă de loguri.** Alegeți unul de-al dvs., afișați-le pe toate sau lăsați numele din fișier: widgetul începe să funcționeze când apare un astfel de host.
- **O metrică fără date.** Widgetul rămâne și o arată imediat ce sosesc date.
- **Un tip de widget sau un câmp pe care această versiune nu îl cunoaște.** Fișierul este refuzat și vedeți de ce. De obicei ajută actualizarea hubului.

Dacă există deja un dashboard cu acest nume, îl puteți înlocui. Proiectul și favoritele rămân aceleași, iar jurnalul de audit arată ce s-a schimbat.

### Mutarea unui dashboard din Grafana

**Importă** recunoaște singur un fișier Grafana, atât în formatul vechi, cât și în cel nou. Exportați dashboardul din Grafana ca JSON sau luați un fișier de pe grafana.com. Hubul însuși nu se conectează niciodată la grafana.com.

Înainte de salvare vedeți ce s-a întâmplat cu fiecare panou: a fost importat complet, parțial sau omis, și de ce.

| În Grafana | În Kazami |
| --- | --- |
| Time series, Graph | Grafic |
| Stat, Gauge, Bar gauge, Pie chart, Table | Valoare, cadran, bare, inel, tabel |
| State timeline, Status history | Grilă de stări |
| Text | Text fără HTML |
| Rânduri (rows) și taburi | Titluri |
| Variabile din `label_values` și `query_result` | Variabile **Valorile unei etichete** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` și `$range` |

- **Nu se importă:** panourile cu Loki, SQL și alte surse, heatmapurile, pluginurile, transformările, panourile repetate, adnotările și alertele.
- **În lista de deasupra dashboardului** se alege o singură valoare sau toate, nu mai multe.
- **Mai mult de 60 de widgeturi** nu încap pe un dashboard, așa că unul mare este împărțit în mai multe, după propriile lui secțiuni.
- **Metrici.** Un dashboard arată ce există în Kazami. De exemplu, un dashboard pentru `node_exporter` are nevoie de metricile `node_*`, iar agentul Kazami scrie `host_*`. Înainte de salvare vedeți ce metrici lipsesc și cine le scrie. Le puteți conecta în **Setări → Surse de date**.

### Dashboarduri păstrate în Git

Același lucru îl poate face API-ul. Creați în **Setări → Tokenuri API** un token cu dreptul de a modifica dashboarduri.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Descărcare
curl -s -H "$AUTH" $API/export > dashboards.json

# Ce s-ar întâmpla: nu se salvează nimic
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Înlocuirea celor existente și adăugarea celorlalte
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

În răspunsul la importul de probă, `missing` este ce lipsește aici, iar `known` este lista din care puteți alege. Înlocuirile se scriu în `names`: `{"host": {"db-01": "pg-1"}}` sau `"all"` pentru a afișa tot.

### Când doi oameni modifică același dashboard

Modificările se salvează imediat. Dacă un coleg a modificat dashboardul înaintea dvs., ultima dvs. modificare nu se scrie: Kazami afișează versiunea cea nouă și vă anunță. Faceți modificarea din nou, peste ea.

## Căutare în tot Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> pe Mac) găsește hosturi, servicii, containere, alerte, dashboarduri, surse, proiecte, oameni, secțiuni din setări și articole din documentație. Căutați după o parte a numelui, o adresă IP, imaginea unui container sau un tag. Rezultatele conțin numai lucruri la care aveți acces.
