---
title: Sumar
description: Pagina principală: trei moduri de afișare și cum vă alcătuiți propriul set de widgeturi.
---

**Sumar** este prima pagină pe care o vedeți după autentificare. Răspunde la o singură întrebare, „este totul în regulă acum?”, și vă duce direct acolo unde este problema.

## Trei moduri de afișare

Modul se alege în **Setări → General → Sumar**. Este o setare personală, fiecare utilizator o are pe a lui. Dacă nu vedeți setările organizației, aceeași opțiune există și în profil.

| Mod | Pentru ce este potrivit |
| --- | --- |
| **Clasic** | Graficele hosturilor pentru perioada aleasă, alerte, containere, canale de notificări și surse. |
| **Simplu** | Starea sistemului pe un singur ecran: ce s-a stricat, unde lipsesc resurse, ce hosturi au probleme. Bun și pentru dezvoltatori, și pentru cine este de gardă. |
| **Personalizat** | Propriul set de widgeturi: metricile, hosturile, proiectele, logurile, linkurile și notele de care aveți nevoie. |

![Sumar în modul simplu: stare, probleme, resurse și hosturi](overview.jpg)

## Modul simplu

Sus se află linia de stare: **Totul funcționează**, **Funcționează cu avertismente** sau **Există probleme**. Lângă ea sunt contoarele pentru hosturi, containere, alerte și erorile din loguri din ultima oră; fiecare duce la secțiunea lui.

- **Necesită atenție**: alerte declanșate, containere căzute, canale care nu livrează și surse fără proiect. Cele mai urgente sunt primele.
- **Resurse**: pentru CPU, memorie, disc și Load avg vedeți cel mai încărcat host și câte alte hosturi au trecut de prag. Load avg se raportează la numărul de nuclee, așa că mașini de mărimi diferite pot fi comparate.
- **Hosturi**: un tabel cu hosturile cu probleme și cele mai încărcate mașini la început.

> **Sfat.** Kazami nu face niciodată media între hosturi: o medie ascunde problema. Vedeți întotdeauna mașina concretă.

## Modul personalizat

1. Alegeți modul **Personalizat** și apăsați **Personalizează** în partea de sus a paginii.
2. **Adaugă widget** deschide catalogul: o metrică sub formă de număr sau grafic, topul hosturilor, harta hosturilor, un singur host sau proiect, erori din loguri, linkuri, o notă.
3. În modul de editare, fiecare widget are o dimensiune (S, M, L, XL), săgeți pentru ordine, setări și un buton de eliminare. Widgeturile se pot și muta cu mouse-ul, trăgând de mâner.
4. Fiecare modificare se salvează imediat și regăsiți aceeași pagină pe alt computer. **Gata** închide modul de editare.

Ați eliminat ceva din greșeală? În partea de jos apare un buton de anulare. **Resetează** readuce setul inițial.
