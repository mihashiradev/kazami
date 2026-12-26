---
title: Métricas, logs, traces e dashboards
description: Onde estão os dados, como filtrar logs, analisar um pedido lento e criar um dashboard.
---

## Métricas

O separador **Métricas** em **Dashboards** é um explorador de todas as métricas que o hub recebe. As consultas escrevem-se em PromQL, a linguagem de consulta do Prometheus. O editor sugere nomes de métricas e etiquetas à medida que se escreve.

Para quem não conhece PromQL, o melhor é começar pelo catálogo de métricas à esquerda: escolhe-se uma métrica e o Kazami cria a consulta. Também é possível alterá-la sem PromQL: o botão **Construtor**, na linha da consulta, abre os campos Métrica, Condições, Função e Combinar. Os campos e o texto estão ligados: quando um muda, o outro acompanha. Uma consulta demasiado complexa para o construtor fica como texto.

## Logs

**Logs** reúne as linhas de logs dos hosts, dos contentores e das origens OTLP.

![Pesquisa nos logs](logs.jpg)

- **Níveis** — Erros, Avisos, Info, Debug. Normalmente, convém começar pelos erros.
- **Facetas** à esquerda — hosts, contentores e origens. O número ao lado de cada uma mostra quantas linhas correspondem.
- O **histograma** no topo mostra quando houve mais logs. Selecione um intervalo para limitar a pesquisa a esse tempo.
- Clique numa linha para abrir, à direita, os seus campos e as linhas próximas.

### Como procurar

A pesquisa procura palavras inteiras. Uma linha tem de conter todas as palavras da consulta.

| Consulta | O que encontra |
| --- | --- |
| `timeout db` | Linhas com as duas palavras |
| `"connection reset"` | A frase exata |
| `time*` | Palavras que começam por time |
| `*eout` | Parte de uma palavra em qualquer posição. É mais lento, por isso convém um período mais curto |
| `-healthcheck` | Linhas sem esta palavra |
| `host:db-01,db-02 level:error` | Filtros: `host`, `level`, `project`, `type`, `name`. Um sinal de menos à frente exclui |
| `trace_id:4bf92f…` | Todas as linhas de um pedido |
| `status:>=500 took:>1.5s` | Linhas em que um campo é maior ou menor: `>`, `>=`, `<`, `<=`. Reconhece `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | O campo tem exatamente este valor. `path:*` significa que o campo existe |
| `/time.?out/` | Uma expressão regular, também lenta |

Nas palavras com escrita habitual, maiúsculas e minúsculas são equivalentes: `timeout`, `Timeout` e `TIMEOUT` são o mesmo. Uma palavra como `PaymentError` deve ser escrita tal como está no log.

### Como contar linhas

O interruptor **Contagem**, ao lado da pesquisa, mostra números em vez de linhas: quantas são, quem tem mais e como evoluíram. Escolha o que **Mostrar**, por que campo **Dividir por** e o **Período**. Também é possível escrevê-lo na caixa de pesquisa, depois de um `|`, e premir Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Passo | O que faz |
| --- | --- |
| `count` | O número de linhas. `count(field)` só conta as linhas que têm o campo |
| `uniq(field)` | O número de valores diferentes |
| `sum`, `avg`, `min`, `max` | A soma, a média, o mínimo e o máximo dos números de um campo |
| `p50` … `p99` | Percentis: `p95(duration)` é o valor que 95% das linhas não ultrapassam |
| `by field, field` | Divide por campos, até quatro ao mesmo tempo |
| `every 5m` | Mostra a evolução: `30s`, `5m`, `1h`, `1d` ou `auto` |
| `top 10 field` | Os dez valores mais frequentes |
| `sort by count asc`, `limit 20` | A ordem e o número de linhas do resultado |

O resultado é um número, barras, uma tabela ou linhas ao longo do tempo. Clique numa linha ou numa barra para abrir os próprios logs com essa condição.

Uma contagem sobre todos os logs de um período longo demora até meio minuto. Um filtro por contentor, host ou nível torna-a muitas vezes mais rápida.

### O que fazer com uma contagem

O botão **Guardar**, ao lado da pesquisa, transforma uma consulta em algo que funciona sozinho:

- **Consulta** abre-se a partir da lista **Guardadas**, com os seus filtros. Pode ser visível só para quem a criou, para as pessoas de um projeto ou para toda a organização.
- **Widget do dashboard** é a mesma contagem ao lado dos gráficos. Conta no período do dashboard.
- **Alerta** avisa quando o número ultrapassa um limiar: «o p95 é superior a 2 segundos», «mais de 100 erros em 5 minutos».
- **Métrica** faz o hub contar as linhas novas à medida que chegam e guardar os números como uma métrica normal do projeto.

Uma métrica dura mais do que os próprios logs e o seu gráfico abre logo, mesmo para um mês. O número de linhas e a soma tornam-se um contador: `increase(log_errors_total[5m])` mostra o crescimento. As outras funções dão um valor por minuto. A métrica começa no momento em que é criada, as linhas antigas não entram nela. Um projeto pode ter até 20 métricas destas, com até 1000 séries cada: não convém dividir por campos como `request_id`. Para criar métricas é preciso o direito de alterar métricas e logs.

O ícone de transferência por cima do resultado guarda-o em CSV ou JSON.

### Campos nas linhas

O Kazami lê sozinho os campos de JSON e dos pares `key=value`. É possível procurar e contar por eles de imediato, também nas linhas antigas. Os detalhes de uma linha mostram todos os campos: o funil deixa só as linhas com o mesmo valor, o sinal de soma conta as linhas por esse campo.

Se uma linha for texto simples, basta indicar uma vez o que está onde:

1. Abra a linha e prima **Campos da linha**.
2. Clique numa palavra ou selecione uma parte da linha com o rato e dê-lhe um nome: `ip`, `path`, `status`.
3. Verifique a tabela em baixo: mostra o que será encontrado nas linhas próximas. Guarde.

O resultado é um padrão como `<ip> - "<method> <path>" <status>`. Funciona para todas as linhas deste contentor, ficheiro ou serviço no projeto. Para as linhas habituais do nginx, do Postgres e do MySQL há um padrão pronto: o Kazami propõe-no na mesma janela. Para criar padrões é preciso o direito de alterar métricas e logs.

### Que logs são recolhidos

O agente envia os logs dos contentores e o registo do sistema do servidor a partir do momento em que se ligou. É possível desativar qualquer um deles na página do host: **Logs → Configurar**. Os [ficheiros com logs](hosts#logs-de-ficheiros) também se escolhem aí. A etiqueta `kazami.logs=false` exclui um único contentor.

Os programas sem agente enviam logs por OTLP com uma chave de **Origens**.

Quando o hub tem menos de 1 GB livre em disco, deixa de receber logs e traces e continua a gravar métricas. Os agentes guardam as linhas e enviam-nas quando houver espaço.

> **Dica.** Os erros nos logs da última hora aparecem logo na visão geral. Um clique no contador abre esta secção já com o filtro certo.

## Traces

Um **trace** é o percurso de um pedido pelos programas. É composto por passos chamados **spans**: receber o pedido, consultar a base de dados, chamar outro serviço. Um trace mostra que passo foi lento ou falhou.

Os traces vêm de programas com OpenTelemetry; em [Origens de dados](sources#traces) explica-se como ligá-los. Se os traces estiverem desativados no hub, a secção não aparece no menu.

### Encontrar um pedido

O mapa no topo mostra os pedidos ao longo do tempo: quanto mais acima está uma célula, mais tempo demoraram; quanto mais escura for, mais pedidos tem; as vermelhas têm erros. Arraste sobre o mapa e a lista fica limitada a esse tempo e a essa duração.

- **Pedidos** são só o início do trabalho em cada programa. **Todos os spans** acrescenta os passos interiores: consultas a uma base de dados, chamadas a outros serviços.
- **Mais lentos** põe os mais demorados em primeiro lugar.
- **Operações** é um resumo: quantas vezes correu cada uma, a proporção de erros e o tempo de resposta.

| Pesquisa | O que encontra |
| --- | --- |
| `orders` | Operações com esta palavra no nome |
| `http.route:/cart` | O valor de um atributo. `*` no fim é qualquer continuação; `db.query.text:*` significa que o atributo existe |
| `duration:>500ms` | Spans com mais de meio segundo |
| `http.response.status_code:>=500` | Respostas com o código 500 ou superior |
| `status:error -service:auth` | Com erro, mas não no serviço auth |

### Ler um trace

Cada linha é um passo; a barra mostra quando começou e quanto demorou. Os passos dentro de outro passo estão recuados para a direita e a cor indica o serviço. A barra **Trabalho próprio** mostra onde se gastou o tempo: a espera por outros serviços não está incluída.

Clique num passo para ver o erro, o texto da consulta à base de dados e todos os atributos. O botão **Ir para o erro** leva ao primeiro passo que falhou. Arraste sobre a escala no topo para ampliar uma parte do pedido.

Se um pedido passou por um projeto a que esta conta não tem acesso, os passos desse projeto não são mostrados e há uma marca nesse sítio.

### De um trace para os logs e vice-versa

Por baixo dos passos estão as linhas de logs deste pedido, se o programa escrever nelas o `trace_id`. O OpenTelemetry fá-lo sozinho quando os logs também passam por ele. Na secção **Logs**, uma linha dessas tem o botão **Trace**.

Na página de um serviço, arraste sobre uma parte de um gráfico e clique em **Traces** para abrir os pedidos desse intervalo.

## Dashboards

Um dashboard é uma página própria de gráficos para uma tarefa concreta: «Postgres no db-01», «Vendas em produção».

1. **Dashboards → Novo dashboard**; depois, indique o nome e as tags.
2. **Adicionar widget**: gráfico, número, indicador, tabela, lista dos maiores valores, logs ou texto.
3. Escolha para o widget uma métrica predefinida, escreva PromQL ou conte linhas de logs. As legendas e as unidades são definidas automaticamente.

A estrela adiciona um dashboard aos **Favoritos** — passa a aparecer no menu à esquerda.

### Dashboards predefinidos

Cada organização já tem três dashboards com os dados dos agentes: **Todos os hosts**, **Host** e **Contentores**. Podem ser alterados ou eliminados; os eliminados não voltam. No assistente de configuração e no formulário de uma nova organização é possível prescindir deles.

### Secções

O widget **Título** é o nome de uma secção a toda a largura, com os outros widgets por baixo. Ajuda quando há muitos widgets.

### Escolher um host no topo do dashboard

Em **Propriedades e variáveis**, adicione uma variável, por exemplo **Host**. Por cima do dashboard aparece uma lista; as consultas dos widgets usam-na como `host=~"$host"` e as contagens nos logs como `host:$host`. O valor escolhido fica no endereço da página, por isso é possível enviar a ligação a um colega.

Também é possível escolher por qualquer outra etiqueta. Use **Valores de uma etiqueta**, introduza a etiqueta, por exemplo `instance`, e a métrica onde procurar: `node_uname_info`. As condições da métrica podem usar as variáveis que estão acima: `node_uname_info{job="$job"}` só apresenta as máquinas do `job` escolhido.

Há sempre mais duas variáveis: `$window` é uma janela adequada para `rate` e `$range` é todo o período no ecrã.

### Quem vê um dashboard

Um dashboard sem projeto é visível para todos os que podem ver dashboards na organização. Com um **Projeto**, só o veem as pessoas com acesso a esse projeto. Os dados dos widgets são sempre limitados pelos direitos de quem os vê, por isso duas pessoas podem ver hosts diferentes no mesmo dashboard.

### Levar um dashboard para outro hub

**Transferir ficheiro**, no menu de um dashboard, guarda-o em JSON, e **Transferir todos**, na lista, guarda todos os dashboards visíveis para esta conta. O ficheiro não tem autores nem dados, só a forma como o dashboard está construído.

**Importar**, na lista de dashboards, recebe esse ficheiro. Também é possível largá-lo na página ou colar o seu texto. Antes de guardar, vê-se como fica o dashboard com os dados deste hub e o que não foi encontrado:

- **Um projeto, host, contentor, serviço ou origem de logs.** Escolha outro, mostre todos ou deixe o nome do ficheiro: o widget começa a funcionar quando esse host aparecer.
- **Uma métrica sem dados.** O widget fica e mostra-a assim que os dados chegarem.
- **Um tipo de widget ou um campo que esta versão não conhece.** O ficheiro é recusado e é indicada a causa. Normalmente, basta atualizar o hub.

Se já existir um dashboard com este nome, é possível substituí-lo. O projeto e os favoritos mantêm-se, e o registo de auditoria mostra o que mudou.

### Trazer um dashboard do Grafana

**Importar** reconhece sozinho um ficheiro do Grafana, tanto no formato antigo como no novo. Exporte o dashboard do Grafana em JSON ou use um ficheiro de grafana.com. O hub nunca se liga a grafana.com.

Antes de guardar, vê-se o que aconteceu a cada painel: se foi importado por completo, em parte ou deixado de fora, e porquê.

| No Grafana | No Kazami |
| --- | --- |
| Time series, Graph | Gráfico |
| Stat, Gauge, Bar gauge, Pie chart, Table | Número, indicador, barras, anel, tabela |
| State timeline, Status history | Grelha de estado |
| Text | Texto sem HTML |
| Rows e tabs | Títulos |
| Variáveis de `label_values` e `query_result` | Variáveis **Valores de uma etiqueta** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` e `$range` |

- **Não são importados:** painéis de Loki, SQL e outras origens, heatmaps, plugins, transformações, painéis repetidos, anotações e alertas.
- **Numa lista por cima do dashboard** escolhe-se um valor ou todos, não vários.
- **Mais de 60 widgets** não cabem num dashboard, por isso um dashboard grande é dividido em vários, de acordo com as suas próprias secções.
- **Métricas.** Um dashboard mostra o que o Kazami tem. Por exemplo, um dashboard para o `node_exporter` precisa das métricas `node_*`, enquanto o agente do Kazami escreve `host_*`. Antes de guardar, vê-se que métricas faltam e quem as escreve. Ligam-se em **Definições → Origens de dados**.

### Guardar dashboards no Git

A API faz o mesmo. Crie um token em **Definições → Tokens de API** com o direito de alterar dashboards.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Transferir
curl -s -H "$AUTH" $API/export > dashboards.json

# Ver o que aconteceria: nada é guardado
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Substituir os que já existem e adicionar os restantes
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

Na resposta ao ensaio, `missing` é o que não foi encontrado aqui e `known` é aquilo que se pode escolher. As substituições escrevem-se em `names`: `{"host": {"db-01": "pg-1"}}`, ou `"all"` para mostrar tudo.

### Quando duas pessoas editam um dashboard

As alterações são guardadas de imediato. Se um colega tiver alterado o dashboard antes, a última alteração não é gravada: o Kazami mostra a versão mais recente e avisa. Basta repetir a alteração sobre ela.

## Pesquisa em todo o Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> no Mac) encontra hosts, serviços, contentores, alertas, dashboards, origens, projetos, pessoas, secções das definições e artigos da documentação. É possível procurar por parte de um nome, um endereço IP, a imagem de um contentor ou uma tag. Os resultados só incluem aquilo a que a conta tem acesso.
