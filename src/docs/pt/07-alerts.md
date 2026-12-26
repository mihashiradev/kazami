---
title: Alertas e notificações
description: Como funcionam as regras, o que fazer com um alerta disparado e para onde vão as notificações.
---

## Como funcionam os alertas

Uma **regra de alerta** é uma condição sobre uma métrica ou sobre os logs — por exemplo, «ocupação do disco acima de 90% durante mais de 5 minutos» ou «os logs têm `database connection failed`». O hub avalia as regras continuamente.

| Estado | O que significa |
| --- | --- |
| **Pendente** | A condição verifica-se, mas ainda não durou o tempo definido. Não é enviada nenhuma notificação. |
| **Disparado** | A condição mantém-se — foi enviada uma notificação. |
| **Reconhecido** | Alguém ficou com o alerta. Os outros veem quem. |
| **Silenciado** | As notificações do alerta estão temporariamente suspensas. |

Quando a condição deixa de se verificar, o alerta fecha-se sozinho e chega a notificação «Resolvido».

![Alertas](alerts.jpg)

## O que fazer quando um alerta dispara

1. Abra o alerta para ver o gráfico da métrica ou a linha do log, o host e o histórico.
2. Clique em **Reconhecer**, para que os colegas saibam que alguém já está a tratar do assunto.
3. Resolva o problema. Se for demorar, ative um **Silêncio** durante uma hora ou até de manhã, para as notificações não incomodarem.

> **Importante.** O silêncio só suspende as notificações. O alerta continua disparado na interface até o problema desaparecer.

## Regras predefinidas

Cada organização começa com nove regras: um host não comunica, um disco está mais de 90% ocupado, um disco ou um RAID avariou, um contentor está a ficar sem memória, um contentor está sempre a reiniciar, um healthcheck falha, um programa não fornece métricas, um [endereço](checks) não responde, um certificado expira em breve. Todas podem ser alteradas, desativadas ou eliminadas. Enquanto não houver canais, os alertas só são visíveis no Kazami.

Uma organização criada por uma versão anterior pode não ter a regra dos discos. Para a adicionar, escolha o modelo **Estado dos discos** numa nova regra.

No fim da lista estão as verificações do próprio hub: espaço em disco, armazenamento dos dados, canais que não entregam e regras com erros. Não podem ser desativadas, mas podem ser silenciadas.

## Regras

**Alertas → Regras → Nova regra**. Escolha uma métrica e um limiar ou escreva uma expressão PromQL. Depois, defina:

- **Que dados verificar** — os de toda a organização ou os de um projeto. As regras de um projeto também podem ser alteradas pelos seus administradores;
- **Gravidade** — Crítico, Aviso ou Info;
- **Duração** — durante quanto tempo a condição tem de se manter para o alerta disparar;
- **Texto da notificação** — pode incluir `{{host}}`, `{{value}}` e qualquer outra etiqueta.

O editor mostra logo se a regra teria disparado com os dados das últimas horas.

## Alertas sobre logs

Numa nova regra, escolha **O que verificar → Palavras nos logs** e adicione palavras ou frases. O alerta dispara quando chega aos logs uma linha com, pelo menos, uma delas. Maiúsculas e minúsculas são equivalentes.

| Texto da regra | O que encontra |
| --- | --- |
| `connection reset` | Linhas com esta frase |
| `5**` | 500, 502, 503 e outros números de três algarismos que começam por 5, mas não 5432 nem 512ms |
| `user * not found` | Qualquer palavra no lugar do asterisco isolado |

- **Exceto linhas com** — palavras que fazem com que uma linha não conte.
- **Quantas linhas e em que intervalo** — por exemplo, 10 linhas em 5 minutos, se um só erro ainda não for um problema.
- **Nível, contentores, serviços, hosts** — onde procurar. Vazio significa em todo o lado.

As linhas de cada contentor e de cada serviço são contadas em separado e cada um tem o seu próprio alerta. O alerta fecha-se sozinho quando, no intervalo escolhido, houver menos linhas do que o limiar. A regra só vê linhas novas; ao lado mostra-se o que as últimas horas dariam.

A notificação traz a própria linha e uma ligação, que abre os logs nesse ponto, com as linhas à volta.

> **Importante.** A linha do log é enviada para o canal tal como está. Se os logs puderem conter palavras-passe ou dados pessoais, escolha com cuidado as palavras e os canais.

### Alerta sobre uma contagem

Quando o que interessa é um número e não palavras, escolha **O que verificar → Contagem** e escreva uma consulta com uma função, como na secção **Logs**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

O hub repete a contagem a cada 30 segundos no intervalo escolhido, por exemplo os últimos 5 minutos, e compara-a com o limiar. Com `by`, cada grupo tem o seu próprio alerta. Os valores com unidades, como `1.5s` e `2KB`, são comparados em segundos e bytes: para «mais de 200 ms», o limiar é 0.2. Os números sem unidades, como `duration_ms=200`, são comparados tal como estão: o limiar é 200. A ligação na notificação abre esta contagem no mesmo intervalo.

## Notificações

No separador **Notificações**, em **Alertas**, define-se para onde vão os alertas e quem os recebe.

- **Canais** — Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, email, webhook, PagerDuty e incident.io. Cada um tem o seu idioma para as mensagens. O botão **Testar** envia uma mensagem de exemplo.
- **Rotas** decidem que alerta vai para que canal: por exemplo, os críticos de Produção vão para o Telegram de quem está de piquete, os restantes para um Slack comum. Um alerta percorre a lista de cima para baixo e segue pela primeira rota que corresponder. Se não houver nenhuma, segue pela rota **Predefinida**.
- **Registo** — o que foi enviado, para onde e quando, nos últimos 30 dias.

> **Importante.** Um canal novo não recebe nada até ser adicionado a, pelo menos, uma rota.

Os alertas semelhantes chegam numa só mensagem. Enquanto um alerta estiver disparado e ninguém o reconhecer, a rota envia lembretes.

Se um canal não responder, o hub continua a tentar durante 40 minutos. Um canal com falhas é indicado em **Notificações** e dá, ele próprio, origem a um alerta.

### Telegram

1. Crie um bot com o @BotFather e copie o token.
2. Adicione o bot a um grupo ou torne-o administrador de um canal.
3. No canal de notificação, introduza o token e o chat: `@channel_name` ou um número como `-1001234567890`.

### Outros serviços de mensagens

| Canal | O que é preciso |
| --- | --- |
| Slack, Discord, Mattermost | O endereço de um incoming webhook, das definições do canal |
| Microsoft Teams | Um endereço do Workflows: o modelo «Send webhook alerts to a channel» |
| Matrix | O endereço do servidor, o ID de uma sala, como `!abc:example.com`, e o token de um bot. Primeiro, convide o bot para a sala |
| ntfy | O endereço do servidor e um tópico. No ntfy.sh público, quem souber o nome de um tópico pode lê-lo, por isso convém um nome longo |
| Gotify | O endereço do servidor e um token de aplicação |
| Pushover | A chave de um utilizador ou de um grupo e um token de aplicação |

No ntfy, no Gotify e no Pushover, os alertas críticos têm prioridade alta.

### Webhook

O hub envia um `POST` com JSON por cada alerta. Se houver um segredo definido, o cabeçalho `X-Kazami-Signature` contém `t=<time>,v1=<signature>`: um HMAC-SHA256 da cadeia `<time>.<body>`. Nos alertas sobre logs, `alert.line` contém a própria linha, a hora e a origem.

### Se o próprio hub falhar

É o hub que envia todos os alertas, por isso não pode avisar da sua própria falha. Quem o faz é um agente noutro servidor; bastam um ou dois.

Configura-se no assistente **Hosts → Adicionar host**: ative **Se o hub falhar** e assinale canais já configurados ou introduza outro endereço. As chaves dos canais passam para o comando, por isso só as pode entregar quem tem permissão para alterar canais, e fica um registo no registo de alterações. O e-mail não funciona aqui: um agente não tem servidor de correio. Se alterar um canal mais tarde, crie o comando de novo.

Se o agente já estiver a funcionar, acrescente estas variáveis ao comando que o arranca.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=pt \
```

| Variável | Significado |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | O token de um bot e o chat, os mesmos de um canal do Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Um endereço para um `POST` com JSON, na mesma forma que o hub envia. Em vez do Telegram ou em conjunto com ele |
| `KAZAMI_WATCH_CHANNELS` | Canais do hub numa só palavra, preparada pelo assistente |
| `KAZAMI_WATCH_AFTER` | Quanto tempo o hub tem de estar em silêncio, `3m` por predefinição |
| `KAZAMI_WATCH_LANG` | Idioma das mensagens, por exemplo `pt`; `en` por predefinição |

Verifique se as mensagens chegam:

```bash
docker exec kazami-agent kazami-agent watch-test
```

O agente contacta o hub a cada 20 segundos e escreve uma vez quando ele deixa de responder e outra quando regressa. Dois agentes enviam duas mensagens, mas se um perder a sua própria ligação, o outro continua a ver o hub. O que configurar à mão no servidor fica lá, o hub não o conhece.

> **Importante.** Um agente no mesmo servidor que o hub falha juntamente com ele. No Kubernetes isto não funciona: use um agente num servidor fora do cluster.

## Mensagens pessoais

**Perfil → As minhas notificações** — emails, mensagens no Telegram e notificações no ecrã que só chegam ao próprio utilizador. Estão desativados por predefinição.

- Para o Telegram, prima **Associar**, abra o bot e prima Start. A organização precisa de um canal Telegram ativo.
- **Neste navegador** — notificações no ecrã mesmo com o Kazami fechado. Ativam-se em separado em cada dispositivo.
- **Só os meus projetos** deixa de fora os alertas dos projetos a cuja equipa o utilizador não pertence.
- **Horas de silêncio** — até terminarem, só chegam os alertas críticos; os outros esperam.

### No telemóvel

Abra o Kazami no telemóvel e ative **Perfil → As minhas notificações → Neste navegador**. O botão **Testar** envia uma mensagem de exemplo. Num iPhone ou iPad, prima primeiro **Partilhar → Adicionar ao ecrã principal** e abra o Kazami a partir daí: de outro modo, o iOS não permite notificações. Requer iOS 16.4 ou posterior.

Um toque numa notificação abre o alerta. Terminar a sessão do Kazami num dispositivo desativa também as notificações nesse dispositivo.

> **Importante.** O hub precisa de HTTPS com um certificado comum: com `--tls-self-signed`, os navegadores não ativam as notificações. Quem as entrega são os serviços da Google, da Apple e da Mozilla, por isso o hub precisa de acesso à internet. O texto vai encriptado, só o dispositivo de destino o consegue ler.
