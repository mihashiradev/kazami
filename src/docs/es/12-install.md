---
title: Instalar y actualizar el hub
description: Cómo instalar el hub, obtener HTTPS, actualizarlo, llevarlo a otra máquina y recuperar el acceso.
---

El hub es un solo contenedor. No necesita al lado ninguna base de datos ni otros servicios.

## Qué necesitas

- Una máquina Linux con Docker: amd64, arm64 o armv7.
- Los puertos 80 y 443 libres. Para llegar al hub desde internet, también tienen que estar abiertos desde fuera.
- Un dominio que apunte a esta máquina. También funciona sin dominio; se explica en [HTTPS sin proxy](#https-sin-proxy).

Los recursos dependen del número de hosts y de cuántas métricas envíen tus programas:

| Carga | Procesador | Memoria | Disco por día de datos |
| --- | --- | --- | --- |
| Hasta 50 hosts, 50 mil series, 5 GB de logs al día | 1 núcleo | 1 GB | unos 3 GB |
| Hasta 500 hosts, 1 millón de series, 50 GB de logs al día | 8 núcleos | 16 GB | unos 30 GB |

Multiplica la última columna por los días de retención. Es mejor un SSD. Las métricas antiguas ocupan menos si se [reducen](settings#datos).

## Instalación con un solo comando

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

El script verifica Docker y los puertos, pregunta la dirección, crea la clave e inicia el hub y un agente para este mismo servidor. Al final muestra un enlace con el código de configuración: ábrelo, ponle nombre a la organización, deja las funciones que necesites y crea el propietario. Los gráficos de este servidor aparecen enseguida.

Si falta algo, el script dice qué hacer y no cambia nada. Los ajustes están en `/opt/kazami`; los datos, en volúmenes de Docker. Si la máquina solo tiene una dirección interna, el script pregunta la externa a `api.ipify.org`; con `--address` no se hace esa petición.

> **Importante.** El script muestra `KAZAMI_SECRET_KEY` una sola vez. Guarda una copia fuera de esta máquina: con ella se cifran las contraseñas, los tokens y las copias de seguridad, y sin ella no se pueden leer.

| Opción | Qué hace |
| --- | --- |
| `--address hub.example.com` | Indica la dirección sin preguntar. |
| `--self-signed` | El hub firma él mismo su certificado. Para una red sin internet. |
| `--no-agent` | No vigilar este servidor. |
| `--actions` | Permitir iniciar y detener desde Kazami los contenedores de este servidor; se explica en «Hosts, servicios y contenedores». |
| `--smart` | Preguntar a los discos por su estado. El agente recibe más permisos; se explica en «Hosts, servicios y contenedores». |
| `--dir /srv/kazami` | Otro directorio para los ajustes. |
| `--yes` | No preguntar nada. |

Las opciones van después de `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

El script no abre los puertos de OTLP por gRPC ni de syslog: funcionan sin cifrado. Si los necesitas, crea `docker-compose.override.yml` en `/opt/kazami` y ejecuta allí `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Instalación manual con Docker Compose

Caddy arranca junto con el hub: obtiene y renueva el certificado por sí solo.

1. Descarga `docker-compose.yml` y `Caddyfile` de la carpeta `deploy` del repositorio y ponlos en un mismo directorio.
2. Crea al lado un archivo `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # pega aquí la salida de openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Inícialo: `docker compose up -d`.
4. Ejecuta `docker compose logs hub` y abre el enlace del log: ya lleva el código de configuración.

El código vale durante 24 horas. `docker compose exec hub kazami-hub setup-code` genera otro.

> **Importante.** Guarda una copia de `KAZAMI_SECRET_KEY` fuera de esta máquina. Con ella se cifran las contraseñas, los tokens y las copias de seguridad. Sin la clave no se pueden leer.

## Instalación en Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

El hub funciona como un solo pod con un volumen. El enlace para la configuración inicial está en su log; Helm muestra el comando.

> El chart crea por sí solo `KAZAMI_SECRET_KEY` y la guarda en un Secret. Guarda una copia en otro sitio: sin la clave no se pueden leer ni los datos ni las copias de seguridad. Helm indica cómo obtenerla. Al actualizar o eliminar el chart, la clave y el volumen se conservan.

Sin Ingress, dirige la dirección al servicio `kazami`, puerto 80. Los demás ajustes están en [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Para que Kazami vigile el propio clúster, [conéctalo](clusters).

## HTTPS sin proxy

El hub puede obtener él mismo un certificado de Let's Encrypt, sin Caddy ni nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Al usar esta opción aceptas las condiciones de Let's Encrypt. El puerto 80 hace falta para validar la dirección y para redirigir a HTTPS.

### Sin dominio

En `KAZAMI_PUBLIC_URL` puede ir la dirección IP pública del servidor: `https://203.0.113.7`. Para las direcciones IP, Let's Encrypt emite certificados de corta duración, de 160 horas. El hub los renueva por sí solo unos dos días antes de que caduquen, así que el puerto 80 debe estar siempre abierto. Si una renovación falla, se dispara una alerta integrada.

### En una red doméstica

Ninguna autoridad pública emite certificados para direcciones como `192.168.1.5` o `nas.local`. Cambia `--tls-autocert` por `--tls-self-signed` y el hub firmará él mismo el certificado.

- **El navegador** avisa una vez de que no conoce ese certificado.
- **Los agentes** reconocen el hub por la huella de su clave. El asistente para añadir un host la incluye en el comando, y el agente no entrega datos a ningún otro servidor. Al renovar el certificado, la huella no cambia. Para verla: `docker exec kazami-hub kazami-hub tls-pin`.
- **Los programas** con OTLP y Prometheus necesitan el archivo del certificado. Se copia con `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. El archivo se renueva cada ocho meses.

## Tu propio proxy

Dirige el proxy al puerto 8080 del hub y pasa la cabecera `X-Forwarded-For`. Desactiva el búfer de las respuestas; si no, los logs en vivo y las respuestas de Kazami AI llegarán a trompicones. En nginx es `proxy_buffering off`.

El hub confía en el `X-Forwarded-For` que llegue de cualquier red privada. Si en la misma red hay máquinas de las que no te fías, deja solo la dirección del proxy: `--trusted-proxies 10.0.0.5/32`. De ello dependen el acceso por IP y la protección contra los intentos de adivinar contraseñas.

## Puertos

| Puerto | Para qué es | Si lo necesitas |
| --- | --- | --- |
| 443 u 8080 | La interfaz, los agentes, OTLP por HTTP y Prometheus | Sí |
| 4317 | OTLP por gRPC | Si tus programas envían así los datos |
| 4318 | OTLP por HTTP sin la ruta `/otlp` | Si tus programas envían así los datos |
| 514 | Syslog por UDP y TCP | Si tienes dispositivos con syslog |

> **Importante.** Los puertos 4317, 4318 y 514 funcionan sin cifrado. No los abras a internet. Los programas de fuera pueden usar `https://hub.example.com/otlp`.

## Opciones de arranque

Añádelas después de `serve`. `kazami-hub serve --help` muestra la lista completa.

| Opción | Qué hace |
| --- | --- |
| `--memory-limit` | Cuánta memoria puede usar el hub: `80%` o `4GiB`. De forma predeterminada, el 80 %. |
| `--trusted-proxies` | Redes de los proxies en los que confía el hub. |
| `--deny-networks` | Adónde no debe conectarse el hub: webhooks, correo, S3, targets de Prometheus. Es útil cuando los ajustes los gestionan personas que no deben llegar a tu red. |
| `--no-update-check` | No preguntar a GitHub por versiones nuevas. |
| `--metrics-addr` | Una dirección con las métricas del propio hub para Prometheus. No tiene contraseña y debe estar cerrada desde fuera. |
| `--syslog-addr ""` | Desactiva syslog. `--otlp-grpc-addr` y `--otlp-http-addr` se desactivan igual. |

### Trazas del propio hub

Si la interfaz va lenta, el hub puede mostrar en qué se va el tiempo: sabe enviar trazas de su propio trabajo a cualquier receptor OTLP, incluido él mismo. Crea una [clave de ingesta](sources#claves-de-ingesta) y dale al hub dos variables:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Tras reiniciarlo, el servicio `kazami-hub` aparece en **Trazas**. El hub no registra cómo recibe los datos de los agentes y los programas, así que no se forma ningún bucle.

## Actualización

Una vez al día, el hub pregunta a GitHub si hay una versión nueva y se la muestra a sus propietarios en **Ajustes → General → Hub**. No cuenta nada sobre tu hub y no se actualiza solo.

1. Lee la lista de cambios.
2. Comprueba que haya una copia de seguridad reciente: **Ajustes → Datos y copias**.
3. Vuelve a ejecutar el script de instalación: la clave, la dirección y los datos se conservan. Si hiciste la instalación manual, ejecuta `docker compose pull && docker compose up -d`.

La interrupción suele durar menos de un minuto. Mientras tanto, los agentes conservan sus datos y los envían después.

El agente y el hub pueden tener versiones distintas. El script actualiza el agente del servidor del hub; los demás se actualizan aparte: descarga la imagen nueva y vuelve a crear el contenedor con el comando que usaste para añadir el host.

> **Importante.** Una versión nueva puede cambiar la base de datos, y entonces la anterior ya no podrá abrirla. La única vuelta atrás es una copia de seguridad hecha antes de actualizar.

### Verificar la firma

Las imágenes y los archivos comprimidos están firmados. Verifica la firma si quieres asegurarte de que los ha compilado el repositorio de Kazami:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Trasladar y restaurar

Para trasladar el hub, restáuralo en la máquina nueva a partir de una copia de seguridad. Necesitas el mismo `.env` y un volumen vacío:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Después apunta el dominio a la máquina nueva. Las demás opciones están en [Ajustes y accesos](settings#restaurar-el-hub).

## Cuando algo va mal

| Qué ha pasado | Qué hacer |
| --- | --- |
| El propietario ha olvidado la contraseña o ha perdido el segundo factor | `docker compose exec hub kazami-hub reset-owner --disable-mfa` muestra un enlace de un solo uso. |
| El hub dice que la clave no corresponde a los datos | En `.env` hay otra `KAZAMI_SECRET_KEY`. Vuelve a poner la anterior. |
| Puede que otra persona tenga la clave | Detén el hub y cambia la clave con `kazami-hub rotate-key --old-key-file`. Las copias antiguas solo se abren con la clave antigua. |
| No hay certificado | Comprueba que la dirección lleve a esta máquina y que los puertos 80 y 443 estén abiertos desde fuera, también en el firewall de tu proveedor. La causa está en `docker logs kazami-hub`. |
| Se ha perdido el enlace con el código | `docker exec kazami-hub kazami-hub setup-code` muestra uno nuevo. |
| El agente menciona `KAZAMI_HUB_PIN` | El hub tiene otra clave: sus datos se han creado de nuevo. Vuelve a añadir el host o escribe la huella nueva. |
| Necesitas más detalles | **Ajustes → General → Detalle del log del hub** se aplica hasta que se reinicie el hub. |
