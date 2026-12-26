---
title: Częste pytania i skróty klawiszowe
description: Krótkie odpowiedzi na najczęstsze pytania.
---

## Skróty klawiszowe

| Klawisze | Działanie |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> lub <kbd>⌘</kbd> <kbd>K</kbd> | Wyszukiwanie hostów, kontenerów, alertów, dashboardów, sekcji i pomocy |
| <kbd>/</kbd> | Też otwiera wyszukiwarkę, gdy kursor nie jest w polu tekstowym |
| <kbd>Esc</kbd> | Zamyka okno, menu lub szczegóły wiersza logu |

## Najczęstsze pytania

### Host jest offline. Co sprawdzić?

Upewnij się, że kontener agenta działa: `docker ps | grep kazami-agent`. Jeśli tak, sprawdź, czy serwer może połączyć się z adresem huba i czy firewall nie blokuje portu, na którym hub odbiera dane.

Potem zobacz, co pisze sam agent: `docker logs kazami-agent`. Znajdziesz tam przyczynę: zły klucz, niedostępny adres albo to, że host usunięto z Kazami.

### Dlaczego nie przyszło powiadomienie?

Sprawdź trzy rzeczy: czy alert jest naprawdę **wyzwolony**, a nie tylko **oczekuje**; czy nie ma dla niego **wyciszenia**; i czy trasa w **Alerty → Powiadomienia** prowadzi do właściwego kanału. Przycisk **Testuj** przy kanale pokaże, czy wiadomości docierają.

### Jak zaktualizować Kazami?

O nowej wersji hub informuje w **Ustawienia → Ogólne**. Co zrobić dalej, opisuje artykuł [Instalacja i aktualizacja huba](install#aktualizacja).

### Jak długo są przechowywane dane?

Tyle, ile ustawiono w **Ustawienia → Dane i backupy → Retencja**. Projekt może mieć własny okres retencji. Jeśli stare metryki przeszły downsampling, wykres z wielu miesięcy pokazuje średnie zamiast każdego punktu: informuje o tym ostrzeżenie pod wykresem.

### Jak zmienić język interfejsu?

**Ustawienia → Ogólne → Język**. Strona przeładuje się w wybranym języku.

### Jak włączyć ciemny motyw?

Kliknij swoje imię na dole po lewej i wybierz **Ciemny**. **Systemowy** dopasowuje się do motywu komputera. Wybór jest zapisywany w tej przeglądarce; w innej ustawia się go osobno.

### Gdzie zmienić hasło lub włączyć drugi składnik?

W **Profilu**: menu konta na dole po lewej → **Profil**.
