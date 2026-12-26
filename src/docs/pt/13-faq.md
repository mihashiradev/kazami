---
title: Perguntas frequentes e atalhos de teclado
description: Respostas curtas às perguntas mais comuns.
---

## Atalhos de teclado

| Teclas | Ação |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> ou <kbd>⌘</kbd> <kbd>K</kbd> | Procurar hosts, contentores, alertas, dashboards, secções e documentação |
| <kbd>/</kbd> | Também abre a pesquisa, se o cursor não estiver num campo de texto |
| <kbd>Esc</kbd> | Fechar uma janela, um menu ou os detalhes de uma linha de log |

## Perguntas comuns

### Um host ficou offline. O que verificar?

Verifique se o contentor do agente está em execução: `docker ps | grep kazami-agent`. Se estiver, confirme que o servidor consegue chegar ao endereço do hub e que nenhuma firewall bloqueia a porta de receção.

Depois, veja o que diz o próprio agente: `docker logs kazami-agent`. A causa está lá: a chave está errada, o endereço não está acessível ou o host foi removido do Kazami.

### Porque não chegou uma notificação?

Há três coisas a verificar: se o alerta está mesmo **disparado** e não **pendente**; se não há um **Silêncio** ativo para ele; e se a rota em **Alertas → Notificações** leva ao canal certo. O botão **Testar** do canal mostra se as mensagens chegam.

### Como atualizar o Kazami?

O hub avisa quando há uma versão nova em **Definições → Geral**. O que fazer a seguir está em [Instalar e atualizar o hub](install#atualizar).

### Durante quanto tempo são guardados os dados?

Durante o prazo definido em **Definições → Dados e backups → Retenção**. Um projeto pode ter o seu próprio prazo de retenção. Se a redução de métricas antigas estiver ativa, um gráfico de vários meses mostra médias em vez de todos os pontos: um aviso por baixo do gráfico indica-o.

### Como mudar o idioma da interface?

**Definições → Geral → Idioma**. A página é recarregada no idioma escolhido.

### Como ativar o tema escuro?

Clique no nome, em baixo à esquerda, e escolha **Escuro**. **Sistema** segue o tema do computador. A escolha fica guardada neste navegador; noutro, é preciso fazê-la de novo.

### Onde se muda a palavra-passe ou se ativa o segundo fator?

No **Perfil**: menu da conta, em baixo à esquerda → **Perfil**.
