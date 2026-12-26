---
title: Fuentes de datos
description: Cómo conectar OpenTelemetry, Prometheus y syslog sin agente.
---

El agente no es la única forma de enviar datos a Kazami. Todo lo que envía telemetría por su cuenta es una **fuente**. Las tienes en **Ajustes → Fuentes de datos**.

![Fuentes de datos en los ajustes](sources.jpg)

## Métodos de conexión

| Método | Cuándo usarlo |
| --- | --- |
| **OTLP** | Un OpenTelemetry Collector o el SDK de tu servicio envía al hub métricas, logs y trazas. |
| **Sondeo de /metrics** | El hub o el agente de un host sondea `/metrics` de un programa o un exporter. |
| **remote_write** | Prometheus, VictoriaMetrics o Grafana Alloy reenvían métricas a Kazami. |
| **Syslog** | Los equipos de red y los sistemas antiguos envían logs por UDP o TCP. |

Haz clic en **Conectar fuente**: el asistente muestra la dirección del hub y un fragmento de configuración listo para usar.

## Sondear /metrics con el agente

Si un programa se ejecuta en un servidor con el agente, elige **Sondea → Agente en un host** en el asistente. El agente ve los contenedores y las direcciones de su servidor, así que no hay que abrir ningún puerto. Mientras el hub no está disponible, las métricas esperan en el disco del agente y llegan más tarde.

- **Contenedor**: elígelo en la lista. El puerto de los exporters conocidos se rellena solo.
- **Dirección**: para un programa sin contenedor, por ejemplo `http://127.0.0.1:9100/metrics`.

Al conectar la fuente, el asistente espera el primer sondeo, normalmente menos de un minuto. Si falla, ves por qué y puedes corregirlo ahí mismo. Más adelante, la dirección y el intervalo se cambian en la página de la fuente, en la pestaña **Conexión**.

Si Kazami reconoce un exporter en un contenedor, **Fuentes de datos** ofrece conectarlo. No se sondea nada sin tu consentimiento.

### Etiquetas de contenedor

Puedes pedir el sondeo directamente en Compose. La fuente aparece entonces sola en el proyecto del host:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # se puede omitir
```

En Docker Swarm, usa los `labels` del propio servicio, no `deploy.labels`. Si quitas la etiqueta, el sondeo se detiene.

### Etiquetas de las métricas

Kazami pone `host`, `job` e `instance`, y en los contenedores también `container` y `service`. La etiqueta `service` es el nombre del servicio. La llevan también la carga de los contenedores, los logs y los datos OTLP, así que es cómoda para gráficos y reglas. Si el programa envía una etiqueta propia con uno de esos nombres, pasa a llamarse `exported_host`, `exported_service`, etc.

La métrica `up` vale 1 si el sondeo ha funcionado y 0 si no. La vigila la regla predefinida **El programa no entrega métricas**. En las organizaciones creadas antes, añádela desde la plantilla al crear una regla.

### Qué no puede hacer el agente

- El agente solo sondea su propio servidor y sus contenedores. Otras direcciones las permite la variable `KAZAMI_SCRAPE_ALLOW` en el propio servidor; no se puede cambiar desde Kazami.
- Las direcciones de metadatos de las nubes (`169.254.169.254`) están siempre cerradas, y el agente no sigue redirecciones.
- Una respuesta puede tener como máximo 5 MB y 20 000 series; un host, 200 fuentes.
- Al hub solo llegan métricas. Si la respuesta no parece contener métricas, su texto no se envía a ningún sitio.

## Trazas

Las trazas van por OTLP al mismo sitio que las métricas y los logs; no hay una dirección aparte. Un programa ya conectado con un SDK casi seguro que las envía: comprueba que en su entorno no esté `OTEL_TRACES_EXPORTER=none`. En un Collector, añade la línea `traces` a `pipelines`; el asistente ya la incluye.

El hub calcula a partir de las trazas las peticiones, los errores y el tiempo de respuesta de cada servicio. Por eso los gráficos aparecen en su página aunque el programa no envíe métricas HTTP.

### Si hay muchísimas peticiones

El hub guarda todo lo que recibe. Para no llenar el disco de peticiones correctas e idénticas, quédate en el Collector solo con las útiles. Este ejemplo conserva todos los errores, todas las peticiones de más de un segundo y una de cada diez de las demás:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # todo lo que tiene un error
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # más de un segundo
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # una de cada diez de las demás
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Hace falta `otelcol-contrib`. Los gráficos de peticiones se calculan entonces con lo que ha llegado. Para contarlo todo, añade `spanmetrics` al Collector: el hub usará sus números en lugar de los propios.

El límite es de 20 000 spans por segundo y proyecto. Lo que lo supera, el hub lo descarta y se lo comunica al programa.

## Qué cuenta como una fuente

- **OTLP**: cada servicio (`service.name`). Si diez servicios envían datos por un mismo Collector, ves diez fuentes y puedes asignarlas a proyectos distintos.
- **remote_write**: un Prometheus o un Alloy. Si varios comparten una clave, añade una etiqueta `cluster` a `external_labels` para distinguirlos.
- **Sondeo de /metrics**: una dirección `/metrics` o un contenedor. Varios contenedores de un servicio en un mismo host son una sola fuente.
- **Syslog**: la dirección o la red del remitente.

## Fuentes desconocidas

Si llegan datos de una fuente que no está asignada a ningún proyecto, su estado es **Sin asignar**. Los datos se guardan, pero las alertas de los proyectos no se dispararán con ellos.

Asigna la fuente a un proyecto desde la lista o desde su página. En el menú de la izquierda, junto a **Ajustes**, se ve cuántas fuentes hay sin asignar.

> **Importante.** Al proyecto solo van los datos nuevos. Lo que llegó antes se queda en el nivel de la organización.

## Pausar, descartar y filtrar

- **Pausar**: el hub deja de guardar por un tiempo los datos de la fuente.
- **Descartar**: la fuente desaparece de la lista y sus datos no se aceptan. Puedes recuperarla al final de la lista de fuentes.
- **Filtros**, en la página de una fuente, descartan lo que no necesitas antes de guardarlo: métricas por nombre (`go_*`) o una etiqueta de todas las métricas. Es útil cuando una etiqueta da miles de series a una métrica.

## Syslog

Syslog no puede llevar una clave, así que el hub reconoce al remitente por su dirección IP. Introduce en el asistente direcciones o redes, por ejemplo `10.0.4.12` o `10.0.5.0/24`.

Las líneas de otras direcciones pasan a ser fuentes desconocidas de la primera organización del hub. Puedes desactivarlo al final de **Fuentes**.

El hub escucha en el puerto 514 por UDP y TCP. Si se ejecuta en Docker, publica el puerto: `-p 514:514/udp -p 514:514/tcp`.

## Claves de ingesta

Cada agente y cada fuente envían los datos con una clave. Las claves se crean en la pestaña **Claves de ingesta** de **Fuentes** o en el asistente para añadir un host.

- Una clave puede pertenecer a un proyecto: todo lo que se envíe con ella irá directamente a ese proyecto.
- Al **revocar** una clave, las fuentes que la usan dejan de enviar datos. Hazlo si la clave puede haberse filtrado.

> **Consejo.** La clave se muestra entera una sola vez, al crearla. Guárdala en los secretos de tu CI o en un gestor de contraseñas.
