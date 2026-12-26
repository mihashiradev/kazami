---
title: Setări și acces
description: Utilizatori, roluri, autentificare SSO, email, retenția datelor, backupuri și jurnalul modificărilor.
---

Setările organizației sunt disponibile pentru administratori și proprietar: **Setări**, în partea de jos a meniului din stânga.

![Setări → General](settings.jpg)

## General

- **Organizație**: numele, adresa publică a hubului, emailul de contact.
- **Limbă**: limba interfeței. Este o setare personală, valabilă în acest browser.
- **Ora**: fusul orar, prima zi a săptămânii, formatul orei.
- **Sumar**: ce aspect al paginii principale vedeți.
- **Servicii și containere**: care dintre cele două liste apare în meniul întregii organizații, vedeți [Hosturi, servicii și containere](hosts).
- **Server de email**: prin el se trimit invitațiile, resetările de parolă și notificările. Salvați setările și apăsați **Trimite un email de test**. Dacă schimbați adresa serverului, parola trebuie introdusă din nou.
- **Hub**: versiunea și adresele pentru agenți și programe. Proprietarii hubului mai văd cât spațiu ocupă datele și cât este liber pe disc, află despre versiuni noi și schimbă nivelul de detaliu al logului. Cum se face actualizarea găsiți în [Instalarea și actualizarea hubului](install).

## Utilizatori și roluri

**Utilizatori → Invită**: introduceți adresele de email și un rol. Invitația sosește pe email.

Rolurile din organizație:

| Rol | Ce poate face |
| --- | --- |
| **Proprietar** | Acces complet, inclusiv ștergerea organizației. |
| **Administrator** | Tot, în afară de proprietatea asupra organizației. |
| **Inginer** | Hosturi, dashboarduri, reguli, răspuns la alerte. Nu poate controla containerele. |
| **Observator** | Poate doar să vadă graficele, logurile și alertele. |

În **Roluri și permisiuni** puteți crea un rol personalizat și alege pentru fiecare domeniu **Fără acces**, **Vizualizare** sau **Modificare**.

## Autentificare SSO

**Autentificare SSO** conectează Keycloak, Okta, Google Workspace, Azure AD și alți furnizori prin OIDC sau SAML. După configurare apăsați **Testează**: Kazami încearcă o autentificare cu un utilizator de test.

> **Important.** Autentificarea cu parolă poate fi dezactivată în **Securitate**, dar numai după un test SSO reușit: altfel nu se va mai putea autentifica nimeni.

## Securitate

Lungimea parolei, al doilea factor obligatoriu, durata sesiunii și accesul după IP. Tot aici stabiliți cât timp se păstrează jurnalul modificărilor.

## Jurnalul modificărilor

Pagina **Jurnal de audit** arată cine și ce a modificat în organizație, precum și autentificările, inclusiv cele refuzate. Înregistrările se pot filtra după persoană, temă și perioadă. La modificările de setări se văd valoarea veche și cea nouă. **Descarcă CSV** exportă ce ați filtrat.

## Date

- **Retenție**: câte zile se păstrează metricile, logurile și trace-urile. Un proiect poate avea propria perioadă de retenție pentru metrici și loguri.
- **Funcții**: ce este activat pe întregul hub, pentru toate organizațiile lui. Alegerea se face prima dată în asistentul de configurare și se schimbă aici. Blocul este văzut de proprietarii primei organizații create.
  - **[Trace-uri](data#trace-uri)**. Când sunt dezactivate, secțiunea dispare din meniu, iar hubul refuză trace-urile de la programe. Trace-urile deja salvate rămân până la sfârșitul perioadei lor, iar **Șterge acum** le șterge imediat.
  - **[Verificări de uptime](checks)**. Când sunt dezactivate, nimeni nu mai interoghează adresele, iar secțiunea, regulile predefinite și paginile de status sunt și ele dezactivate. Setările și istoricul rămân.
  - **[Clustere](clusters)**. Arată Docker Swarm și Kubernetes în ansamblu. Dacă le dezactivați, secțiunea și regulile predefinite dispar, iar hosturile și serviciile rămân, ca unele obișnuite.
- **Agregă metricile vechi**: punctele mai vechi decât perioada aleasă sunt înlocuite cu medii pe 5 minute sau pe o oră. Graficele pe luni se încarcă mai repede și ocupă de câteva ori mai puțin spațiu. Maximele se păstrează separat, așa că `max_over_time` arată în continuare vârfurile scurte.

În organizațiile noi agregarea este activată, după 7 zile, cu pas de 5 minute. În organizațiile care existau înainte de actualizare trebuie să o activați dvs.

> **Important.** După agregare, punctele inițiale nu mai pot fi recuperate. De aceea hubul vă cere să confirmați activarea și alegerea unei perioade mai scurte.

## Backupuri

Un backup este o copie a întregului hub: setările, metricile și logurile tuturor organizațiilor. De el se ocupă proprietarii primei organizații create.

1. Completați **Stocare pentru backupuri**: Amazon S3, Cloudflare R2 sau orice stocare compatibilă S3 (MinIO, Backblaze B2, Wasabi și altele).
2. Apăsați **Testează conexiunea**. Hubul verifică pe rând adresa, cheile, bucketul, scrierea, citirea și ștergerea. Apoi apăsați **Salvează**.
3. Activați **Creează backupuri**, alegeți ora și câte copii se păstrează.

Hubul trimite numai ce nu se află încă în stocare, așa că al doilea backup și următoarele se fac repede. Totuși, fiecare copie este completă: pentru restaurare nu aveți nevoie de celelalte. Dacă spațiul este puțin, alegeți o copie fără loguri sau numai cu setările. Trace-urile nu intră în backup până nu activați **Copiază trace-urile**: sunt mari și se învechesc repede.

Un backup eșuat este reluat după 15 minute. Dacă nu reușește nici atunci, proprietarii hubului primesc un email, iar în **Alerte** apare **Nu există un backup recent al hubului**.

> **Important.** Backupurile sunt criptate cu `KAZAMI_SECRET_KEY` din mediul hubului. Păstrați o copie a cheii separat de hub și de backupuri. Fără ea nu pot fi deschise.

### Restaurarea hubului

Mașina nouă are nevoie de aceeași cheie, de acces la stocare și de un director de date gol:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Pentru Amazon S3 folosiți `--region` în loc de `--endpoint`. Apoi porniți hubul ca de obicei. Toți utilizatorii trebuie să se autentifice din nou. Dacă hubul vechi încă rulează, opriți-l, altfel vor trimite notificări amândouă.

Opțiuni utile:

| Opțiune | Ce face |
| --- | --- |
| `--list` | Arată ce backupuri există. |
| `--verify-only` | Descarcă și verifică un backup fără să schimbe nimic. |
| `--backup` | Ia backupul indicat, nu pe cel mai recent. |
| `--project acme/shop` | Readuce datele unui singur proiect pe un hub oprit. |

Verificați un backup cu `--verify-only` cel puțin o dată pe lună.

### Backup fără S3

`kazami-hub backup --to /mnt/backup` copiază hubul într-un director, de exemplu pe alt disc. Pentru asta hubul trebuie oprit. Restaurarea se face cu aceeași comandă: `kazami-hub restore --from /mnt/backup`.
