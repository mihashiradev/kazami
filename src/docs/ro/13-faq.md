---
title: Întrebări frecvente și scurtături de tastatură
description: Răspunsuri scurte la întrebările obișnuite.
---

## Scurtături de tastatură

| Taste | Acțiune |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> sau <kbd>⌘</kbd> <kbd>K</kbd> | Caută hosturi, containere, alerte, dashboarduri, secțiuni și articole din documentație |
| <kbd>/</kbd> | Deschide și ea căutarea, dacă nu este activ un câmp de text |
| <kbd>Esc</kbd> | Închide un dialog, un meniu sau detaliile unei linii de log |

## Întrebări obișnuite

### Un host este offline. Ce verific?

Asigurați-vă că rulează containerul agentului: `docker ps | grep kazami-agent`. Dacă rulează, verificați dacă serverul poate ajunge la adresa hubului și dacă portul de ingestie nu este blocat de un firewall.

Apoi vedeți ce spune chiar agentul: `docker logs kazami-agent`. Cauza este acolo: o cheie greșită, o adresă inaccesibilă sau faptul că hostul a fost eliminat din Kazami.

### De ce nu am primit o notificare?

Verificați trei lucruri: alerta este într-adevăr **declanșată**, nu **în așteptare**; nu este activă o **silențiere** pentru ea; ruta din **Alerte → Notificări** duce la canalul potrivit. Butonul **Testează** de la canal arată dacă mesajele ajung.

### Cum actualizez Kazami?

Hubul anunță o versiune nouă în **Setări → General**. Ce urmează găsiți în [Instalarea și actualizarea hubului](install#actualizare).

### Cât timp se păstrează datele?

Atât cât este stabilit în **Setări → Date și backupuri → Retenție**. Un proiect poate avea propria perioadă de retenție. Dacă metricile vechi sunt agregate, un grafic pe luni arată medii în loc de fiecare punct: un avertisment de sub grafic spune acest lucru.

### Cum schimb limba interfeței?

**Setări → General → Limbă**. Pagina se reîncarcă în limba aleasă.

### Cum activez tema întunecată?

Apăsați pe numele dvs. din stânga jos și alegeți **Întunecată**. **Sistem** urmează tema computerului. Alegerea se păstrează în acest browser; în altul se face separat.

### Unde îmi schimb parola sau activez al doilea factor?

În **Profil**: meniul contului din stânga jos → **Profil**.
