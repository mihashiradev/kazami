---
title: Hosts, serviços e contentores
description: Como adicionar um servidor e onde encontrar os seus gráficos, programas, contentores e logs.
---

## Lista de hosts

**Hosts** mostra todas as máquinas com o agente. No topo vê-se quantos hosts estão online e quantos estão offline.

![Lista de hosts em cartões](hosts.jpg)

- **Cartões**, **Tabela** ou **Mapa** — três vistas da mesma lista. No mapa, cada host é um quadrado cuja cor depende da métrica escolhida.
- Filtros: por projeto, **Requerem atenção**, **Offline**. A pesquisa procura no nome, no SO, no IP e nas tags.
- Um host requer atenção se não comunicar ou se algum dos seus contentores tiver problemas.

A lista atualiza-se sozinha: um contentor que falhou aparece em poucos segundos. Um host está **offline** quando o agente não envia nada há 90 segundos.

## Adicionar um host

O botão **Adicionar host** abre um assistente de quatro passos.

1. **Método.** `docker run` — um único comando no servidor. **Docker Compose** — um serviço para o ficheiro compose. **Origem OTLP própria** — se já houver um OpenTelemetry Collector ou um SDK.
2. **Detalhes.** O nome do host (normalmente igual ao hostname) e o projeto.
3. **Instalar.** Copie o comando e execute-o no servidor. A chave de receção já está preenchida.
4. **Verificar.** O Kazami espera pelos primeiros dados do agente e avisa quando o host aparecer.

![Assistente para adicionar um host](add-host.jpg)

> **Importante.** O agente precisa de acesso ao socket do Docker para ver os contentores. Se um host não tiver contentores, não é preciso dar este acesso: as métricas do sistema chegam na mesma.

### O que faz o agente

- **Só lê.** O agente acede aos discos do servidor sem direito de escrita e, ao Docker, só faz consultas. Só inicia e para contentores se isso for [autorizado](#controlo-de-contentores) no próprio servidor.
- **Não espera nada de fora.** É o agente que envia os dados ao hub, por isso não é preciso abrir portas no servidor.
- **Guarda os dados enquanto não há ligação.** Se o hub estiver indisponível, o agente escreve os dados no disco (até 256 MB) e envia-os quando a ligação voltar. É para isso que serve o volume `kazami-agent` no comando, por isso não deve ser removido.

Um disco ligado depois de o agente arrancar aparece nos gráficos após `docker restart kazami-agent`.

### Definições do agente

São variáveis de ambiente no comando. Só as duas primeiras são obrigatórias.

| Variável | Significado |
| --- | --- |
| `KAZAMI_HUB` | Endereço do hub |
| `KAZAMI_TOKEN` | A chave do assistente |
| `KAZAMI_HOSTNAME` | Nome do host no Kazami; sem ela, é usado o hostname do servidor |
| `KAZAMI_TAGS` | Tags separadas por vírgulas, até oito |
| `KAZAMI_PROJECT` | Nome curto do projeto, se a chave não tiver nenhum |
| `KAZAMI_BUFFER_MB` | Quanto espaço em disco usar enquanto o hub estiver indisponível, 256 por predefinição |
| `KAZAMI_CA_FILE` | Ficheiro com o certificado de uma autoridade própria, se o hub usar uma |
| `KAZAMI_HUB_PIN` | Impressão digital da chave de um hub que assinou o seu próprio certificado |
| `KAZAMI_ACTIONS` | `true` permite iniciar, parar e reiniciar contentores deste servidor, ver abaixo |
| `KAZAMI_DOCKER_SOCKET` | Onde está o Docker ou o Podman, `/var/run/docker.sock` por predefinição |
| `KAZAMI_SCRAPE_ALLOW` | De onde mais o agente pode recolher métricas, por exemplo `10.0.5.0/24,10.0.7.3`. Por predefinição, só do seu próprio servidor. `off` proíbe qualquer recolha |
| `KAZAMI_LOGS_ALLOW` | Outras pastas onde o agente pode ler ficheiros de logs, por exemplo `/srv/shop/logs,/opt/app/logs`. Por predefinição, só `/var/log`. `off` proíbe a leitura de ficheiros |
| `KAZAMI_CHECKS_ALLOW` | Em que outras redes privadas o agente pode [verificar endereços](checks#quem-verifica), por exemplo `10.0.5.0/24`. `off` proíbe as verificações |
| `KAZAMI_PROCESSES` | O que recolher sobre os [processos](#processos): `on`, a predefinição, são os nomes dos programas; `args` inclui também os argumentos; `off` não recolhe nada |
| `KAZAMI_SMART` | `true` consulta o estado dos discos. Exige mais direitos, ver abaixo |
| `KAZAMI_WATCH_…` | Quem este agente avisa [se o próprio hub falhar](alerts#se-o-próprio-hub-falhar) |
| `KAZAMI_HUB_CONNECT` | Onde ligar em vez do endereço do hub, por exemplo `127.0.0.1:443` para um agente ao lado do hub |

### Um servidor sem Docker

O agente é um só programa, por isso também pode correr como serviço systemd. Coloque `kazami-agent` em `/usr/local/bin` e o ficheiro de serviço já pronto `kazami-agent.service` em `/etc/systemd/system`, e escreva o endereço do hub e a chave em `/etc/kazami-agent.env`. Depois execute `systemctl enable --now kazami-agent`.

### Podman

O agente vê os contentores do Podman 4 ou posterior tal como os do Docker. Primeiro, ative no servidor o socket do Podman e o arranque dos contentores depois de reiniciar:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Depois, pegue no comando do assistente, substitua `docker run` por `sudo podman run` e as linhas `--restart` e `docker.sock` por estas:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

A linha `label=disable` é necessária onde houver SELinux: sem ela, o agente não consegue aceder ao socket. Se o agente correr como serviço systemd, basta `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` em `/etc/kazami-agent.env`.

**Contentores de um utilizador comum.** Cada utilizador tem o seu próprio Podman e o agente só consulta um. Execute `systemctl --user enable --now podman.socket` com esse utilizador, monte o socket `/run/user/1000/podman/podman.sock` (com o número do utilizador em vez de 1000) e acrescente `--cap-add DAC_OVERRIDE` ao comando: sem este direito, não é possível abrir o socket de outro utilizador.

### Estado dos discos

O agente vê logo os arrays mdraid e os pools ZFS: se um array perdeu um disco e se há uma reconstrução em curso. Para perguntar ao próprio disco como está (SMART), precisa de mais direitos, por isso esta opção está desativada por predefinição.

- **Um host novo** — ative **Estado dos discos (SMART)** no assistente.
- **O servidor com o hub** — execute de novo o script de instalação com `--smart`.
- **O agente já está em execução** — remova o contentor e execute o mesmo comando com as linhas abaixo. A chave e o volume mantêm-se.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Para o serviço systemd, acrescente `KAZAMI_SMART=true` a `/etc/kazami-agent.env`, execute `systemctl edit kazami-agent`, escreva as linhas abaixo e reinicie o serviço:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Importante.** `SYS_ADMIN` é um direito amplo, próximo do de um administrador do sistema. O agente só o usa para ler, mas, se isso for demasiado, deixe o SMART desativado: os arrays e os pools são visíveis sem ele.

O agente consulta os discos a cada 10 minutos e não acorda os que estão em suspensão. Enquanto um disco estiver em suspensão, é mostrada a última resposta. Com o SMART aparecem também o espaço e os erros dos pools ZFS.

Os discos SAS e os discos atrás de um controlador RAID de hardware não são visíveis. Os discos virtuais não têm dados de estado.

### Placas gráficas

- **AMD e Intel** funcionam sem configuração. Na Intel, a utilização é a parte do tempo em que a placa não esteve em suspensão.
- **NVIDIA** precisa do controlador e do NVIDIA Container Toolkit. Ative **Placa gráfica NVIDIA** no assistente ou acrescente `--gpus all` ao comando. O serviço systemd só precisa do controlador, com o programa `nvidia-smi`.

O agente não acorda uma placa em suspensão: a sua utilização é zero.

## Página do host

Um host aberto a partir da lista mostra todas as suas métricas: CPU, memória, disco, rede, load average e temperatura. Se o servidor os tiver, também placas gráficas, ventoinhas e bateria. O período dos gráficos escolhe-se no topo da página (1 h, 6 h, 24 h, 7 d); os dados atualizam-se sozinhos.

![Página do host: gráficos e eventos](host.jpg)

Ao arrastar sobre qualquer gráfico, seleciona-se um intervalo, que fica realçado em todos os gráficos. O botão **Logs deste intervalo** abre os logs do host exatamente nesse período.

O botão **Ampliar** mostra só esse intervalo.

Os gráficos estão uns por baixo dos outros, com um eixo de tempo comum: ao passar o rato por um deles, vê-se o que se passava nos outros no mesmo momento. A linha tracejada é a mesma hora do dia anterior ou, em períodos superiores a um dia, da semana anterior. Se o host deixou de comunicar, esse tempo fica realçado a vermelho em todos os gráficos.

À direita dos gráficos estão os eventos do host, os contentores que mais o ocupam, o estado dos discos, os logs recolhidos e os dados do servidor.

### Processos

Por baixo dos gráficos de CPU e memória vê-se que programas ocuparam o servidor. Arraste sobre um pico e a lista mostra quem o causou, mesmo que tenha sido na noite passada. Sem seleção, mostra os últimos cinco minutos.

- **Uma linha é um programa.** Vinte processos `php-fpm` num contentor são uma só linha com o número 20.
- **Ao lado do nome** está o contentor, com uma ligação, ou a unidade do systemd.
- **CPU** é a média no intervalo escolhido; 100% é um núcleo. **Memória** é o máximo nesse intervalo; o que os processos de um programa partilham conta uma só vez.
- **Só os que se notam.** O agente envia os dez primeiros por CPU e os dez primeiros por memória, a partir de 1% de um núcleo ou de 50 MB. Um programa que não esteja na lista pode, ainda assim, estar no servidor.
- **Os processos curtos**, como os passos de uma compilação, aparecem como carga do programa que os iniciou.

A página de um contentor tem a mesma lista se nele correr mais do que um programa. Para os dashboards há as métricas predefinidas **CPU dos processos** e **Memória dos processos**, e também é possível perguntar ao Kazami AI: «o que ocupou o db-01 às três da manhã?».

Por predefinição, o agente só envia os nomes dos programas, porque os argumentos podem conter palavras-passe. Se os argumentos forem precisos, defina `KAZAMI_PROCESSES=args` no próprio servidor. Antes de enviar, o agente oculta o que parece uma palavra-passe, mas ninguém consegue reconhecer todos os segredos. `KAZAMI_PROCESSES=off` desativa esta recolha. Nada disto pode ser alterado a partir do hub.

O kernel só revela quanto os processos leem e escrevem nos discos com o direito `SYS_PTRACE`: acrescente `--cap-add SYS_PTRACE` ao comando do agente. Este direito permite ler a memória de qualquer programa do servidor, por isso não deve ser dado sem necessidade.

### Logs de ficheiros

Um programa escreve os logs num ficheiro e não no stdout de um contentor? O agente também os lê.

1. Prima **Configurar** no cartão **Logs** da página do host.
2. Escolha um dos ficheiros que o agente encontrou ou prima **Adicionar ficheiro** e introduza o caminho completo. Pode conter `*` e `?`: `/var/log/nginx/*.log`.
3. Verifique o nome: é com ele que as linhas aparecem em **Logs**. Se for o nome de um serviço sem contentor, as linhas aparecem também na página desse serviço.
4. Guarde. Meio minuto depois, vê-se ao lado do ficheiro se o agente o está a ler e, se não, porquê.

Nos ficheiros do nginx, do Postgres e do MySQL, o Kazami reconhece logo os campos: é possível procurar `status:>=500` ou contar linhas por `path`. É o interruptor por baixo do ficheiro, que só é preciso ativar uma vez.

- **As linhas antigas** não são enviadas: só a última hora e, a partir daí, tudo o que for novo.
- **A rotação** não perde linhas. Com `copytruncate`, não comprima logo a cópia (`delaycompress`): é nela que o agente lê as últimas linhas. Depois de reiniciar, continua no mesmo ponto.
- **Os registos de várias linhas**, como um erro com a stack trace, chegam como uma só linha.
- **Os ficheiros comprimidos** (`.gz`) e os ficheiros binários não são lidos.
- Um host pode ter até 20 caminhos e 100 ficheiros.

**Outras pastas.** O agente só lê `/var/log`: de outro modo, quem conseguisse entrar no hub poderia ler qualquer ficheiro do servidor. As outras pastas são autorizadas pelo proprietário do servidor, no próprio servidor:

- **Um host novo** — indique-as em **Pastas com logs** no assistente.
- **O servidor com o hub** — acrescente a linha `KAZAMI_LOGS_ALLOW=/srv/shop/logs` a `/opt/kazami/.env` e execute aí `docker compose up -d`.
- **Um agente já em execução** — remova o contentor e execute o mesmo comando com `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. A chave e o volume mantêm-se.

O agente não abre uma ligação simbólica que aponte para fora de uma pasta autorizada.

### Discos e RAID

A secção aparece quando o agente tem dados de discos, arrays RAID ou pools ZFS. O que requer atenção vem primeiro.

| Estado | O que significa | O que fazer |
| --- | --- | --- |
| **em bom estado** | Está tudo bem | — |
| **sem redundância** | O array ou o pool funciona, mas não resiste a outra falha, ou o pool tem erros | Substituir o disco que falhou |
| **prestes a falhar** | O próprio disco indica que está na altura de o substituir | Verificar o backup e substituir o disco |
| **avariado** | O array ou o pool parou | Recuperar os dados |
| **sem informação** | O disco não indica o seu estado | — |

Os setores à espera de substituição e os setores ilegíveis são mau sinal, mesmo que o disco se considere em bom estado.

### Mover ou remover um host

O botão **Gerir**, no topo da página, está disponível para quem pode alterar hosts.

- **Projeto do host.** Os dados novos vão para o projeto escolhido, os gráficos antigos ficam no anterior. A escolha feita aqui prevalece sobre a chave do agente: a chave só decide na primeira ligação.
- **Remover host.** O host sai das listas e o agente deixa de enviar dados. As métricas já recolhidas ficam até ao fim da retenção.

Se `KAZAMI_HOSTNAME` mudar, o host continua a ser o mesmo e as ligações antigas continuam a funcionar. Nos gráficos, os dados com o nome antigo ficam à parte.

## Serviços

Um **serviço** é um programa, como uma API ou uma base de dados, tenha os contentores que tiver. Não é preciso configurar nada, o Kazami encontra os serviços sozinho:

- **Docker Compose e Podman** — um serviço do ficheiro compose. Vários contentores seus no mesmo servidor são um só serviço.
- **Docker Swarm** — um serviço de uma stack com os seus contentores em todos os servidores.
- **Um contentor sem Compose** — um serviço com o nome do contentor.
- **OTLP** — um programa que envia as próprias métricas, logs e traces, identificado pelo seu `service.name`.

A página de um serviço mostra os pedidos, a carga de todos os contentores e os logs num eixo de tempo comum. Os pedidos, os erros e o tempo de resposta aparecem se o programa enviar traces ou métricas HTTP por OTLP. Por baixo dos gráficos estão os erros frequentes dos logs; à direita, os eventos, os hosts, os contentores e as origens dos dados. **«2 de 3 contentores em execução»** conta os contentores que o Kazami encontrou: um contentor removido sai dos dois números.

### Métricas de bases de dados e do nginx

O Kazami reconhece o **PostgreSQL**, o **MySQL** e o MariaDB, o **Redis** e o Valkey, e o **nginx** pela imagem do contentor. Para eles há gráficos e regras predefinidos: ligações, consultas, acertos na cache, memória, tamanho das bases de dados.

1. Abra o serviço e prima **Ligar métricas**.
2. Execute o comando apresentado. Cria um utilizador que só pode ler estatísticas, com uma palavra-passe já gerada. No caso do nginx, é um bloco de configuração.
3. Prima **Verificar**. Se algo estiver mal, o Kazami explica o quê: sem ligação, palavra-passe errada, falta de direitos.
4. Prima **Mostrar os gráficos**. As regras predefinidas são ativadas ao mesmo tempo. Cada uma abrange todos os programas deste tipo no projeto.

Não é preciso instalar nada: quem lê a base de dados é o agente do mesmo host. Também não é preciso publicar a porta.

- **Um programa sem contentor.** Em **Serviços**, prima **Adicionar serviço** e escolha o programa e o host.
- **Uma imagem própria.** Se o Kazami não reconheceu o programa, prima o tipo por baixo do nome do serviço e escolha o certo. A etiqueta do contentor `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) faz o mesmo.
- **Já existe um exporter.** Na janela, prima **As métricas já são recolhidas por um exporter?** e escolha a sua origem.
- **Gráficos próprios.** **Copiar para dashboards** cria uma cópia da página que pode ser alterada. A página em si atualiza-se com o Kazami.

#### Onde fica guardada a palavra-passe

Normalmente, o hub guarda a palavra-passe encriptada. Se isso não for aceitável, escolha **Num ficheiro no host**: coloque a palavra-passe num ficheiro em `/etc/kazami/secrets` e indique ao Kazami só o nome do ficheiro. O agente lê-a e nunca a envia ao hub. Quando a palavra-passe mudar, basta corrigir o ficheiro.

#### O que o agente pode fazer

- O PostgreSQL, o MySQL e o Redis são lidos por exporters do Prometheus. Já estão na imagem do agente e só correm enquanto houver uma base de dados destas ligada. Se o agente correr como serviço systemd, descompacte o arquivo `kazami-exporters` da mesma versão em `/usr/local/lib/kazami-agent`.
- Um exporter não recebe os direitos do agente: não tem acesso aos ficheiros do servidor nem ao Docker. Para isso é preciso o Linux 5.13 ou posterior. Em kernels anteriores ao 6.7, as suas ligações de saída não ficam limitadas à porta da base de dados.
- Não há estatísticas por tabela: numa base de dados grande, seriam dezenas de milhares de séries. Se forem precisas, execute um postgres_exporter próprio e ligue-o como origem.
- Para usar uma compilação própria de um exporter, indique-a no servidor: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, e também `MYSQL` e `REDIS`. Tem de ser um binário estático.

### Um serviço em vários servidores

O mesmo ficheiro compose em dois servidores aparece no Kazami como dois serviços: na maioria dos casos, são programas diferentes. Se for um só programa, clique em **Juntar** na página do serviço, e a carga e os gráficos passam a ser comuns. **Separar por host** desfaz a junção. As ligações antigas funcionam nos dois casos. Os serviços do Swarm juntam-se sozinhos.

### Associar dados OTLP aos contentores

Se um programa enviar o id do seu contentor (o atributo `container.id`, que muitos SDK acrescentam), o Kazami mostra sozinho esses dados na página do serviço. Caso contrário, abra o serviço do programa, clique em **Escolher os contentores** e indique o certo. O ícone ao lado de uma origem desfaz a associação. A escolha manual prevalece sobre a automática.

### Serviços ou contentores no menu

O menu à esquerda mostra uma das duas listas; a outra fica no separador ao lado. A escolha faz-se em **Definições → Geral → Serviços e contentores**, para toda a organização. As organizações novas começam com **Serviços**. Se cada programa tiver um só contentor, **Contentores** é mais prático.

## Contentores

Ao fundo da página do host estão os seus contentores com as métricas principais. A lista de todos os hosts está em **Contentores**.

Estados de um contentor:

| Estado | O que significa |
| --- | --- |
| **Em execução** | Está tudo bem. |
| **Unhealthy** | O contentor está em execução, mas o healthcheck falha. |
| **Ciclo de reinícios** | O contentor falha e reinicia repetidamente. |
| **Com falha** | O contentor parou com um erro. |
| **Parado** | O contentor terminou sem erros ou foi parado manualmente. |
| **Offline** | O agente do host não responde, por isso o estado é desconhecido. |

Um ciclo de reinícios são três ou mais reinícios em 10 minutos. A coluna **Reinícios** mostra quantos houve na última hora.

Um contentor que falhou indica porquê: o código de saída, a falta de memória e a última linha que escreveu. Se essa linha não puder ser mostrada, atribua ao contentor a etiqueta `kazami.logs=false`.

Um contentor removido sai logo das listas. Um que falhou e foi removido fica mais um dia, para não passar despercebido.

Clique num contentor para ver os detalhes, os gráficos, os logs e os **Eventos**: arranques, falhas e reinícios dos últimos 30 dias. Se um contentor estiver a falhar neste momento, o tempo desde o início da falha fica realçado em todos os gráficos.

### Controlo de contentores

Na página de um contentor é possível **iniciar**, **parar** e **reiniciar** o contentor. Isto está desativado por predefinição: a permissão é dada no próprio servidor e ninguém a pode ativar a partir do Kazami, nem mesmo o proprietário.

- **Um host novo**: ative **Permitir controlo** no assistente.
- **O servidor com o hub**: execute de novo o script de instalação com `--actions`.
- **O agente já está em execução**: remova o contentor do agente e execute o mesmo comando com `-e KAZAMI_ACTIONS=true`. A chave e o volume mantêm-se.

Os botões são visíveis para o proprietário, os administradores e quem tiver uma função com o direito **Controlo de contentores**. Um engenheiro não o tem por predefinição. Os tokens de API, o Kazami AI e os assistentes ligados por MCP não podem controlar contentores.

Parar e reiniciar exigem um segundo clique. Cada ação fica registada em **Auditoria**: quem fez o quê e quando e, se falhou, porquê. Se o agente não responder em 10 segundos, a ordem é anulada e já não será executada mais tarde.

Para proibir o controlo de um contentor, atribua-lhe a etiqueta `kazami.actions=false`. O hub e o agente já a têm. O Kazami não pode remover contentores, alterar as suas definições nem abrir um terminal neles.

> **Importante.** Com esta permissão, quem conseguir entrar no hub pode parar contentores no servidor. Ative-a só onde fizer mesmo falta e peça a todos que ativem o segundo fator.

### Docker Swarm

Instale um agente em cada servidor do cluster: cada agente só vê os contentores do seu próprio servidor. Não é preciso configurar nada.

- Um contentor tem o nome do seu lugar no serviço: `shop_api.2` é o segundo contentor do serviço `api` da stack `shop`. Quando o Swarm substitui um contentor por outro, o histórico e os gráficos continuam com o mesmo nome.
- Em **Contentores**, o agrupamento **Stack** reúne as stacks do Swarm e os projetos do Compose, e **Serviço** reúne todos os contentores de um serviço.
- O Swarm não reinicia um contentor que falhou, cria outro. O Kazami conta isso como um reinício, por isso um ciclo de reinícios também se vê aqui.
- Estes contentores não têm botões de controlo: o Swarm poria logo outro no lugar de um contentor parado. Altere o próprio serviço, por exemplo com `docker service update --force shop_api`.
- Para ver o cluster no seu todo, com os servidores, o número necessário de contentores e o que não arranca, ative os [clusters](clusters). Aí também se explica como ligar o Kubernetes.
