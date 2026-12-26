---
title: Verificări și pagina de status
description: Cum urmăriți dacă site-urile și porturile răspund și cum le arătați clienților acest lucru.
---

## Ce fac verificările

O verificare interoghează o adresă la fiecare jumătate de minut și observă când nu mai răspunde. Secțiunea **Verificări** arată toate adresele deodată: starea, ultimele 30 de zile, timpul de răspuns și cât mai este valabil certificatul.

| Tip | Ce verifică | Exemplu de adresă |
| --- | --- | --- |
| **Site** | Pagina răspunde cu un cod bun și conține textul necesar | `https://shop.example.com` |
| **Port** | Se poate face o conexiune la port | `mail.example.com:993` |
| **Ping** | Adresa răspunde la ping | `10.0.0.1` |
| **DNS** | Există o înregistrare cu valoarea necesară | `shop.example.com` |

![Secțiunea „Verificări”](checks.jpg)

## Adăugarea unei verificări

1. Apăsați **Verificări → Adaugă verificare**, alegeți tipul și introduceți adresa.
2. Apăsați **Testează**: hubul interoghează adresa imediat și arată rezultatul.
3. Apăsați **Adaugă**. Restul poate rămâne așa cum este.

Pentru un site, codurile de la 200 la 399 sunt bune. Alte coduri și un text care trebuie să fie pe pagină se setează în **Mai multe**. Conexiunea la un port poate fi criptată, iar atunci Kazami îi urmărește și certificatul.

O singură nereușită nu înseamnă încă nimic: adresa este interogată din nou după două secunde și numai al doilea eșec la rând se consideră întrerupere.

> **Sfat.** Verificările sunt adăugate de administratorii proiectului și ai organizației. Le văd toți cei care pot vedea hosturile proiectului.

## Cine verifică

- **Hubul** vede ce văd vizitatorii, dacă rulează pe alt server.
- **Un host** înseamnă agentul de pe serverul dvs. El vede adresele din rețeaua lui: un panou de administrare, o bază de date, un router. Nu trebuie să le deschideți spre exterior.

Agentul verifică adrese din internet, de pe propriul server și din rețelele la care este conectat serverul. Alte rețele private le permite proprietarul serverului cu variabila `KAZAMI_CHECKS_ALLOW`, de exemplu `10.0.5.0/24,10.0.7.3`. Valoarea `off` interzice complet verificările de pe acest server. Pe serverul hubului adăugați această linie în `/opt/kazami/.env` și rulați acolo `docker compose up -d`.

Când agentul nu mai răspunde, verificarea arată **fără date**, nu o întrerupere: poate că site-ul funcționează. Pentru hostul care nu răspunde există o alertă separată.

## Pagina unei verificări

- **Disponibilitatea și timpul de răspuns** pentru perioada aleasă. Linia întreruptă arată aceeași oră de ieri.
- **Din ce se compune** răspunsul unui site: DNS, conexiune, TLS, așteptare și descărcare. Se vede ce este lent: rețeaua sau chiar programul.
- **Disponibilitate pe zile**, pentru 90 de zile. Procentul se calculează din verificările efectuate. Zilele în pauză și cele fără date nu se numără.
- **Când nu a răspuns**: cauza, începutul și durata fiecărei întreruperi.

Apăsați **Pune în pauză** cât timp faceți lucrări: verificarea nu va strica statistica și nu va trimite alerte.

## Alerte

Fiecare organizație are deja două reguli: **Adresa nu răspunde** și **Certificatul expiră în curând**. Prima anunță o întrerupere în cel mult un minut. A doua avertizează cu două săptămâni înainte, iar la un certificat cu durată scurtă, când a mai rămas un sfert din ea. Le puteți modifica la fel ca pe [celelalte reguli](alerts).

Valorile verificărilor sunt metrici obișnuite, așa că le puteți adăuga într-un dashboard:

| Metrică | Ce înseamnă |
| --- | --- |
| `probe_success` | 1 – adresa răspunde, 0 – nu răspunde |
| `probe_duration_seconds` | În cât timp a răspuns |
| `probe_http_duration_seconds` | Același lucru pe etape, eticheta `phase` |
| `probe_http_status_code` | Codul de răspuns |
| `probe_ssl_earliest_cert_expiry` | Când expiră certificatul |

Fiecare are etichetele `check` (numele), `target` (adresa), `kind`, `from` (cine verifică) și `project`.

## Pagina de status

Este o pagină deschisă pentru clienți și colegi: nu au nevoie de autentificare în Kazami. O creați în **Verificări → Pagini de status**: alegeți verificările și le dați nume clare.

Pagina arată ce funcționează acum, disponibilitatea pe zile și întreruperile din ultimele 30 de zile. **Nu** arată adresele, cauzele întreruperilor, proiectele sau hosturile. Se actualizează singură o dată pe minut.

Adresa paginii este `/status/` urmat de numele stabilit de dvs. O pagină ascunsă nu se deschide nici măcar cu linkul ei. Aceste pagini sunt create de administratorii organizației.

> **Important.** Pagina este servită chiar de hub. Când hubul nu funcționează, nu se deschide nici pagina, așa că țineți hubul separat de ceea ce urmărește.

## Dezactivarea completă a verificărilor

Dacă nu aveți nevoie de verificări, proprietarul hubului le dezactivează în **Setări → Date și backupuri → Funcții**, pentru toate organizațiile deodată. Atunci:

- hubul și agenții nu mai interoghează adresele;
- secțiunea **Verificări**, regulile predefinite și rezultatele din căutare dispar;
- alertele deschise ale verificărilor se închid fără mesaj de rezolvare: nimeni nu știe dacă adresa răspunde;
- pagina de status anunță că este dezactivată.

Setările verificărilor și ale paginilor, precum și istoricul, rămân. După reactivare, graficele au un gol pentru acea perioadă.

## Dacă o verificare nu funcționează

| Ce scrie | Ce este de făcut |
| --- | --- |
| **Această adresă nu poate fi verificată** | Adresa este într-o rețea privată la care serverul nu este conectat. Permiteți-o în `KAZAMI_CHECKS_ALLOW` |
| **Sistemul nu permite ping** | Rulați pe server `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Agentul trebuie actualizat** | Verificările au nevoie de un agent în versiune nouă, vedeți [actualizarea](install) |
| **Certificatul este semnat de o autoritate necunoscută** | Pentru un certificat propriu activați **Nu verifica cine a semnat certificatul** |
