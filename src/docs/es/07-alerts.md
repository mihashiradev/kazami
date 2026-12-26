---
title: Alertas y notificaciones
description: Cómo funcionan las reglas, qué hacer con una alerta disparada y adónde van las notificaciones.
---

## Cómo funcionan las alertas

Una **regla de alerta** es una condición sobre una métrica o sobre los logs, por ejemplo «disco por encima del 90 % durante más de 5 minutos» o «en los logs aparece `database connection failed`». El hub evalúa las reglas de forma continua.

| Estado | Qué significa |
| --- | --- |
| **Pendiente** | La condición se cumple, pero todavía no el tiempo suficiente. No se envía ninguna notificación. |
| **Disparada** | La condición se mantiene y la notificación se ha enviado. |
| **Reconocida** | Alguien se ha hecho cargo de la alerta. Los demás ven quién. |
| **Silenciada** | Las notificaciones de la alerta están silenciadas por un tiempo. |

Cuando la condición deja de cumplirse, la alerta se cierra sola y recibes una notificación «Resuelta».

![Alertas](alerts.jpg)

## Qué hacer cuando se dispara una alerta

1. Abre la alerta para ver el gráfico de la métrica o la línea del log, el host y el historial de disparos.
2. Haz clic en **Reconocer** para que tu equipo sepa que alguien ya se ocupa.
3. Arregla el problema. Si va para largo, usa **Silenciar** durante una hora o hasta mañana para que las notificaciones no molesten.

> **Importante.** Silenciar solo afecta a las notificaciones. La alerta sigue disparada en la interfaz hasta que desaparezca el problema.

## Reglas predefinidas

Toda organización empieza con nueve reglas: un host no responde, un disco supera el 90 %, ha fallado un disco o un array, un contenedor se queda sin memoria, un contenedor se reinicia a menudo, un healthcheck falla, un programa no entrega métricas, una [dirección](checks) no responde, un certificado caduca pronto. Todas se pueden modificar, desactivar o eliminar. Mientras no haya canales, las alertas solo se ven en Kazami.

Puede que una organización creada con una versión anterior no tenga la regla de los discos. Añádela: en una regla nueva, elige la plantilla **Salud del disco**.

Al final de la lista están los controles del propio hub: el espacio en su disco, los almacenes de datos, los canales que no entregan y las reglas con errores. No se pueden desactivar, pero sí silenciar.

## Reglas

**Alertas → Reglas → Nueva regla**. Elige una métrica y un umbral o escribe una expresión PromQL. Después indica:

- **Qué datos comprobar**: los de toda la organización o los de un proyecto. Las reglas de un proyecto también las pueden cambiar sus administradores;
- **Gravedad**: Crítica, Aviso o Info;
- **Durante al menos**: cuánto tiempo debe cumplirse la condición para que se dispare la alerta;
- **Texto de la notificación**: puedes usar `{{host}}`, `{{value}}` y cualquier otra etiqueta.

El editor muestra al momento si la regla se habría disparado con los datos de las últimas horas.

## Alertas sobre los logs

En una regla nueva, elige **Qué comprobar → Palabras en logs** y añade palabras o frases. La alerta se dispara cuando llega a los logs una línea con al menos una de ellas. No importan las mayúsculas.

| Escribes | Encuentra |
| --- | --- |
| `connection reset` | Líneas con esta frase |
| `5**` | 500, 502, 503 y otros números de tres cifras que empiezan por 5, pero no 5432 ni 512ms |
| `user * not found` | Cualquier palabra en lugar del asterisco suelto |

- **Excepto las líneas con**: palabras que hacen que una línea no cuente.
- **Cuántas líneas y en cuánto tiempo**: por ejemplo, 10 líneas en 5 minutos, si un solo error todavía no es un problema.
- **Nivel, contenedores, servicios, hosts**: dónde buscar. Vacío significa en todas partes.

Las líneas de cada contenedor y servicio se cuentan por separado, y cada uno tiene su propia alerta. Se cierra sola cuando en el tiempo elegido hay menos líneas que el umbral. La regla solo ve las líneas nuevas; al lado ves qué habría salido en las últimas horas.

La notificación incluye la propia línea y un enlace que abre los logs en ese punto, con las líneas de alrededor.

> **Importante.** La línea del log se envía al canal tal cual. Si en tus logs puede haber contraseñas o datos personales, elige con cuidado las palabras y los canales.

### Alerta sobre un recuento

Cuando lo que importa es un número y no unas palabras, elige **Qué comprobar → Recuento** y escribe una consulta con una sola función, como en la sección **Logs**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

El hub repite el recuento cada 30 segundos sobre el tiempo elegido, por ejemplo los últimos 5 minutos, y lo compara con el umbral. Con `by`, cada grupo tiene su propia alerta. Los valores con unidades, como `1.5s` y `2KB`, se comparan en segundos y bytes: para «más de 200 ms», el umbral es 0.2. Los números sin unidades, como `duration_ms=200`, se comparan tal cual: el umbral es 200. El enlace de la notificación abre ese recuento en el mismo intervalo.

## Notificaciones

En la pestaña **Notificaciones** de **Alertas** decides adónde van las alertas y quién las recibe.

- **Canales**: Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, correo, webhook, PagerDuty e incident.io. Cada uno tiene su propio idioma para los mensajes. El botón **Probar** envía un mensaje de prueba.
- **Rutas**: deciden qué alerta va a qué canal. Por ejemplo, las críticas de Production, al Telegram de quien está de guardia; el resto, a un Slack común. Una alerta recorre las rutas de arriba abajo y va a la primera que coincide. Si no coincide ninguna, toma la ruta **Predeterminada**.
- **Historial**: qué se ha enviado, adónde y cuándo, en los últimos 30 días.

> **Importante.** Un canal nuevo no recibe nada hasta que lo añadas al menos a una ruta.

Las alertas parecidas llegan en un solo mensaje. Mientras una alerta siga disparada y nadie la haya reconocido, la ruta envía recordatorios.

Si un canal no responde, el hub lo sigue intentando durante 40 minutos. El canal que falla se ve en **Notificaciones** y genera su propia alerta.

### Telegram

1. Crea un bot con @BotFather y copia su token.
2. Añade el bot a un grupo o hazlo administrador de un canal.
3. En el canal de notificación, introduce el token y el chat: `@channel_name` o un número como `-1001234567890`.

### Otros servicios de mensajería

| Canal | Qué necesitas |
| --- | --- |
| Slack, Discord, Mattermost | La dirección de un webhook entrante, de los ajustes del canal |
| Microsoft Teams | Una dirección de Workflows: la plantilla «Enviar alertas de webhook a un canal» |
| Matrix | La dirección del servidor, el ID de una sala, como `!abc:example.com`, y el token de un bot. Invita antes el bot a la sala |
| ntfy | La dirección del servidor y un tema. En el ntfy.sh público, cualquiera que sepa el nombre del tema puede leerlo, así que elige uno largo |
| Gotify | La dirección del servidor y el token de una aplicación |
| Pushover | La clave de un usuario o un grupo y el token de una aplicación |

En ntfy, Gotify y Pushover, las alertas críticas llevan prioridad alta.

### Webhook

El hub envía un `POST` con JSON por cada alerta. Si hay un secreto, la cabecera `X-Kazami-Signature` contiene `t=<time>,v1=<signature>`: un HMAC-SHA256 de la cadena `<time>.<body>`. En las alertas sobre logs, `alert.line` contiene la propia línea, su hora y su fuente.

### Si se cae el propio hub

Todas las alertas las envía el hub, así que no puede avisar de su propia caída. Lo hace un agente en otro servidor; bastan uno o dos.

Se configura en el asistente **Hosts → Añadir host**: activa **Si el hub se cae** y marca canales ya configurados o escribe otra dirección. Las claves de los canales pasan al comando, por eso solo puede entregarlas quien tiene permiso para cambiar canales, y queda constancia en el registro de cambios. El correo no funciona aquí: el agente no tiene servidor de correo. Si más adelante cambias un canal, vuelve a crear el comando.

Si el agente ya está en marcha, añade estas variables al comando que lo arranca.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=es \
```

| Variable | Qué significa |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | El token de un bot y el chat, los mismos que en un canal de Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Una dirección para un `POST` con JSON, con la misma forma que envía el hub. Puede usarse en lugar de Telegram o junto con él |
| `KAZAMI_WATCH_CHANNELS` | Canales del hub en una sola palabra, la prepara el asistente |
| `KAZAMI_WATCH_AFTER` | Cuánto tiempo debe callar el hub, `3m` de forma predeterminada |
| `KAZAMI_WATCH_LANG` | Idioma de los mensajes, por ejemplo `es`; `en` de forma predeterminada |

Comprueba que los mensajes llegan:

```bash
docker exec kazami-agent kazami-agent watch-test
```

El agente pregunta al hub cada 20 segundos y escribe una vez cuando deja de responder y otra cuando vuelve. Dos agentes envían dos mensajes, pero si uno pierde su propia conexión, el otro sigue viendo el hub. Lo que configures a mano en el servidor se queda allí, el hub no lo conoce.

> **Importante.** Un agente en el mismo servidor que el hub se cae junto con él. En Kubernetes esto no funciona: usa un agente en un servidor fuera del clúster.

## Mensajes para ti

**Perfil → Mis notificaciones**: correo, mensajes de Telegram y notificaciones en pantalla que solo recibes tú. De entrada están desactivadas.

- En Telegram, haz clic en **Vincular**, abre el bot y pulsa Start. La organización necesita un canal de Telegram activado.
- **En este navegador**: notificaciones en pantalla incluso con Kazami cerrado. Se activan por separado en cada dispositivo.
- **Solo mis proyectos** descarta las alertas de los proyectos a los que no perteneces.
- **Horas de silencio**: hasta que terminen solo llegan las alertas críticas; las demás esperan.

### En el teléfono

Abre Kazami en el teléfono y activa **Perfil → Mis notificaciones → En este navegador**. El botón **Probar** envía un mensaje de prueba. En un iPhone o iPad, pulsa antes **Compartir → Añadir a pantalla de inicio** y abre Kazami desde ahí: de lo contrario, iOS no permite las notificaciones. Hace falta iOS 16.4 o posterior.

Al tocar una notificación se abre la alerta. Si cierras la sesión de Kazami en un dispositivo, se desactivan también sus notificaciones.

> **Importante.** El hub necesita HTTPS con un certificado corriente: con `--tls-self-signed`, los navegadores no activan las notificaciones. Las entregan los servicios de Google, Apple y Mozilla, así que el hub necesita acceso a internet. El texto va cifrado y solo tu dispositivo puede leerlo.
