---
title: Klastry
description: Docker Swarm i Kubernetes jako całość. Serwery, usługi, ile kontenerów potrzeba i dlaczego działa ich mniej.
---

Agent na serwerze widzi tylko własne kontenery. Sekcja **Klastry** dodaje to, co wie sam klaster: jakie serwery do niego należą, ilu kontenerów potrzebuje każda usługa i co się nie uruchamia. Kazami obsługuje obecnie **Docker Swarm** i **Kubernetes**: zwykły, k3s, RKE2 i klastry w chmurach.

## Włączanie

Klastry są wyłączone, dopóki ich nie włączysz. Właściciel huba robi to w kreatorze pierwszej konfiguracji albo później w **Ustawienia → Dane i backupy**, w bloku **Funkcje**. W menu pojawi się sekcja **Klastry**.

Dopóki są wyłączone, agenci nie pytają o klaster, a hosty i usługi klastra widać jak zwykle.

## Podłączanie Docker Swarm

- **Agenci są już na serwerach.** Nie trzeba nic robić: klaster pojawi się w ciągu minuty. Wystarczy agent na co najmniej jednym managerze.
- **Nie ma jeszcze agentów.** Kliknij **Podłącz klaster** i wykonaj polecenie na managerze. Swarm sam zainstaluje agenta na każdym serwerze, także na tych, które dołączą później.

> Agent tylko odczytuje. W opisie usługi są zmienne środowiskowe, a w nich mogą być hasła: agent je pomija i nigdy nie wysyła ich do huba.

### Jeśli nie widać klastra

O Swarmie wiedzą tylko managery. Jeśli agent działa jedynie na workerach, strona o tym poinformuje i poda ich nazwy. Zainstaluj agenta na dowolnym managerze.

Jeśli agenci są na kilku managerach, o klastrze informuje jeden z nich. Gdy zamilknie, po minucie lub dwóch hub zapyta innego.

## Podłączanie Kubernetesa

Działają tu dwie części jednego agenta: pod na każdym węźle i jeszcze jeden, `kazami-cluster`, który informuje o klastrze jako całości.

Otwórz **Klastry → Podłącz klaster → Kubernetes**, wybierz projekt i to, gdzie działa klaster, a potem wykonaj polecenie tam, gdzie skonfigurowany jest `kubectl`. Okno poczeka na pierwsze dane i otworzy stronę klastra, zwykle w niecałą minutę.

- **Helm** to jedno polecenie. Nim też aktualizuje się agenta. Wszystkie ustawienia są w [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** — to samo bez Helma: gotowy plik i klucz w Secret.

> Agent tylko odczytuje. Nie ma dostępu do Secrets i ConfigMaps, nie może wykonywać poleceń w podach i niczego nie zmienia. Zmienne i argumenty podów pomija i nigdy nie wysyła ich do huba.

Agent na węźle potrzebuje katalogów serwera: stamtąd bierze metryki i logi. Jeśli klaster nie pozwala na to podom, zezwól na to dla namespace’u `kazami`: polecenie jest w tym samym oknie.

- **GKE Autopilot, EKS Fargate.** Nie pozwalają niczego instalować na węzłach, więc działa tylko `kazami-cluster`. Widać stan, zdarzenia i przyczyny, ale nie widać obciążenia węzłów ani logów podów.
- **OpenShift.** Wybierz go w oknie: chart doda potrzebne uprawnienie.

### Czym różni się od Swarma

- **Nazwy kontenerów.** Nazwy podów są losowe, dlatego kontener nazywa się według numeru swojego miejsca: `shop_api.1`. Nowy pod zajmuje miejsce starego, a wykresy są kontynuowane. Nazwa poda jest na stronie kontenera i w logach, można po niej wyszukiwać.
- **Ostrzeżenia Kubernetesa** są zapisywane w logach, z typem źródła **Kubernetes**. Sam klaster pamięta je około godziny.
- **Aktualizacja utknęła.** Jeśli nowa wersja się nie uruchamia, a stara działa, strona o tym poinformuje.
- **Wolumeny** pokazują, ile miejsca jest zajęte. **Zadania według harmonogramu** pokazują, jak skończyło się ostatnie uruchomienie.
- **Etykieta `cluster`** jest na wszystkich metrykach węzłów i podów.
- Uruchamianie i zatrzymywanie kontenerów z Kazami jest wyłączone: w Kubernetesie decyduje o tym sam klaster.

### Jeśli czegoś brakuje

- **„O całym klastrze nikt jeszcze nie przysłał danych”**: sprawdź pod `kazami-cluster` w namespace `kazami`.
- **„Klaster nie pozwala agentowi odczytać”**: rola `kazami-cluster` została okrojona. Wykonaj jeszcze raz polecenie z okna.
- **„Węzeł obserwuje jeszcze jeden agent”**: na serwerze został agent w Dockerze. Usuń go, inaczej dane będą przychodzić podwójnie.
- **Kontenery nie mają wykresów**: agent na węźle nie może odpytać kubeleta. Przyczynę znajdziesz na stronie hosta.

## Strona klastra

U góry jest stan w jednym zdaniu: „Działa, ale 2 usługi w niepełnym składzie”. Niżej:

- **Co się nie uruchamia**: usługa, przyczyna i liczba brakujących kontenerów.
- **Podsumowanie**: serwery, potrzebna i działająca liczba kontenerów oraz obciążenie serwerów na jednej osi czasu. Obok są zdarzenia klastra z 30 dni.
- **Serwery**: rola, stan, obciążenie. Serwer w konserwacji jest oznaczony.
- **Usługi**: ile kontenerów działa z tych, których potrzeba. Usługa bez ani jednego kontenera też tu jest.
- **Wolumeny**: jakich wolumenów potrzebują usługi i gdzie te usługi działają.

| Przyczyna | Co sprawdzić |
| --- | --- |
| Brak odpowiedniego serwera | Czy wystarcza pamięci i rdzeni, czy ograniczenia rozmieszczenia nie są zbyt restrykcyjne |
| Nie da się pobrać obrazu | Nazwę i tag obrazu, dostęp serwerów do rejestru |
| Awaria przy starcie | Ostatnie wiersze logu usługi, kod wyjścia |
| Healthcheck nie przechodzi | Sam healthcheck i czas, którego program potrzebuje na start |
| Nie uruchamia się | Wolumeny, porty i sieci w opisie usługi |

Na stronie usługi pojawi się „działa 2 z 3 potrzebnych”, a na stronie hosta — jego rola w klastrze. Listy hostów i usług można filtrować według klastra.

## Alerty

Reguły są gotowe od początku, po jednej na każdy rodzaj problemu. W wiadomości jest przyczyna, kod wyjścia i ostatni wiersz, który wypisał program:

- **Brak serwera dla usługi** od ponad dwóch minut.
- **Kontener ciągle ulega awarii**: trzy awarie w ciągu 10 minut.
- **Usługa w niepełnym składzie** od ponad pięciu minut. Zwykła aktualizacja trwa krócej.
- **Nie da się pobrać obrazu** od ponad dwóch minut.
- **Aktualizacja utknęła**: nowa wersja nie uruchamia się od ponad pięciu minut, a działa poprzednia.
- **Wolumen się zapełnia**: od ponad pięciu minut zajęte jest więcej niż 90%. Wolumen na dysku węzła się nie liczy, powie o nim reguła dotycząca dysków.
- **Zadanie się nie powiodło**: ostatnie uruchomienie zakończyło się błędem.
- **Serwer klastra nie odpowiada** od ponad dwóch minut. Jeśli milczy też jego agent, dostaniesz jeden alert, o hoście.

Jeden problem to jeden alert: jeśli pod często się restartuje albo nie przechodzi próby, nie będzie osobnego alertu o niepełnym składzie usługi.

Serwer, który wycofasz z klastra i wyłączysz, to nie awaria: zniknie z listy hostów bez alertu. Włącz go znowu, a wróci sam razem z całą historią.

We własnych regułach i wykresach możesz używać metryk `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` i `cluster_node_ready` z etykietami `cluster`, `namespace` i `service`.

## Kazami AI

Pytaj zwykłymi słowami: „dlaczego api nie uruchamia się na produkcji?”. Asystent widzi stan klastra, przyczyny, wolumeny, zadania i zdarzenia — tyle, ile możesz zobaczyć samodzielnie.

## Nazwa i usuwanie

Pierwszy klaster nazywa się `swarm` lub `kubernetes`. Nazwę zmienisz w menu na jego stronie: metryki i alerty będą dalej zapisywane pod nową.

Klaster, który od jakiegoś czasu nie przysyła danych, można usunąć. Hosty, usługi i metryki zostaną.
