---
title: Instalar e atualizar o hub
description: Como instalar o hub, obter HTTPS, atualizar, mudar o hub para outra máquina e recuperar o acesso.
---

O hub é um só contentor. Não precisa de uma base de dados nem de outros serviços ao lado.

## O que é preciso

- Uma máquina Linux com Docker: amd64, arm64 ou armv7.
- As portas 80 e 443 livres. Para chegar ao hub a partir da internet, têm de estar também acessíveis do exterior.
- Um domínio que aponte para esta máquina. Também funciona sem domínio, ver [HTTPS sem proxy](#https-sem-proxy).

Os recursos dependem do número de hosts e da quantidade de métricas que os programas enviam:

| Carga | Processador | Memória | Disco por dia de dados |
| --- | --- | --- | --- |
| Até 50 hosts, 50 mil séries, 5 GB de logs por dia | 1 núcleo | 1 GB | cerca de 3 GB |
| Até 500 hosts, 1 milhão de séries, 50 GB de logs por dia | 8 núcleos | 16 GB | cerca de 30 GB |

Multiplique a última coluna pelo prazo de retenção. É preferível um SSD. As métricas antigas ocupam menos espaço quando são [reduzidas](settings#dados).

## Instalar com um comando

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

O script verifica o Docker e as portas, pergunta o endereço, cria a chave e arranca o hub e um agente para este mesmo servidor. No fim, mostra uma ligação com o código de instalação: abra-a, dê um nome à organização, deixe as funcionalidades necessárias e crie o proprietário. Os gráficos deste servidor aparecem de imediato.

Se faltar alguma coisa, o script indica o que fazer e não altera nada. As definições estão em `/opt/kazami` e os dados em volumes do Docker. Se a máquina só tiver um endereço interno, o script pergunta o externo a `api.ipify.org`; com `--address`, esse pedido não é feito.

> **Importante.** O script mostra a `KAZAMI_SECRET_KEY` uma única vez. Guarde uma cópia fora desta máquina: a chave encripta palavras-passe, tokens e backups, e sem ela não é possível lê-los.

| Opção | O que faz |
| --- | --- |
| `--address hub.example.com` | Define o endereço sem perguntar. |
| `--self-signed` | O hub assina ele próprio o seu certificado. Para uma rede sem internet. |
| `--no-agent` | Não monitorizar este servidor. |
| `--actions` | Permitir iniciar e parar contentores deste servidor a partir do Kazami, ver «Hosts, serviços e contentores». |
| `--smart` | Consultar o estado dos discos. O agente recebe mais direitos, ver «Hosts, serviços e contentores». |
| `--dir /srv/kazami` | Outro diretório para as definições. |
| `--yes` | Não perguntar nada. |

As opções vão depois de `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

O script não abre as portas de OTLP por gRPC nem de syslog: funcionam sem encriptação. Se forem precisas, crie `docker-compose.override.yml` em `/opt/kazami` e execute aí `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Instalar manualmente com Docker Compose

O Caddy arranca com o hub: obtém e renova o certificado sozinho.

1. Transfira `docker-compose.yml` e `Caddyfile` da pasta `deploy` do repositório e coloque-os no mesmo diretório.
2. Crie ao lado um ficheiro `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # cole o resultado de openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Arranque: `docker compose up -d`.
4. Execute `docker compose logs hub` e abra a ligação que está no registo: já inclui o código de instalação.

O código é válido durante 24 horas. `docker compose exec hub kazami-hub setup-code` emite um novo.

> **Importante.** Guarde uma cópia da `KAZAMI_SECRET_KEY` fora desta máquina. Encripta palavras-passe, tokens e backups. Sem a chave, não é possível lê-los.

## Instalar no Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

O hub corre como um só pod com um volume. A ligação para a primeira configuração está no seu registo; o Helm mostra o comando.

> O chart cria ele próprio a `KAZAMI_SECRET_KEY` e guarda-a num Secret. Guarde uma cópia noutro sítio: sem a chave, não é possível ler nem os dados nem os backups. O Helm mostra como obtê-la. Atualizar ou remover o chart não apaga a chave nem o volume.

Sem um Ingress, encaminhe o endereço para o serviço `kazami`, porta 80. As outras definições estão em [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Para que o Kazami monitorize o próprio cluster, é preciso [ligá-lo](clusters).

## HTTPS sem proxy

O hub consegue obter sozinho um certificado da Let's Encrypt, sem Caddy nem nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

O uso desta opção implica aceitar os termos da Let's Encrypt. A porta 80 é necessária para verificar o endereço e para redirecionar para HTTPS.

### Sem domínio

`KAZAMI_PUBLIC_URL` pode conter o endereço IP público do servidor: `https://203.0.113.7`. Para endereços IP, a Let's Encrypt emite certificados curtos, de 160 horas. O hub renova-os sozinho cerca de dois dias antes do fim, por isso a porta 80 tem de estar sempre aberta. Se uma renovação falhar, dispara um alerta do próprio hub.

### Numa rede doméstica

Uma autoridade pública não emite certificados para um endereço como `192.168.1.5` ou `nas.local`. Substitua `--tls-autocert` por `--tls-self-signed` e o hub assina ele próprio o certificado.

- **O navegador** avisa uma vez que não conhece este certificado.
- **Os agentes** reconhecem o hub pela impressão digital da sua chave. O assistente para adicionar um host inclui-a no comando e o agente não entrega dados a nenhum outro servidor. A renovação não altera a impressão digital. Para a ver: `docker exec kazami-hub kazami-hub tls-pin`.
- **Os programas** com OTLP e o Prometheus precisam do ficheiro do certificado. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` copia-o. O ficheiro é renovado a cada oito meses.

## Um proxy próprio

Encaminhe o proxy para a porta 8080 do hub e passe o cabeçalho `X-Forwarded-For`. Desative o buffering das respostas; caso contrário, os logs em direto e as respostas do Kazami AI chegam em blocos. No nginx, é `proxy_buffering off`.

O hub confia em `X-Forwarded-For` vindo de qualquer rede privada. Se houver na mesma rede máquinas que não sejam de confiança, deixe só o endereço do proxy: `--trusted-proxies 10.0.0.5/32`. Disso dependem o acesso por IP e a proteção contra tentativas de adivinhar palavras-passe.

## Portas

| Porta | Para que serve | É precisa? |
| --- | --- | --- |
| 443 ou 8080 | A interface, os agentes, OTLP por HTTP e Prometheus | Sim |
| 4317 | OTLP por gRPC | Se os programas enviarem desta forma |
| 4318 | OTLP por HTTP sem o caminho `/otlp` | Se os programas enviarem desta forma |
| 514 | Syslog por UDP e TCP | Se houver dispositivos com syslog |

> **Importante.** As portas 4317, 4318 e 514 funcionam sem encriptação. Não as abra à internet. Os programas externos podem usar `https://hub.example.com/otlp`.

## Opções de arranque

Acrescentam-se depois de `serve`. `kazami-hub serve --help` mostra a lista completa.

| Opção | O que faz |
| --- | --- |
| `--memory-limit` | Quanta memória pode o hub usar: `80%` ou `4GiB`. 80% por predefinição. |
| `--trusted-proxies` | Redes dos proxies em que o hub confia. |
| `--deny-networks` | Onde o hub não pode ligar-se: webhooks, email, S3, alvos do Prometheus. Útil quando as definições são geridas por pessoas que não devem chegar à rede interna. |
| `--no-update-check` | Não perguntar ao GitHub se há versões novas. |
| `--metrics-addr` | Um endereço com as métricas do próprio hub para o Prometheus. Não tem palavra-passe e tem de estar fechado ao exterior. |
| `--syslog-addr ""` | Desativa o syslog. `--otlp-grpc-addr` e `--otlp-http-addr` desativam-se da mesma forma. |

### Traces do próprio hub

Se a interface estiver lenta, o hub pode mostrar onde se gasta o tempo: consegue enviar traces do seu próprio trabalho a qualquer recetor OTLP, incluindo a si mesmo. Crie uma [chave de receção](sources#chaves-de-receção) e passe duas variáveis ao hub:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Depois de reiniciar, o serviço `kazami-hub` aparece em **Traces**. O hub não regista a receção dos dados de agentes e programas, por isso nada anda em círculos.

## Atualizar

Uma vez por dia, o hub pergunta ao GitHub se há uma versão nova e mostra-a aos proprietários do hub em **Definições → Geral → Hub**. Não transmite nada sobre o hub e não se atualiza sozinho.

1. Leia a lista de alterações.
2. Verifique se há um backup recente: **Definições → Dados e backups**.
3. Execute de novo o script de instalação: a chave, o endereço e os dados mantêm-se. Se a instalação foi manual, execute `docker compose pull && docker compose up -d`.

A interrupção costuma durar menos de um minuto. Entretanto, os agentes guardam os dados e enviam-nos depois.

O agente e o hub podem ter versões diferentes. O script atualiza o agente do servidor do hub; os outros atualizam-se em separado: transfira a imagem nova e crie de novo o contentor com o comando usado para adicionar o host.

> **Importante.** Uma versão nova pode alterar a base de dados e, nesse caso, a antiga já não a consegue abrir. A única forma de voltar atrás é um backup feito antes da atualização.

### Verificar a assinatura

As imagens e os arquivos estão assinados. Verifique a assinatura para ter a certeza de que foram criados pelo repositório do Kazami:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Mudar de máquina e restaurar

Para mudar o hub de máquina, restaure-o a partir de um backup na máquina nova. São precisos o mesmo `.env` e um volume vazio:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Depois, aponte o domínio para a máquina nova. As outras opções estão em [Definições e acessos](settings#restaurar-o-hub).

## Quando algo corre mal

| O que aconteceu | O que fazer |
| --- | --- |
| O proprietário esqueceu-se da palavra-passe ou perdeu o segundo fator | `docker compose exec hub kazami-hub reset-owner --disable-mfa` mostra uma ligação de utilização única. |
| O hub indica que a chave não corresponde aos dados | O `.env` tem outra `KAZAMI_SECRET_KEY`. Reponha a anterior. |
| Outra pessoa pode ter a chave | Pare o hub e substitua a chave com `kazami-hub rotate-key --old-key-file`. Os backups antigos só abrem com a chave antiga. |
| Não há certificado | Verifique se o endereço leva a esta máquina e se as portas 80 e 443 estão acessíveis do exterior, também na firewall do fornecedor. A causa está em `docker logs kazami-hub`. |
| Perdeu-se a ligação com o código | `docker exec kazami-hub kazami-hub setup-code` mostra uma nova. |
| O agente menciona `KAZAMI_HUB_PIN` | O hub tem outra chave: os seus dados foram criados de novo. Adicione o host outra vez ou indique a nova impressão digital. |
| São precisos mais detalhes | **Definições → Geral → Detalhe do registo do hub** aplica-se até o hub ser reiniciado. |
