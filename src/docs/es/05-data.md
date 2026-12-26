---
title: Métricas, logs, trazas y dashboards
description: Dónde encontrar tus datos, cómo filtrar los logs, analizar una petición lenta y montar un dashboard.
---

## Métricas

La pestaña **Métricas** de **Dashboards** es un explorador de todas las métricas que recibe el hub. Las consultas se escriben en PromQL, el lenguaje de Prometheus. El editor sugiere nombres de métricas y etiquetas mientras escribes.

¿No conoces PromQL? Empieza por el catálogo de métricas de la izquierda: elige una y Kazami prepara la consulta. También puedes modificarla sin PromQL: el botón **Constructor**, en la línea de la consulta, abre los campos Métrica, Condiciones, Función y Combinar. Los campos y el texto están vinculados: si cambias uno, cambia el otro. Una consulta demasiado compleja para el constructor se queda como texto.

## Logs

**Logs** reúne las líneas de los hosts, los contenedores y las fuentes OTLP.

![Búsqueda en los logs](logs.jpg)

- **Niveles**: Errores, Avisos, Info, Debug. Lo normal es empezar por los errores.
- **Filtros** a la izquierda: hosts, contenedores y fuentes. El número que hay junto a cada uno indica cuántas líneas coinciden.
- El **histograma** de arriba muestra cuándo hubo más líneas. Selecciona un intervalo para limitar la búsqueda a ese tiempo.
- Haz clic en una línea para abrir a la derecha sus campos y las líneas que la rodean.

### Cómo buscar

Se buscan palabras enteras. Una línea tiene que contener todas las palabras de la consulta.

| Consulta | Qué encuentra |
| --- | --- |
| `timeout db` | Líneas con las dos palabras |
| `"connection reset"` | La frase exacta |
| `time*` | Palabras que empiezan por time |
| `*eout` | Un fragmento en cualquier parte de una palabra. Es más lento, así que elige un periodo más corto |
| `-healthcheck` | Líneas sin esta palabra |
| `host:db-01,db-02 level:error` | Filtros: `host`, `level`, `project`, `type`, `name`. Un signo menos delante excluye |
| `trace_id:4bf92f…` | Todas las líneas de una petición |
| `status:>=500 took:>1.5s` | Líneas en las que un campo es mayor o menor: `>`, `>=`, `<`, `<=`. Entiende `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | El campo tiene exactamente este valor. `path:*` significa que el campo existe |
| `/time.?out/` | Una expresión regular; también es lenta |

En las palabras corrientes no importan las mayúsculas: `timeout`, `Timeout` y `TIMEOUT` son lo mismo. Una palabra como `PaymentError` hay que escribirla tal como está en el log.

### Cómo contar líneas

El interruptor **Recuento**, junto a la búsqueda, muestra números en lugar de líneas: cuántas hay, quién tiene más y cómo han cambiado. Elige qué **mostrar**, por qué campo **dividir** y el **periodo**. También puedes escribirlo en el cuadro de búsqueda, después de `|`, y pulsar Intro:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Paso | Qué hace |
| --- | --- |
| `count` | El número de líneas. `count(field)` solo cuenta las que tienen ese campo |
| `uniq(field)` | El número de valores distintos |
| `sum`, `avg`, `min`, `max` | La suma, la media, el mínimo y el máximo de los números de un campo |
| `p50` … `p99` | Percentiles: `p95(duration)` es el valor que no supera el 95 % de las líneas |
| `by field, field` | Divide por campos, hasta cuatro a la vez |
| `every 5m` | Muestra cómo ha cambiado: `30s`, `5m`, `1h`, `1d` o `auto` |
| `top 10 field` | Los diez valores más frecuentes |
| `sort by count asc`, `limit 20` | El orden y el número de filas del resultado |

El resultado es un número, unas barras, una tabla o unas líneas en el tiempo. Haz clic en una fila o en una barra para abrir los logs con esa condición.

Un recuento de todos los logs de un periodo largo tarda hasta medio minuto. Con un filtro por contenedor, host o nivel es muchas veces más rápido.

### Qué hacer con un recuento

El botón **Guardar**, junto a la búsqueda, convierte una consulta en algo que trabaja sin ti:

- **Consulta**: se abre desde la lista **Guardado** junto con sus filtros. Puede ser solo tuya, de la gente de un proyecto o de toda la organización.
- **Widget de dashboard**: el mismo recuento junto a tus gráficos. Cuenta sobre el periodo del dashboard.
- **Alerta**: te avisa cuando el número cruza un umbral: «el p95 supera los 2 segundos», «más de 100 errores en 5 minutos».
- **Métrica**: el hub cuenta las líneas nuevas según llegan y guarda los números como una métrica normal del proyecto.

Una métrica dura más que los propios logs, y su gráfico se abre al instante aunque sea de un mes. El número de líneas y la suma se convierten en un contador: `increase(log_errors_total[5m])` muestra su incremento. Las demás funciones dan un valor por minuto. Una métrica empieza cuando la creas: las líneas antiguas no entran. Un proyecto puede tener hasta 20 métricas de este tipo, con 1000 series cada una como máximo: no dividas por campos como `request_id`. Para crear métricas hace falta permiso para editar métricas y logs.

El icono de descarga que hay sobre el resultado lo guarda como CSV o JSON.

### Campos en las líneas

Kazami lee por sí solo los campos de JSON y los pares `key=value`. Puedes buscar y contar por ellos al momento, también en las líneas antiguas. Los detalles de una línea enumeran todos sus campos: el embudo deja solo las líneas con el mismo valor y el signo de suma cuenta las líneas por ese campo.

Si la línea es texto corriente, explica una vez qué es cada cosa:

1. Abre la línea y haz clic en **Campos de la línea**.
2. Haz clic en una palabra o selecciona con el ratón una parte de la línea y ponle nombre: `ip`, `path`, `status`.
3. Mira la tabla de abajo: muestra qué se encontrará en las líneas cercanas. Guarda.

Obtendrás un patrón como `<ip> - "<method> <path>" <status>`. Vale para todas las líneas de ese contenedor, archivo o servicio en el proyecto. Para las líneas habituales de nginx, Postgres y MySQL ya hay un patrón predefinido: Kazami lo ofrece en la misma ventana. Para crear patrones hace falta permiso para editar métricas y logs.

### Qué logs se recogen

El agente envía los logs de los contenedores y el log del sistema del servidor desde el momento en que se conecta. Ambos se pueden desactivar en la página del host: **Logs → Configurar**. Ahí se eligen también los [archivos de logs](hosts#logs-de-archivos). La etiqueta `kazami.logs=false` excluye un contenedor concreto.

Los programas sin agente envían los logs por OTLP con una clave de **Fuentes**.

Cuando al hub le queda menos de 1 GB libre en disco, deja de aceptar logs y trazas, pero sigue escribiendo métricas. Los agentes conservan sus líneas y las envían cuando hay espacio.

> **Consejo.** Los errores en los logs de la última hora se ven directamente en el resumen. Haz clic en el contador para abrir esta sección con el filtro ya puesto.

## Trazas

Una **traza** es el recorrido de una petición por tus programas. Se compone de pasos llamados **spans**: recibir la petición, consultar la base de datos, llamar a otro servicio. La traza muestra qué paso fue lento o falló.

Las trazas vienen de programas con OpenTelemetry; cómo conectarlos se explica en [Fuentes de datos](sources#trazas). Si las trazas están desactivadas en el hub, la sección no aparece en el menú.

### Encontrar una petición

El mapa de arriba muestra las peticiones en el tiempo: cuanto más alta está una celda, más tardaron; cuanto más oscura, más hubo; las rojas tienen errores. Arrastra sobre el mapa y la lista se limitará a ese tiempo y esa duración.

- **Peticiones** son solo el inicio del trabajo en cada programa. **Todos los spans** añade los pasos internos: consultas a la base de datos, llamadas a otros servicios.
- **Lentas** pone primero las que más tardaron.
- **Operaciones** es un resumen: cuántas veces se ejecutó cada una, la proporción de errores y el tiempo de respuesta.

| Búsqueda | Qué encuentra |
| --- | --- |
| `orders` | Operaciones con esta palabra en el nombre |
| `http.route:/cart` | Un valor de un atributo. `*` al final es cualquier continuación; `db.query.text:*` significa que el atributo existe |
| `duration:>500ms` | Spans de más de medio segundo |
| `http.response.status_code:>=500` | Respuestas con código 500 o superior |
| `status:error -service:auth` | Con error, pero no en el servicio auth |

### Leer una traza

Cada fila es un paso; su barra muestra cuándo empezó y cuánto duró. Los pasos internos están desplazados a la derecha; el color es el servicio. La barra **Trabajo propio** dice en qué se fue el tiempo: no incluye la espera a otros servicios.

Haz clic en un paso para ver su error, el texto de la consulta a la base de datos y todos los atributos. El botón **Ir al error** lleva al primer paso que falló. Arrastra sobre la escala de arriba para ampliar una parte de la petición.

Si una petición pasó por un proyecto al que no tienes acceso, sus pasos no se muestran y en ese lugar hay una marca.

### De una traza a los logs y de vuelta

Debajo de los pasos están las líneas de log de la petición, si el programa escribe en ellas el `trace_id`. OpenTelemetry lo hace por sí solo cuando los logs también pasan por él. En la sección **Logs**, una línea así tiene el botón **Traza**.

En la página de un servicio, arrastra sobre una parte de un gráfico y haz clic en **Trazas** para abrir las peticiones de ese momento.

## Dashboards

Un dashboard es tu propia página de gráficos para una tarea concreta: «Postgres en db-01», «Ventas en producción».

1. **Dashboards → Nuevo dashboard**, y después el nombre y los tags.
2. **Añadir widget**: gráfico, número, indicador, tabla, barras, logs o texto.
3. Elige una métrica predefinida para el widget, escribe PromQL o cuenta líneas de logs. Los nombres de las series y las unidades se ponen solos.

La estrella añade un dashboard a **Favoritos**: aparecerá en el menú de la izquierda.

### Dashboards predefinidos

Toda organización tiene ya tres dashboards con los datos del agente: **Todos los hosts**, **Host** y **Contenedores**. Puedes modificarlos o eliminarlos; los eliminados no vuelven. En el asistente de configuración y al crear una organización puedes prescindir de ellos.

### Secciones

El widget **Encabezado** es el nombre de una sección a todo el ancho, con otros widgets debajo. Ayuda cuando hay muchos.

### Elegir un host sobre el dashboard

En **Propiedades y variables**, añade una variable, por ejemplo **Host**. Sobre el dashboard aparece una lista, y las consultas de los widgets la usan como `host=~"$host"`; los recuentos de logs, como `host:$host`. El valor elegido queda en la dirección de la página, así que puedes enviar el enlace a otra persona.

También puedes elegir por cualquier otra etiqueta. Toma **Valores de una etiqueta** e introduce la etiqueta, como `instance`, y la métrica en la que buscarla: `node_uname_info`. En las condiciones de la métrica se pueden usar las variables anteriores: `node_uname_info{job="$job"}` ofrece solo las máquinas del `job` elegido.

Hay dos variables más, siempre disponibles: `$window` es una ventana adecuada para `rate` y `$range`, todo el periodo en pantalla.

### Quién ve un dashboard

Un dashboard sin proyecto lo ve cualquiera que pueda ver dashboards en la organización. Si tiene un **Proyecto**, solo lo ve quien tiene acceso a él. Los datos de los widgets siempre se limitan a los permisos de quien mira, así que dos personas pueden ver hosts distintos en el mismo dashboard.

### Llevar un dashboard a otro hub

**Descargar archivo**, en el menú de un dashboard, lo guarda como JSON; **Descargar todos**, en la lista, guarda todos los que ves. En el archivo no hay autores ni datos, solo cómo está montado el dashboard.

**Importar**, en la lista de dashboards, acepta ese archivo. También puedes soltarlo en la página o pegar su contenido. Antes de guardar nada ves cómo queda el dashboard con tus datos y qué falta aquí:

- **Un proyecto, host, contenedor, servicio o fuente de logs.** Elige uno tuyo, muéstralos todos o deja el nombre del archivo: el widget empezará a funcionar cuando aparezca ese host.
- **Una métrica sin datos.** El widget se queda y la mostrará en cuanto lleguen los datos.
- **Un tipo de widget o un campo que esta versión no conoce.** El archivo se rechaza y ves por qué. Normalmente se arregla actualizando el hub.

Si ya hay un dashboard con ese nombre, puedes reemplazarlo. Su proyecto y los favoritos no cambian, y el registro de auditoría muestra qué se ha modificado.

### Traer un dashboard de Grafana

**Importar** reconoce por sí solo un archivo de Grafana, tanto en el formato antiguo como en el nuevo. Exporta el dashboard de Grafana como JSON o descarga un archivo de grafana.com. El hub nunca se conecta a grafana.com.

Antes de guardar nada ves qué ha pasado con cada panel: si se importa completo, en parte o se descarta, y por qué.

| En Grafana | En Kazami |
| --- | --- |
| Time series, Graph | Gráfico |
| Stat, Gauge, Bar gauge, Pie chart, Table | Número, indicador, barras, anillo, tabla |
| State timeline, Status history | Mapa de estados |
| Text | Texto sin HTML |
| Filas y pestañas | Encabezados |
| Variables de `label_values` y `query_result` | Variables **Valores de una etiqueta** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` y `$range` |

- **No se importan:** los paneles de Loki, SQL y otras fuentes, los heatmaps, los plugins, las transformaciones, la repetición de paneles, las anotaciones y las alertas.
- **En una lista sobre el dashboard** se elige un valor o todos, no varios.
- **Más de 60 widgets** no caben en un dashboard, así que uno grande se divide en varios según sus propias secciones.
- **Métricas.** Un dashboard muestra lo que hay en Kazami. Por ejemplo, uno para `node_exporter` necesita las métricas `node_*`, mientras que el agente de Kazami escribe `host_*`. Antes de guardar ves qué métricas faltan y de dónde vienen. Conéctalas en **Ajustes → Fuentes de datos**.

### Guardar los dashboards en Git

La API hace lo mismo. Crea en **Ajustes → Tokens de API** un token con permiso para modificar dashboards.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Descargar
curl -s -H "$AUTH" $API/export > dashboards.json

# Ver qué pasaría: no se guarda nada
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Reemplazar los que ya existen y añadir el resto
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

En la respuesta con `dryRun`, `missing` es lo que falta aquí y `known`, entre qué se puede elegir. Escribe las sustituciones en `names`: `{"host": {"db-01": "pg-1"}}`, o `"all"` para mostrarlo todo.

### Cuando dos personas editan un dashboard

Los cambios se guardan al momento. Si alguien ha modificado el dashboard antes que tú, tu último cambio no se guarda: Kazami muestra la versión más reciente y te lo dice. Repite el cambio sobre ella.

## Buscar en todo Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> en Mac) encuentra hosts, servicios, contenedores, alertas, dashboards, fuentes, proyectos, personas, secciones de los ajustes y artículos de la documentación. Busca por parte de un nombre, una dirección IP, la imagen de un contenedor o un tag. En los resultados solo aparece aquello a lo que tienes acceso.
