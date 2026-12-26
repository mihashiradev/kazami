---
title: Clusters
description: O Docker Swarm e o Kubernetes no seu todo. Servidores, serviços, quantos contentores são precisos e porque faltam alguns.
---

O agente de um servidor só vê os seus próprios contentores. A secção **Clusters** acrescenta o que o próprio cluster sabe: que servidores lhe pertencem, de quantos contentores precisa cada serviço e o que não arranca. O Kazami conhece o **Docker Swarm** e o **Kubernetes**: o normal, o k3s, o RKE2 e os das clouds.

## Ativar

Os clusters estão desativados até alguém os pedir. O proprietário do hub ativa-os no assistente de configuração ou, mais tarde, em **Definições → Dados e backups**, no bloco **Funcionalidades**. A secção **Clusters** aparece no menu.

Enquanto estiverem desativados, os agentes não consultam nada sobre o cluster, e os hosts e os serviços do cluster aparecem como habitualmente.

## Ligar o Docker Swarm

- **Os agentes já estão nos servidores.** Não há nada a fazer: o cluster aparece dentro de um minuto. Basta um agente em, pelo menos, um manager.
- **Ainda não há agentes.** Prima **Ligar um cluster** e execute o comando num manager. O Swarm instala o agente em todos os servidores, incluindo os que entrarem mais tarde.

> O agente só lê. A descrição de um serviço tem variáveis de ambiente, que podem conter palavras-passe: o agente descarta-as e nunca as envia ao hub.

### Se o cluster não aparecer

Só os managers conhecem o Swarm. Se houver agentes apenas nos workers, a página indica-o e mostra em quais. Instale o agente em qualquer manager.

Se houver agentes em vários managers, um deles informa sobre o cluster. Quando deixa de comunicar, o hub passa a perguntar a outro dentro de um ou dois minutos.

## Ligar o Kubernetes

Aqui trabalham duas partes do mesmo agente: um pod em cada nó e mais um, `kazami-cluster`, que informa sobre o cluster no seu todo.

Abra **Clusters → Ligar um cluster → Kubernetes**, escolha um projeto e onde corre o cluster, e execute o comando onde o `kubectl` está configurado. A janela espera pelos primeiros dados e abre a página do cluster, normalmente em menos de um minuto.

- **Helm** é um só comando, que também serve para atualizar o agente. Todas as definições estão em [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** faz o mesmo sem o Helm: um ficheiro pronto e a chave num Secret.

> O agente só lê. Não tem acesso a Secrets nem a ConfigMaps, não pode executar comandos em pods e não altera nada. Descarta as variáveis e os argumentos dos pods e nunca os envia ao hub.

O agente de um nó precisa das pastas do servidor: é delas que tira as métricas e os logs. Se o cluster não permitir isso aos pods, autorize-o para o namespace `kazami`: o comando está na mesma janela.

- **GKE Autopilot, EKS Fargate.** Não deixam ninguém instalar nada nos nós, por isso só funciona o `kazami-cluster`. São visíveis o estado, os eventos e as causas, mas não a carga dos nós nem os logs dos pods.
- **OpenShift.** Escolha-o na janela: o chart acrescenta a permissão de que precisa.

### O que é diferente do Swarm

- **Nomes dos contentores.** Os nomes dos pods são aleatórios, por isso um contentor tem o número do seu lugar: `shop_api.1`. Um pod novo ocupa o lugar do anterior e os gráficos continuam. O nome do pod está na página do contentor e nos logs, onde é possível procurar por ele.
- **Os avisos do Kubernetes** ficam guardados nos logs, com o tipo de origem **Kubernetes**. O próprio cluster só se lembra deles durante cerca de uma hora.
- **Uma atualização está bloqueada.** Se a nova versão não arranca e a anterior funciona, a página indica-o.
- **Os volumes** mostram a sua ocupação. **As tarefas agendadas** mostram como terminou a última execução.
- **A etiqueta `cluster`** está em todas as métricas dos nós e dos pods.
- Não é possível iniciar nem parar contentores a partir do Kazami: no Kubernetes, é o próprio cluster que decide isso.

### Se faltar alguma coisa

- **«Ainda não chegaram dados sobre o cluster no seu todo»**: verifique o pod `kazami-cluster` no namespace `kazami`.
- **«O cluster não deixa o agente ler»**: a role `kazami-cluster` perdeu direitos. Execute de novo o comando da janela.
- **«Outro agente fora do Kubernetes monitoriza o nó»**: ainda há no servidor um agente em Docker. Remova-o; caso contrário, os dados chegam em duplicado.
- **Os contentores não têm gráficos**: o agente do nó não consegue consultar o kubelet. A causa está na página do host.

## A página de um cluster

No topo está o estado numa frase: «A funcionar, mas 2 serviços estão incompletos». Mais abaixo:

- **O que não arranca**: o serviço, a causa e quantos contentores faltam.
- **Resumo**: os servidores, o número necessário de contentores, os que estão em execução e a carga dos servidores num eixo de tempo comum. Ao lado estão os eventos do cluster nos últimos 30 dias.
- **Servidores**: função, estado, carga. Um servidor em manutenção está assinalado.
- **Serviços**: quantos contentores estão em execução, dos que são necessários. Um serviço sem nenhum contentor também está aqui.
- **Volumes**: de que volumes precisam os serviços e onde correm esses serviços.

| Causa | O que verificar |
| --- | --- |
| Nenhum servidor adequado | Se há memória e núcleos suficientes, se as regras de colocação não são demasiado restritivas |
| Não é possível transferir a imagem | O nome e a tag da imagem, o acesso ao registry a partir dos servidores |
| Falha ao arrancar | As últimas linhas dos logs do serviço, o código de saída |
| O healthcheck falha | O próprio healthcheck e o tempo de que o programa precisa para arrancar |
| Não arranca | Os volumes, as portas e as redes na descrição do serviço |

A página de um serviço passa a mostrar «2 de 3 necessários em execução» e a de um host, a sua função no cluster. É possível filtrar as listas de hosts e de serviços por cluster.

## Alertas

As regras já existem desde o início, uma para cada tipo de problema. A mensagem traz a causa, o código de saída e a última linha que o programa escreveu:

- **Nenhum servidor para um serviço** há mais de dois minutos.
- **Um contentor está sempre a falhar**: três falhas em 10 minutos.
- **Um serviço está incompleto** há mais de cinco minutos. Uma atualização normal demora menos.
- **Não é possível transferir uma imagem** há mais de dois minutos.
- **Uma atualização está bloqueada**: a nova versão não arranca há mais de cinco minutos e a anterior funciona.
- **Um volume está a encher**: mais de 90% ocupado há mais de cinco minutos. Um volume no disco de um nó não conta: desse trata a regra dos discos.
- **Uma tarefa falhou**: a última execução terminou com um erro.
- **Um servidor de um cluster não responde** há mais de dois minutos. Se o seu agente também não comunicar, há um só alerta, sobre o host.

Um problema dá um só alerta: se um pod reinicia muitas vezes ou falha a probe, não há um alerta à parte a dizer que o serviço está incompleto.

Um servidor retirado do cluster e desligado não é um incidente: sai da lista de hosts sem alerta. Quando voltar a ser ligado, reaparece sozinho com todo o histórico.

As regras e os gráficos próprios podem usar as métricas `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` e `cluster_node_ready` com as etiquetas `cluster`, `namespace` e `service`.

## Kazami AI

As perguntas fazem-se em linguagem corrente: «porque não arranca o api em produção?». O assistente vê o estado do cluster, as causas, os volumes, as tarefas e os eventos, na medida em que o próprio utilizador os pode ver.

## Nome e remoção

O primeiro cluster chama-se `swarm` ou `kubernetes`. O nome muda-se no menu da sua página: as métricas e os alertas continuam com o novo nome.

É possível remover um cluster que não envia dados há algum tempo. Os hosts, os serviços e as métricas ficam.
