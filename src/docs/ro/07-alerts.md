---
title: Alerte și notificări
description: Cum funcționează regulile, ce faceți cu o alertă declanșată și unde ajung notificările.
---

## Cum funcționează alertele

O **regulă de alertă** este o condiție pentru o metrică sau pentru loguri, de exemplu „discul este ocupat peste 90% de mai mult de 5 minute” sau „în loguri a apărut `database connection failed`”. Hubul evaluează regulile în permanență.

| Stare | Ce înseamnă |
| --- | --- |
| **În așteptare** | Condiția este îndeplinită, dar încă nu durează de destul timp. Notificarea nu se trimite. |
| **Declanșată** | Condiția se menține, iar notificarea a fost trimisă. |
| **Preluată** | Cineva se ocupă de alertă. Ceilalți văd cine. |
| **Silențiată** | Notificările pentru această alertă sunt oprite temporar. |

Când condiția nu mai este îndeplinită, alerta se închide singură și primiți o notificare „Rezolvată”.

![Alerte](alerts.jpg)

## Ce faceți când se declanșează o alertă

1. Deschideți alerta și vedeți graficul metricii sau linia de log, hostul și istoricul declanșărilor.
2. Apăsați **Preia**, ca să știe colegii că cineva se ocupă deja.
3. Rezolvați problema. Dacă durează, apăsați **Silențiază** pentru o oră sau până dimineață, ca să nu vă deranjeze notificările.

> **Important.** Silențierea oprește numai notificările. În interfață, alerta rămâne declanșată până dispare problema.

## Reguli predefinite

Fiecare organizație pornește cu nouă reguli: un host nu răspunde, un disc este ocupat peste 90%, un disc sau o matrice RAID s-a defectat, un container rămâne fără memorie, un container repornește mereu, un healthcheck eșuează, un program nu oferă metrici, o [adresă](checks) nu răspunde, un certificat expiră în curând. Pe oricare o puteți modifica, dezactiva sau șterge. Cât timp nu există canale, alertele se văd numai în Kazami.

Într-o organizație creată cu o versiune anterioară poate lipsi regula pentru discuri. O puteți adăuga chiar dvs.: într-o regulă nouă alegeți șablonul **Starea discurilor**.

La sfârșitul listei sunt verificările hubului însuși: spațiul de pe discul lui, depozitele de date, canalele care nu livrează și regulile cu erori. Nu pot fi dezactivate, dar pot fi silențiate.

## Reguli

**Alerte → Reguli → Regulă nouă**. Alegeți o metrică și un prag sau scrieți o expresie PromQL. Apoi stabiliți:

- **Ale cui date se verifică**: ale întregii organizații sau ale unui singur proiect. Regulile unui proiect pot fi modificate și de administratorii lui;
- **Severitate**: Critic, Avertisment sau Info;
- **Timp de cel puțin**: cât trebuie să se mențină condiția până se declanșează alerta;
- **Textul notificării**: puteți folosi `{{host}}`, `{{value}}` și orice altă etichetă.

Editorul arată imediat dacă regula s-ar fi declanșat pe datele din ultimele ore.

## Alerte din loguri

Într-o regulă nouă alegeți **Ce se verifică → Cuvinte în loguri** și adăugați cuvinte sau expresii. Alerta se declanșează când în loguri apare o linie cu cel puțin una dintre ele. Literele mari și mici nu contează.

| Scrieți | Găsește |
| --- | --- |
| `connection reset` | Liniile cu această expresie |
| `5**` | 500, 502, 503 și alte numere de trei cifre care încep cu 5, dar nu 5432 și nici 512ms |
| `user * not found` | În locul asteriscului separat, orice cuvânt |

- **Cu excepția liniilor cu**: cuvintele din cauza cărora o linie nu se numără.
- **Câte linii și în cât timp**: de exemplu, 10 linii în 5 minute, dacă o singură eroare nu este încă o problemă.
- **Nivel, containere, servicii, hosturi**: unde se caută. Gol înseamnă peste tot.

Liniile fiecărui container și serviciu se numără separat și fiecare are alerta lui. Alerta se închide singură când, în intervalul ales, sunt mai puține linii decât pragul. Regula vede numai liniile noi, iar lângă ea vedeți ce s-ar fi găsit în ultimele ore.

Notificarea conține chiar linia și un link care deschide logurile în acel loc, cu liniile din jur.

> **Important.** Linia de log ajunge în canal așa cum este. Dacă în logurile dvs. pot apărea parole sau date personale, alegeți cu grijă cuvintele și canalele.

### Alertă pentru o numărare

Când contează un număr, nu cuvintele, alegeți **Ce se verifică → Numărare** și scrieți o interogare cu o singură funcție, ca în secțiunea **Loguri**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Hubul repetă numărarea la fiecare 30 de secunde pentru intervalul ales, de exemplu ultimele 5 minute, și o compară cu pragul. Cu `by`, fiecare grup are alerta lui. Valorile cu unități, ca `1.5s` și `2KB`, se compară în secunde și octeți: pentru „mai mult de 200 ms”, pragul este 0.2. Numerele fără unități, ca `duration_ms=200`, se compară așa cum sunt: pragul este 200. Linkul din notificare deschide aceeași numărare pentru același interval.

## Notificări

În tabul **Notificări** din **Alerte** stabiliți unde ajung alertele și cine le primește.

- **Canale**: Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, email, webhook, PagerDuty și incident.io. Fiecare are propria limbă a mesajelor. Butonul **Testează** trimite un mesaj de probă.
- **Rutele** hotărăsc ce alertă ajunge în ce canal: de exemplu, cele critice din Production merg în Telegram la cine este de gardă, restul într-un Slack comun. O alertă este verificată de sus în jos și merge pe prima rută care se potrivește. Dacă nu se potrivește niciuna, merge pe ruta **Implicită**.
- **Jurnal**: ce s-a trimis, unde și când, în ultimele 30 de zile.

> **Important.** Un canal nou nu primește nimic până când nu îl adăugați în cel puțin o rută.

Alertele asemănătoare vin într-un singur mesaj. Cât timp o alertă este declanșată și nu a preluat-o nimeni, ruta trimite reamintiri.

Dacă un canal nu răspunde, hubul încearcă din nou timp de 40 de minute. Un canal cu erori se vede în **Notificări** și devine el însuși o alertă.

### Telegram

1. Creați un bot cu @BotFather și copiați tokenul lui.
2. Adăugați botul într-un grup sau faceți-l administrator al unui canal.
3. În canalul de notificări introduceți tokenul și chatul: `@nume_canal` sau un număr ca `-1001234567890`.

### Alte aplicații de mesagerie

| Canal | De ce aveți nevoie |
| --- | --- |
| Slack, Discord, Mattermost | Adresa unui incoming webhook din setările canalului |
| Microsoft Teams | O adresă din Workflows: șablonul „Send webhook alerts to a channel” |
| Matrix | Adresa serverului, ID-ul unei camere ca `!abc:example.com` și tokenul unui bot. Invitați mai întâi botul în cameră |
| ntfy | Adresa serverului și un topic. Pe serverul public ntfy.sh, un topic poate fi citit de oricine îi știe numele, așa că alegeți unul lung |
| Gotify | Adresa serverului și un token de aplicație |
| Pushover | Cheia unui utilizator sau a unui grup și un token de aplicație |

În ntfy, Gotify și Pushover, alertele critice au prioritate ridicată.

### Webhook

Hubul trimite câte un `POST` cu JSON pentru fiecare alertă. Dacă este setat un secret, antetul `X-Kazami-Signature` conține `t=<timp>,v1=<semnătură>`: un HMAC-SHA256 al șirului `<timp>.<corp>`. La alertele din loguri, `alert.line` conține linia însăși, ora și sursa ei.

### Dacă hubul însuși cade

Toate alertele sunt trimise de hub, deci el nu poate anunța propria cădere. O face un agent de pe alt server, ajung unul sau doi.

Se configurează în asistentul **Hosturi → Adăugare host**: activați **Dacă hubul cade** și bifați canale deja configurate sau introduceți altă adresă. Cheile canalelor ajung în comandă, de aceea le poate da doar cine are dreptul să modifice canale, iar în jurnalul de modificări rămâne o înregistrare. E-mailul nu funcționează aici: agentul nu are server de e-mail. Dacă modificați ulterior un canal, creați din nou comanda.

Dacă agentul rulează deja, adăugați aceste variabile la comanda care îl pornește.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=ro \
```

| Variabilă | Ce înseamnă |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Tokenul unui bot și chatul, aceleași ca într-un canal Telegram |
| `KAZAMI_WATCH_WEBHOOK` | O adresă pentru un `POST` cu JSON, în aceeași formă în care îl trimite hubul. În locul Telegramului sau împreună cu el |
| `KAZAMI_WATCH_CHANNELS` | Canale ale hubului într-un singur cuvânt, pregătit de asistent |
| `KAZAMI_WATCH_AFTER` | Cât timp trebuie să tacă hubul, implicit `3m` |
| `KAZAMI_WATCH_LANG` | Limba mesajelor, de exemplu `ro`; implicit `en` |

Verificați că mesajele ajung:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Agentul întreabă hubul la fiecare 20 de secunde și scrie o dată când acesta amuțește și o dată când revine. Doi agenți trimit două mesaje, dar dacă unul își pierde propria conexiune, celălalt vede în continuare hubul. Ce setați manual pe server rămâne acolo, hubul nu știe de asta.

> **Important.** Un agent de pe același server cu hubul cade odată cu el. În Kubernetes nu funcționează: folosiți un agent de pe un server din afara clusterului.

## Mesaje pentru dvs.

**Profil → Notificările mele**: emailuri, mesaje în Telegram și notificări pe ecran pe care le primiți numai dvs. Implicit sunt dezactivate.

- Pentru Telegram apăsați **Leagă**, deschideți botul și apăsați Start. Organizația trebuie să aibă un canal Telegram activ.
- **În acest browser**: notificări pe ecran, chiar și când Kazami este închis. Se activează separat pe fiecare dispozitiv.
- **Numai proiectele mele**: fără alerte din proiectele din a căror echipă nu faceți parte.
- **Ore de liniște**: până la sfârșitul lor sosesc numai alertele critice, celelalte așteaptă.

### Pe telefon

Deschideți Kazami pe telefon și activați **Profil → Notificările mele → În acest browser**. Butonul **Testează** trimite un mesaj de probă. Pe iPhone sau iPad apăsați mai întâi **Partajați → Adăugați la ecranul principal** și deschideți Kazami de acolo: altfel, iOS nu permite notificările. Este nevoie de iOS 16.4 sau mai nou.

O atingere pe notificare deschide alerta. Când vă deconectați de la Kazami pe un dispozitiv, se opresc și notificările de pe el.

> **Important.** Hubul are nevoie de HTTPS cu un certificat obișnuit: cu `--tls-self-signed`, browserele nu activează notificările. Ele sunt livrate de serviciile Google, Apple și Mozilla, așa că hubul are nevoie de acces la internet. Textul este criptat și poate fi citit numai de dispozitivul dvs.
