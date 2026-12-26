---
title: Definições e acessos
description: Utilizadores, funções, acesso por SSO, email, retenção de dados, backups e registo de auditoria.
---

As definições da organização estão disponíveis para os administradores e para o proprietário: **Definições**, ao fundo do menu à esquerda.

![Definições → Geral](settings.jpg)

## Geral

- **Organização** — nome, URL público do hub, email de contacto.
- **Idioma** — o idioma da interface. É uma definição pessoal e aplica-se só neste navegador.
- **Hora** — fuso horário, primeiro dia da semana, formato da hora.
- **Visão geral** — que vista da página inicial é mostrada.
- **Serviços e contentores** — qual das duas listas aparece no menu de toda a organização, ver [Hosts, serviços e contentores](hosts).
- **Servidor de email** — por ele são enviados os convites, as mensagens para repor a palavra-passe e as notificações. Guarde as definições e clique em **Enviar um email de teste**. Se o endereço do servidor mudar, é preciso introduzir a palavra-passe de novo.
- **Hub** — a versão e os endereços para agentes e programas. Os proprietários do hub também veem quanto espaço ocupam os dados e quanto está livre no disco, ficam a saber de versões novas e podem mudar o detalhe do registo. Como atualizar está em [Instalar e atualizar o hub](install).

## Utilizadores e funções

**Utilizadores → Convidar** — introduza os endereços de email e uma função. O convite chega por email.

Funções na organização:

| Função | O que pode fazer |
| --- | --- |
| **Proprietário** | Acesso total, incluindo eliminar a organização. |
| **Administrador** | Tudo, exceto a propriedade da organização. |
| **Engenheiro** | Hosts, dashboards, regras, resposta a alertas. Não pode controlar contentores. |
| **Observador** | Só pode ver gráficos, logs e alertas. |

Em **Funções e permissões** é possível criar uma função própria e escolher **Sem acesso**, **Ver** ou **Editar** para cada área.

## Acesso por SSO

**Acesso por SSO** liga o Keycloak, o Okta, o Google Workspace, o Azure AD e outros fornecedores por OIDC ou SAML. Depois de configurar, clique em **Testar** — o Kazami tenta iniciar sessão como utilizador de teste.

> **Importante.** É possível desativar o início de sessão com palavra-passe em **Segurança**, mas só depois de um teste de SSO bem-sucedido — de outro modo, ninguém conseguiria entrar.

## Segurança

Comprimento da palavra-passe, segundo fator obrigatório, duração da sessão e acesso por IP. É também aqui que se define durante quanto tempo guardar o registo de auditoria.

## Registo de auditoria

A página **Auditoria** mostra quem alterou o quê na organização, bem como os inícios de sessão, aceites e recusados. Os registos podem ser filtrados por pessoa, tema e período. Nas alterações de definições aparecem o valor antigo e o novo. **Transferir CSV** exporta o que foi filtrado.

## Dados

- **Retenção** — durante quantos dias guardar métricas, logs e traces. Um projeto pode ter o seu próprio prazo de retenção para métricas e logs.
- **Funcionalidades** — o que está ativo em todo o hub, para todas as suas organizações. Escolhe-se primeiro no assistente de configuração e altera-se aqui. Este bloco é visível para os proprietários da primeira organização criada.
  - **[Traces](data#traces)**. Quando estão desativados, a secção sai do menu e o hub recusa os traces dos programas. Os traces já guardados ficam até ao fim do prazo; **Eliminar agora** apaga-os de imediato.
  - **[Verificações de uptime](checks)**. Quando estão desativadas, ninguém consulta os endereços, e a secção, as regras predefinidas e as páginas de estado também ficam desativadas. As definições e o histórico são mantidos.
  - **[Clusters](clusters)**. Mostram o Docker Swarm e o Kubernetes no seu todo. Se forem desativados, a secção e as regras predefinidas desaparecem, e os hosts e os serviços aparecem como habitualmente.
- **Reduzir métricas antigas** — os pontos mais antigos do que o prazo escolhido são substituídos por médias de 5 minutos ou de uma hora. Os gráficos de vários meses abrem mais depressa e ocupam várias vezes menos espaço. Os máximos são guardados à parte, por isso `max_over_time` continua a mostrar os picos curtos.

Nas organizações novas, a redução está ativa ao fim de 7 dias, com um passo de 5 minutos. Nas organizações que já existiam antes da atualização, é preciso ativá-la manualmente.

> **Importante.** Depois da redução, não é possível recuperar os pontos originais. Por isso, o hub pede confirmação para a ativar e para escolher um prazo mais curto.

## Backups

Um backup é uma cópia de todo o hub: as definições, as métricas e os logs de todas as organizações. É gerido pelos proprietários da primeira organização criada.

1. Preencha **Armazenamento dos backups**: Amazon S3, Cloudflare R2 ou qualquer armazenamento compatível com S3 (MinIO, Backblaze B2, Wasabi e outros).
2. Clique em **Testar a ligação**. O hub verifica passo a passo o endpoint, as chaves, o bucket, a escrita, a leitura e a eliminação. Depois, clique em **Guardar**.
3. Ative **Fazer backups** e escolha a hora e quantas cópias guardar.

O hub só envia o que ainda não está no armazenamento, por isso o segundo backup e os seguintes são rápidos. Ainda assim, cada cópia é completa: para a restaurar não são precisas as outras. Se houver pouco espaço, escolha uma cópia sem logs ou só com as definições. Os traces só entram num backup com **Copiar os traces** ativo: são grandes e desatualizam-se depressa.

Se um backup falhar, o hub tenta de novo 15 minutos depois. Se voltar a falhar, os proprietários do hub recebem um email e aparece **Não há nenhum backup recente do hub** em **Alertas**.

> **Importante.** Os backups são encriptados com a `KAZAMI_SECRET_KEY` do ambiente do hub. Guarde uma cópia da chave fora do hub e longe dos backups. Sem ela, não é possível abri-los.

### Restaurar o hub

A máquina nova precisa da mesma chave, de acesso ao armazenamento e de um diretório de dados vazio:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Para o Amazon S3, use `--region` em vez de `--endpoint`. Depois, arranque o hub como habitualmente. Todos têm de iniciar sessão de novo. Se o hub antigo ainda estiver em execução, pare-o; caso contrário, ambos enviam notificações.

Opções úteis:

| Opção | O que faz |
| --- | --- |
| `--list` | Mostra que backups existem. |
| `--verify-only` | Transfere e verifica um backup sem alterar nada. |
| `--backup` | Usa o backup indicado em vez do último. |
| `--project acme/shop` | Recupera os dados de um projeto num hub parado. |

Convém verificar um backup com `--verify-only` pelo menos uma vez por mês.

### Backup sem S3

`kazami-hub backup --to /mnt/backup` copia o hub para um diretório, por exemplo noutro disco. Para isso, o hub tem de estar parado. Restaura-se com o mesmo comando: `kazami-hub restore --from /mnt/backup`.
