---
title: Verificações e página de estado
description: Como vigiar se os sites e as portas respondem e como mostrá-lo aos clientes.
---

## O que fazem as verificações

Uma verificação consulta um endereço a cada meio minuto e deteta quando ele deixa de responder. A secção **Verificações** mostra todos os endereços ao mesmo tempo: o estado, os últimos 30 dias, o tempo de resposta e quanto falta para o certificado expirar.

| Tipo | O que verifica | Exemplo de endereço |
| --- | --- | --- |
| **Site** | A página responde com um código válido e contém o texto pretendido | `https://shop.example.com` |
| **Porta** | É possível ligar à porta | `mail.example.com:993` |
| **Ping** | O endereço responde ao ping | `10.0.0.1` |
| **DNS** | Existe um registo com o valor pretendido | `shop.example.com` |

![A secção «Verificações»](checks.jpg)

## Adicionar uma verificação

1. Prima **Verificações → Adicionar verificação**, escolha o tipo e introduza o endereço.
2. Prima **Testar**: o hub consulta logo o endereço e mostra o resultado.
3. Prima **Adicionar**. Tudo o resto pode ficar como está.

Num site, são válidos os códigos de 200 a 399. Outros códigos e um texto que tenha de estar na página definem-se em **Mais**. A ligação a uma porta pode ser encriptada; nesse caso, o Kazami também vigia o certificado.

Uma falha isolada ainda não quer dizer nada: o endereço é consultado de novo dois segundos depois e só uma segunda recusa seguida conta como falha.

> **Dica.** Quem adiciona verificações são os administradores do projeto e da organização. São visíveis para todos os que podem ver os hosts do projeto.

## Quem verifica

- **O hub** vê o que os visitantes veem, se estiver noutro servidor.
- **Um host** é o agente num servidor próprio. Vê os endereços da sua rede: um painel de administração, uma base de dados, um router. Não é preciso abri-los ao exterior.

O agente verifica endereços na internet, no seu próprio servidor e nas redes a que o servidor está ligado. O proprietário do servidor autoriza outras redes privadas com a variável `KAZAMI_CHECKS_ALLOW`, por exemplo `10.0.5.0/24,10.0.7.3`. O valor `off` proíbe todas as verificações a partir deste servidor. No servidor com o hub, acrescente esta linha a `/opt/kazami/.env` e execute aí `docker compose up -d`.

Quando o agente não comunica, a verificação mostra **sem dados** e não uma falha: o site pode estar bem. Para o host que não comunica há um alerta próprio.

## A página de uma verificação

- **Disponibilidade e tempo de resposta** no período escolhido. A linha tracejada é a mesma hora do dia anterior.
- **De que é composto**, no caso de um site: DNS, ligação, TLS, espera e transferência. Mostra o que é lento, a rede ou o próprio programa.
- **Disponibilidade por dia** nos últimos 90 dias. A percentagem é calculada sobre as verificações feitas. Os dias em pausa e os dias sem dados não contam.
- **Quando esteve em baixo**: a causa, o início e a duração de cada falha.

Prima **Pausar** durante uma manutenção: a verificação não estraga as estatísticas nem envia alertas.

## Alertas

Todas as organizações já têm duas regras: **O endereço não responde** e **O certificado expira em breve**. A primeira avisa de uma falha dentro de um minuto. A segunda avisa com duas semanas de antecedência ou, se o certificado tiver um prazo curto, quando faltar um quarto desse prazo. Podem ser alteradas como [as outras regras](alerts).

Os números das verificações são métricas normais, por isso é possível adicioná-los a um dashboard:

| Métrica | O que significa |
| --- | --- |
| `probe_success` | 1 — o endereço responde, 0 — não responde |
| `probe_duration_seconds` | Quanto tempo demorou a responder |
| `probe_http_duration_seconds` | O mesmo por partes, na etiqueta `phase` |
| `probe_http_status_code` | O código da resposta |
| `probe_ssl_earliest_cert_expiry` | Quando expira o certificado |

Todas têm as etiquetas `check` (o nome), `target` (o endereço), `kind`, `from` (quem verifica) e `project`.

## A página de estado

É uma página aberta a clientes e colegas: não precisam de iniciar sessão no Kazami. Cria-se em **Verificações → Páginas de estado**: escolha as verificações e dê-lhes nomes claros.

A página mostra o que funciona agora, a disponibilidade por dia e as falhas dos últimos 30 dias. **Não** mostra endereços, causas de falhas, projetos nem hosts. Atualiza-se sozinha uma vez por minuto.

O endereço da página é `/status/` seguido do nome definido. Uma página oculta não abre, nem mesmo com a ligação. Estas páginas são criadas pelos administradores da organização.

> **Importante.** É o próprio hub que disponibiliza a página. Se o hub estiver em baixo, a página também não abre, por isso convém ter o hub separado daquilo que vigia.

## Desativar completamente as verificações

Se as verificações não fizerem falta, o proprietário do hub desativa-as em **Definições → Dados e backups → Funcionalidades**, para todas as organizações ao mesmo tempo. A partir daí:

- o hub e os agentes deixam de consultar os endereços;
- desaparecem a secção **Verificações**, as regras predefinidas e os resultados na pesquisa;
- os alertas abertos das verificações fecham-se sem mensagem de recuperação: ninguém sabe se o endereço responde;
- a página de estado indica que está desativada.

As definições das verificações e das páginas e o histórico são mantidos. Quando as verificações voltarem a ser ativadas, os gráficos terão um intervalo vazio nesse período.

## Se uma verificação não funcionar

| O que indica | O que fazer |
| --- | --- |
| **Não é permitido verificar este endereço** | O endereço está numa rede privada a que o servidor não está ligado. Autorize-a em `KAZAMI_CHECKS_ALLOW` |
| **O sistema não permite ping** | Execute `sysctl -w net.ipv4.ping_group_range="0 2147483647"` no servidor |
| **O agente precisa de ser atualizado** | As verificações precisam de um agente da versão nova, ver [atualizar](install) |
| **O certificado foi assinado por uma autoridade desconhecida** | Para um certificado próprio, ative **Não verificar quem assinou o certificado** |
