---
title: Origens de dados
description: Como ligar o OpenTelemetry, o Prometheus e o syslog sem agente.
---

O agente não é a única forma de enviar dados para o Kazami. Tudo o que envia telemetria por si é uma **origem**. As origens estão em **Definições → Origens de dados**.

![Origens de dados nas definições](sources.jpg)

## Métodos de ligação

| Método | Quando usar |
| --- | --- |
| **OTLP** | Um OpenTelemetry Collector ou um SDK no serviço envia métricas, logs e traces ao hub. |
| **Prometheus scrape** | O hub ou o agente de um host recolhe `/metrics` de um programa ou de um exporter. |
| **remote_write** | O Prometheus, o VictoriaMetrics ou o Grafana Alloy reencaminham métricas para o Kazami. |
| **Syslog** | O equipamento de rede e os sistemas antigos enviam logs por UDP ou TCP. |

Clique em **Ligar** — o assistente mostra o endereço do hub e um excerto de configuração pronto a usar.

## Recolher /metrics com o agente

Se um programa correr num servidor com o agente, escolha **Quem recolhe → Agente num host** no assistente. O agente vê os contentores e os endereços do seu servidor, por isso não é preciso abrir nenhuma porta. Enquanto o hub estiver indisponível, as métricas esperam no disco do agente e chegam mais tarde.

- **Contentor** — escolha-o na lista. A porta dos exporters conhecidos já vem preenchida.
- **Endereço** — para um programa sem contentor, por exemplo `http://127.0.0.1:9100/metrics`.

Depois de ligar, o assistente espera pela primeira recolha, normalmente menos de um minuto. Se falhar, mostra porquê e permite corrigir logo ali. Mais tarde, o endereço e o intervalo alteram-se na página da origem, no separador **Ligação**.

Se o Kazami reconhecer um exporter num contentor, **Origens de dados** propõe ligá-lo. Nada é recolhido sem consentimento.

### Etiquetas do contentor

É possível pedir a recolha diretamente no Compose. A origem aparece então sozinha no projeto do host:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # pode ser omitido
```

No Docker Swarm, use os `labels` do próprio serviço e não `deploy.labels`. Se a etiqueta for retirada, a recolha para.

### Etiquetas das métricas

O Kazami define `host`, `job` e `instance` e, para contentores, também `container` e `service`. A etiqueta `service` é o nome do serviço. A carga dos contentores, os logs e os dados OTLP também a têm, por isso é prática para gráficos e regras. Se o programa enviar uma etiqueta sua com um destes nomes, ela passa a `exported_host`, `exported_service` e assim por diante.

A métrica `up` é 1 se a recolha funcionou e 0 se não funcionou. A regra predefinida **O programa não fornece métricas** vigia-a. Nas organizações criadas antes, adicione-a a partir do modelo ao criar uma regra.

### O que o agente não pode fazer

- O agente só recolhe do seu próprio servidor e dos seus contentores. A variável `KAZAMI_SCRAPE_ALLOW`, no próprio servidor, autoriza outros endereços; não pode ser alterada a partir do Kazami.
- Os endereços de metadados das clouds (`169.254.169.254`) estão sempre vedados e o agente não segue redirecionamentos.
- Uma resposta tem, no máximo, 5 MB e 20 000 séries; um host tem, no máximo, 200 origens.
- O hub só recebe métricas. Se a resposta não parecer conter métricas, o seu texto não vai para lado nenhum.

## Traces

Os traces vão para o mesmo sítio que as métricas e os logs por OTLP, não há um endereço à parte. Um programa que já esteja ligado com um SDK muito provavelmente já os envia: verifique se o seu ambiente não tem `OTEL_TRACES_EXPORTER=none`. Num Collector, acrescente a linha `traces` a `pipelines`; no assistente, já lá está.

O hub calcula os pedidos, os erros e o tempo de resposta de cada serviço a partir dos traces. Por isso, os gráficos na sua página aparecem mesmo que o programa não envie métricas HTTP.

### Se houver muitos pedidos

O hub guarda tudo o que recebe. Para não encher o disco com pedidos bem-sucedidos e todos iguais, deixe no Collector só os úteis. Este exemplo guarda todos os erros, todos os pedidos com mais de um segundo e um em cada dez dos restantes:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # tudo o que tem erro
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # mais de um segundo
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # um em cada dez dos restantes
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

É preciso o `otelcol-contrib`. Nesse caso, os gráficos de pedidos são calculados a partir do que chegou. Para contar tudo, acrescente `spanmetrics` ao Collector: o hub usa esses números em vez dos seus.

O limite é de 20 000 spans por segundo por projeto. O hub descarta o que o ultrapassar e informa o programa.

## O que conta como origem

- **OTLP** — cada serviço (`service.name`). Se dez serviços enviarem dados por um só Collector, aparecem dez origens, que podem ser atribuídas a projetos diferentes.
- **remote_write** — um Prometheus ou um Alloy. Se vários partilharem uma chave, acrescente a etiqueta `cluster` a `external_labels` para os distinguir.
- **Prometheus scrape** — um endereço `/metrics` ou um contentor. Vários contentores de um serviço num host são uma só origem.
- **Syslog** — o endereço ou a rede do remetente.

## Origens desconhecidas

Se chegarem dados de uma origem que não está atribuída a um projeto, a origem fica em **Sem projeto**. Os dados são guardados, mas os alertas dos projetos não disparam com eles.

Prima **Atribuir** junto da origem, na lista ou na sua página, e escolha o projeto. O menu à esquerda mostra o número de origens desconhecidas ao lado de **Definições**.

> **Importante.** Só os dados novos vão para o projeto. Os anteriores ficam ao nível da organização.

## Pausar, não aceitar e filtrar

- **Pausar** — o hub não guarda os dados da origem durante algum tempo.
- **Não aceitar** — a origem sai da lista e os seus dados são descartados. É possível trazê-la de volta ao fundo da lista de origens.
- **Filtros**, na página de uma origem, retiram o que não faz falta antes de ser guardado: métricas pelo nome (`go_*`) ou uma etiqueta de todas as métricas. É útil quando uma etiqueta faz uma métrica ter milhares de séries.

## Syslog

O syslog não consegue transportar uma chave, por isso o hub reconhece um remetente pelo endereço IP. Introduza no assistente os endereços ou as redes, por exemplo `10.0.4.12` ou `10.0.5.0/24`.

As linhas de outros endereços tornam-se origens desconhecidas da primeira organização do hub. É possível desativar isto ao fundo de **Origens**.

O hub escuta na porta 514 por UDP e TCP. Se correr em Docker, publique a porta: `-p 514:514/udp -p 514:514/tcp`.

## Chaves de receção

Cada agente e cada origem envia os dados com uma chave. As chaves criam-se no separador **Chaves de receção**, em **Origens**, ou no assistente para adicionar um host.

- Uma chave pode pertencer a um projeto — nesse caso, tudo o que for enviado com ela vai diretamente para esse projeto.
- **Revogar** uma chave faz com que as origens que a utilizam deixem de enviar dados. Revogue uma chave se houver suspeita de fuga.

> **Dica.** Uma chave só é mostrada completa uma vez, quando é criada. Guarde-a nos segredos do CI ou num gestor de palavras-passe.
