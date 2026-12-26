---
title: Comprobaciones y página de estado
description: Cómo vigilar si los sitios y los puertos responden y cómo mostrárselo a tus clientes.
---

## Qué hacen las comprobaciones

Una comprobación consulta una dirección cada medio minuto y se da cuenta cuando deja de responder. La sección **Comprobaciones** muestra todas las direcciones a la vez: el estado, los últimos 30 días, el tiempo de respuesta y cuánto le queda al certificado.

| Tipo | Qué comprueba | Ejemplo de dirección |
| --- | --- | --- |
| **Sitio** | La página responde con un código válido y contiene el texto que esperas | `https://shop.example.com` |
| **Puerto** | Se puede conectar al puerto | `mail.example.com:993` |
| **Ping** | La dirección responde al ping | `10.0.0.1` |
| **DNS** | Existe un registro con el valor que esperas | `shop.example.com` |

![La sección «Comprobaciones»](checks.jpg)

## Añadir una comprobación

1. Haz clic en **Comprobaciones → Añadir comprobación**, elige el tipo e introduce la dirección.
2. Haz clic en **Probar**: el hub consulta la dirección al momento y muestra el resultado.
3. Haz clic en **Añadir**. Todo lo demás se puede dejar como está.

Para un sitio valen los códigos del 200 al 399. Otros códigos y el texto que debe aparecer en la página se indican en **Más**. La conexión a un puerto puede ir cifrada; en ese caso Kazami vigila también su certificado.

Un solo fallo no significa nada: la dirección se vuelve a consultar a los dos segundos, y solo cuentan como fallo dos intentos seguidos sin respuesta.

> **Consejo.** Las comprobaciones las añaden los administradores del proyecto y de la organización. Las ve todo el que puede ver los hosts del proyecto.

## Quién comprueba

- **El hub** ve lo mismo que los visitantes si está en otro servidor.
- **Un host** es el agente de tu servidor. Ve las direcciones de su red: un panel de administración, una base de datos, un router. No hace falta abrirlas al exterior.

El agente comprueba direcciones de internet, de su propio servidor y de las redes a las que este está conectado. Otras redes privadas las permite el dueño del servidor con la variable `KAZAMI_CHECKS_ALLOW`, por ejemplo `10.0.5.0/24,10.0.7.3`. El valor `off` prohíbe toda comprobación desde ese servidor. En el servidor del hub, añade esa línea a `/opt/kazami/.env` y ejecuta allí `docker compose up -d`.

Cuando el agente no responde, la comprobación muestra **sin datos** y no un fallo: puede que el sitio esté bien. Para el host que no responde hay otra alerta.

## La página de una comprobación

- **Disponibilidad y tiempo de respuesta** en el periodo elegido. La línea discontinua es la misma hora de ayer.
- **De qué se compone** la respuesta de un sitio: DNS, conexión, TLS, espera y descarga. Así se ve qué va lento, la red o el propio programa.
- **Disponibilidad por día** en 90 días. El porcentaje se calcula sobre las comprobaciones hechas. Los días en pausa y sin datos no cuentan.
- **Cuándo no respondió**: la causa, el inicio y la duración de cada fallo.

Haz clic en **Pausar** durante los trabajos de mantenimiento: la comprobación no estropeará las estadísticas ni enviará alertas.

## Alertas

Toda organización tiene ya dos reglas: **La dirección no responde** y **El certificado caduca pronto**. La primera informa de un fallo en menos de un minuto. La segunda avisa con dos semanas de antelación y, si el certificado es de corta duración, cuando le queda una cuarta parte. Se pueden cambiar como [las demás reglas](alerts).

Los números de las comprobaciones son métricas normales, así que puedes añadirlos a un dashboard:

| Métrica | Qué significa |
| --- | --- |
| `probe_success` | 1: la dirección responde, 0: no responde |
| `probe_duration_seconds` | Cuánto tardó en responder |
| `probe_http_duration_seconds` | Lo mismo por partes, en la etiqueta `phase` |
| `probe_http_status_code` | El código de respuesta |
| `probe_ssl_earliest_cert_expiry` | Cuándo caduca el certificado |

Todas llevan las etiquetas `check` (el nombre), `target` (la dirección), `kind`, `from` (quién comprueba) y `project`.

## La página de estado

Es una página abierta para clientes y compañeros: no necesitan iniciar sesión en Kazami. Créala en **Comprobaciones → Páginas de estado**, elige las comprobaciones y ponles nombres claros.

La página muestra qué funciona ahora, la disponibilidad por día y los fallos de 30 días. **No** muestra direcciones, causas de los fallos, proyectos ni hosts. Se actualiza sola una vez por minuto.

La dirección de la página es `/status/` más el nombre que hayas puesto. Una página oculta no se abre ni con el enlace. Estas páginas las crean los administradores de la organización.

> **Importante.** La página la sirve el propio hub. Si el hub no funciona, la página tampoco se abre, así que ten el hub separado de lo que vigila.

## Desactivar las comprobaciones por completo

Si no necesitas comprobaciones, el propietario del hub las desactiva en **Ajustes → Datos y copias → Funciones**, para todas las organizaciones a la vez. A partir de ahí:

- el hub y los agentes dejan de consultar las direcciones;
- desaparecen la sección **Comprobaciones**, las reglas predefinidas y los resultados de búsqueda;
- las alertas abiertas de las comprobaciones se cierran sin mensaje de recuperación: nadie sabe si la dirección responde;
- la página de estado dice que está desactivada.

Los ajustes de las comprobaciones y las páginas y el historial se conservan. Cuando se vuelven a activar, en los gráficos queda un hueco por ese tiempo.

## Si una comprobación no funciona

| Qué dice | Qué hacer |
| --- | --- |
| **No está permitido comprobar esta dirección** | La dirección es de una red privada a la que el servidor no está conectado. Permítela en `KAZAMI_CHECKS_ALLOW` |
| **El sistema no permite hacer ping** | Ejecuta en el servidor `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Hay que actualizar el agente** | Las comprobaciones necesitan una versión nueva del agente; consulta [cómo actualizar](install) |
| **El certificado está firmado por una autoridad desconocida** | Si el certificado es tuyo, activa **No verificar quién firmó el certificado** |
