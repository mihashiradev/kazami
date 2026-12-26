---
title: Primeiros passos
description: O que é o Kazami, de que partes é feito e o que fazer no primeiro dia.
---

O Kazami recolhe dos servidores as métricas, os logs e o estado dos contentores e mostra tudo num só sítio. Quando algo corre mal, envia um alerta para onde for mais fácil vê-lo.

![Visão geral: o estado de todo o sistema num só ecrã](overview.jpg)

## De que é feito o Kazami

| Parte | O que é |
| --- | --- |
| **Hub** | O servidor do Kazami: recebe os dados, guarda-os e disponibiliza esta interface. |
| **Agente** | Um pequeno contentor em cada host. Recolhe as métricas do sistema e dos contentores, bem como os logs dos contentores. |
| **Host** | Uma máquina com o agente: um servidor, uma VM, um Raspberry Pi. |
| **Origem** | Tudo o que envia dados sem agente: OpenTelemetry, Prometheus, syslog. |
| **Projeto** | Um grupo de hosts e origens, por exemplo Produção, Staging ou Edge. Cada projeto tem os seus membros e alertas. |

## Por onde começar

1. **Adicionar um host.** O servidor onde o script instalou o hub já está na lista. Para os outros: [Hosts](hosts) → **Adicionar host**. O assistente apresenta um único comando `docker run`: basta executá-lo no servidor e o host aparece na lista dentro de um minuto.
2. **Distribuir os hosts por projetos.** Assim, os alertas e as notificações chegam às pessoas certas.
3. **Configurar as notificações.** Em **Alertas → Notificações**, adicione um canal: Telegram, Slack, Discord, email ou webhook. Os pormenores estão em [Alertas e notificações](alerts).
4. **Convidar a equipa.** **Definições → Utilizadores → Convidar**. As funções estão descritas em [Definições e acessos](settings).

> **Dica.** A forma mais rápida de navegar no Kazami é a pesquisa: prima <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> no Mac) ou <kbd>/</kbd> e comece a escrever o nome de um host, de um contentor ou de uma secção.

## O que significam as cores

- **Verde** — está tudo bem.
- **Laranja** — aviso: um valor está acima do limiar ou há um alerta por reconhecer.
- **Vermelho** — falha: um host não responde, um contentor falhou ou há um alerta crítico disparado.
- **Cinzento** — não há dados ou o objeto está desativado.

As cores significam o mesmo em todo o lado: na visão geral, na lista de hosts, nos gráficos e nos alertas.
