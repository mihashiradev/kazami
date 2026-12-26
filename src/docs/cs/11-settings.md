---
title: Nastavení a přístup
description: Uživatelé, role, přihlášení přes SSO, pošta, uchovávání dat, zálohy a auditní log.
---

Nastavení organizace mají k dispozici správci a vlastník: **Nastavení** dole v levém menu.

![Nastavení → Obecné](settings.jpg)

## Obecné

- **Organizace** – název, veřejná adresa hubu, kontaktní e-mail.
- **Jazyk** – jazyk rozhraní. Je to osobní nastavení a platí v tomto prohlížeči.
- **Čas** – časové pásmo, první den týdne, formát času.
- **Přehled** – který vzhled úvodní stránky uvidíte.
- **Služby a kontejnery** – který z obou seznamů má v menu celá organizace, viz [Hostitelé, služby a kontejnery](hosts).
- **Poštovní server** – posílají se přes něj pozvánky, obnovení hesla a oznámení. Uložte nastavení a stiskněte **Poslat zkušební e-mail**. Když změníte adresu serveru, musíte znovu zadat heslo.
- **Hub** – verze a adresy pro agenty a programy. Vlastníci hubu tu navíc vidí, kolik místa zabírají data a kolik je na disku volno, dozvědí se o nových verzích a mění podrobnost logu. Jak aktualizovat, popisuje článek [Instalace a aktualizace hubu](install).

## Uživatelé a role

**Uživatelé → Pozvat** – zadejte e-mailové adresy a roli. Pozvánka přijde e-mailem.

Role v organizaci:

| Role | Co může |
| --- | --- |
| **Vlastník** | Plný přístup včetně smazání organizace. |
| **Správce** | Všechno kromě vlastnictví organizace. |
| **Inženýr** | Hostitelé, dashboardy, pravidla, reakce na alerty. Kontejnery ovládat nemůže. |
| **Čtenář** | Může jen prohlížet grafy, logy a alerty. |

V části **Role a oprávnění** můžete vytvořit vlastní roli a pro každou oblast zvolit **Bez přístupu**, **Čtení** nebo **Úpravy**.

## Přihlášení přes SSO

**Přihlášení přes SSO** propojí Keycloak, Okta, Google Workspace, Azure AD a další poskytovatele přes OIDC nebo SAML. Až ho nastavíte, stiskněte **Ověřit** – Kazami se zkusí přihlásit jako zkušební uživatel.

> **Důležité.** Přihlášení heslem můžete vypnout v **Zabezpečení**, ale až po ověření, že SSO funguje – jinak se nikdo nepřihlásí.

## Zabezpečení

Délka hesla, povinný druhý faktor, délka relace a přístup podle IP. Tady se také nastavuje, jak dlouho uchovávat auditní log.

## Auditní log

Stránka **Auditní log** ukazuje, kdo co v organizaci změnil, a také přihlášení a odmítnutá přihlášení. Záznamy filtrujte podle člověka, tématu a období. U změn nastavení je stará i nová hodnota. **Stáhnout CSV** uloží to, co jste vyfiltrovali.

## Data

- **Doba uchovávání** – kolik dní se uchovávají metriky, logy a trasování. Projekt může mít pro metriky a logy vlastní dobu.
- **Funkce** – co je zapnuté na celém hubu, pro všechny jeho organizace. Poprvé to volíte v průvodci úvodním nastavením, tady to změníte. Tento blok vidí vlastníci organizace, která vznikla jako první.
  - **[Trasování](data#trasování)**. Když je vypnuté, sekce zmizí z menu a hub trasování od programů odmítá. Už uložená trasování zůstanou do konce své doby, **Smazat hned** je odstraní okamžitě.
  - **[Kontroly dostupnosti](checks)**. Když jsou vypnuté, nikdo se na adresy nedotazuje a zmizí i sekce, hotová pravidla a stavové stránky. Nastavení a historie zůstanou.
  - **[Clustery](clusters)**. Ukazují Docker Swarm a Kubernetes jako celek. Když je vypnete, zmizí sekce a hotová pravidla, hostitelé a služby zůstanou jako běžné.
- **Zhušťovat staré metriky** – body starší než zvolená doba se nahradí průměry za 5 minut nebo za hodinu. Grafy za celé měsíce se načítají rychleji a data zabírají několikrát méně místa. Maxima se ukládají zvlášť, takže `max_over_time` dál ukáže i krátké špičky.

V nových organizacích je zhušťování zapnuté, a to po 7 dnech s krokem 5 minut. V organizacích, které existovaly už před aktualizací, ho musíte zapnout sami.

> **Důležité.** Původní body po zhuštění vrátit nejde. Proto hub chce potvrzení, když zhušťování zapínáte nebo volíte kratší dobu.

## Zálohy

Záloha je kopie celého hubu: nastavení, metriky a logy všech organizací. Spravují ji vlastníci organizace, která vznikla jako první.

1. Vyplňte **Úložiště záloh**: Amazon S3, Cloudflare R2 nebo jakékoli úložiště kompatibilní s S3 (MinIO, Backblaze B2, Wasabi a další).
2. Stiskněte **Ověřit spojení**. Hub krok za krokem zkontroluje endpoint, klíče, bucket, zápis, čtení a mazání. Pak stiskněte **Uložit**.
3. Zapněte **Vytvářet zálohy**, zvolte čas a kolik kopií uchovávat.

Hub posílá jen to, co v úložišti ještě není, takže druhá a další zálohy jsou rychlé. Každá kopie je přesto úplná: k obnovení ostatní nepotřebujete. Pokud máte málo místa, zvolte zálohu bez logů nebo jen s nastavením. Trasování v záloze není, dokud nezapnete **Zálohovat trasování**: je velké a rychle zastará.

Nepovedenou zálohu zkusí hub znovu za 15 minut. Pokud selže i podruhé, vlastníci hubu dostanou e-mail a v **Alertech** se objeví **Chybí čerstvá záloha hubu**.

> **Důležité.** Zálohy se šifrují pomocí `KAZAMI_SECRET_KEY` z prostředí hubu. Kopii klíče mějte mimo hub i mimo zálohy. Bez něj je otevřít nejde.

### Obnovení hubu

Nový stroj potřebuje stejný klíč, přístup k úložišti a prázdný adresář s daty:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

U Amazon S3 použijte místo `--endpoint` volbu `--region`. Pak spusťte hub jako obvykle. Všichni se musí znovu přihlásit. Pokud starý hub ještě běží, zastavte ho, jinak budou oznámení posílat oba.

Užitečné volby:

| Volba | Co dělá |
| --- | --- |
| `--list` | Ukáže, jaké zálohy existují. |
| `--verify-only` | Stáhne a zkontroluje zálohu, ale nic nezmění. |
| `--backup` | Použije zadanou zálohu místo poslední. |
| `--project acme/shop` | Vrátí data jednoho projektu na zastaveném hubu. |

Aspoň jednou za měsíc zálohu zkontrolujte pomocí `--verify-only`.

### Záloha bez S3

`kazami-hub backup --to /mnt/backup` zkopíruje hub do adresáře, například na jiný disk. Hub přitom musí být zastavený. Obnovíte ho stejným příkazem: `kazami-hub restore --from /mnt/backup`.
