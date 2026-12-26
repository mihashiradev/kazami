---
title: Hosts, servicios y contenedores
description: Cómo añadir un servidor y dónde encontrar sus gráficos, programas, contenedores y logs.
---

## Lista de hosts

**Hosts** muestra todas las máquinas con el agente. Arriba ves cuántas están en línea y cuántas sin conexión.

![Lista de hosts en tarjetas](hosts.jpg)

- **Tarjetas**, **Tabla** o **Mapa**: tres vistas de la misma lista. En el mapa, cada host es un cuadro con el color de la métrica elegida.
- Filtros: por proyecto, **Requieren atención**, **Sin conexión**. La búsqueda mira el nombre, el sistema operativo, la IP y los tags.
- Un host requiere atención si no responde o si alguno de sus contenedores tiene problemas.

La lista se actualiza sola: un contenedor que falla aparece en un par de segundos. Un host está **sin conexión** cuando su agente lleva 90 segundos sin enviar nada.

## Añadir un host

Haz clic en **Añadir host** para abrir un asistente de cuatro pasos.

1. **Método.** `docker run`: un solo comando en el servidor. **Docker Compose**: un servicio para tu archivo compose. **Tu propia fuente OTLP**: si ya usas un OpenTelemetry Collector o un SDK.
2. **Datos.** El nombre del host (suele coincidir con el hostname) y el proyecto.
3. **Instalación.** Copia el comando y ejecútalo en el servidor. Ya lleva la clave de ingesta.
4. **Verificación.** Kazami espera los primeros datos del agente y te dice cuándo aparece el host.

![Asistente para añadir un host](add-host.jpg)

> **Importante.** El agente necesita acceso al socket de Docker para ver los contenedores. Si en el host no hay ninguno, puedes no darle ese acceso: las métricas del sistema llegarán igualmente.

### Qué hace el agente

- **Solo lee.** Los discos del servidor se le conectan sin permiso de escritura, y a Docker solo le hace consultas. El agente inicia y detiene contenedores únicamente si tú [lo permites](#control-de-contenedores) en el propio servidor.
- **No espera nada de fuera.** El agente envía los datos al hub por sí mismo, así que no hay que abrir puertos en el servidor.
- **Conserva los datos si se corta la conexión.** Mientras el hub no está disponible, el agente guarda los datos en el disco (hasta 256 MB) y los envía cuando vuelve la conexión. Para eso está el volumen `kazami-agent` en el comando: no lo quites.

Un disco conectado después de arrancar el agente aparece en los gráficos tras ejecutar `docker restart kazami-agent`.

### Ajustes del agente

Son variables de entorno del comando. Solo las dos primeras son obligatorias.

| Variable | Qué significa |
| --- | --- |
| `KAZAMI_HUB` | Dirección del hub |
| `KAZAMI_TOKEN` | La clave del asistente |
| `KAZAMI_HOSTNAME` | Nombre del host en Kazami; si no se indica, el hostname del servidor |
| `KAZAMI_TAGS` | Tags separados por comas, ocho como máximo |
| `KAZAMI_PROJECT` | Nombre corto del proyecto, si la clave no tiene ninguno |
| `KAZAMI_BUFFER_MB` | Cuánto espacio en disco usar mientras el hub no está disponible; 256 de forma predeterminada |
| `KAZAMI_CA_FILE` | Archivo con el certificado de tu propia autoridad, si el hub usa una |
| `KAZAMI_HUB_PIN` | Huella de la clave de un hub que ha firmado él mismo su certificado |
| `KAZAMI_ACTIONS` | `true` permite iniciar, detener y reiniciar los contenedores de este servidor; se explica más abajo |
| `KAZAMI_DOCKER_SOCKET` | Dónde encontrar Docker o Podman; `/var/run/docker.sock` de forma predeterminada |
| `KAZAMI_SCRAPE_ALLOW` | Qué más puede sondear el agente, por ejemplo `10.0.5.0/24,10.0.7.3`. De forma predeterminada, solo su propio servidor. `off` prohíbe todo sondeo |
| `KAZAMI_LOGS_ALLOW` | Otras carpetas donde el agente puede leer archivos de logs, por ejemplo `/srv/shop/logs,/opt/app/logs`. De forma predeterminada, solo `/var/log`. `off` prohíbe leer archivos |
| `KAZAMI_CHECKS_ALLOW` | En qué otras redes privadas puede el agente [comprobar direcciones](checks#quién-comprueba), por ejemplo `10.0.5.0/24`. `off` prohíbe todas las comprobaciones |
| `KAZAMI_PROCESSES` | Qué recoger de los [procesos](#procesos): `on` son los nombres de los programas y es el valor predeterminado; `args`, también los argumentos; `off`, nada |
| `KAZAMI_SMART` | `true` pregunta a los discos por su estado. Necesita más permisos; se explica más abajo |
| `KAZAMI_WATCH_…` | A quién avisa este agente [de que se ha caído el propio hub](alerts#si-se-cae-el-propio-hub) |
| `KAZAMI_HUB_CONNECT` | Adónde conectarse en lugar de la dirección del hub, por ejemplo `127.0.0.1:443` para un agente que está junto al hub |

### Un servidor sin Docker

El agente es un único programa, así que también puede funcionar como servicio de systemd. Pon `kazami-agent` en `/usr/local/bin` y el archivo de servicio ya preparado, `kazami-agent.service`, en `/etc/systemd/system`, y escribe la dirección del hub y la clave en `/etc/kazami-agent.env`. Después ejecuta `systemctl enable --now kazami-agent`.

### Podman

El agente ve los contenedores de Podman 4 y posteriores igual que los de Docker. Activa antes en el servidor el socket de Podman y el arranque de los contenedores tras un reinicio:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Después toma el comando del asistente, cambia `docker run` por `sudo podman run` y las líneas con `--restart` y `docker.sock` por estas:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

La línea `label=disable` hace falta donde esté activo SELinux: sin ella, el agente no puede acceder al socket. Si el agente funciona como servicio de systemd, basta con `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` en `/etc/kazami-agent.env`.

**Contenedores de un usuario corriente.** Cada usuario tiene su propio Podman, y el agente solo mira en uno. Ejecuta `systemctl --user enable --now podman.socket` con ese usuario, conecta el socket `/run/user/1000/podman/podman.sock` (con el número del usuario en lugar de 1000) y añade `--cap-add DAC_OVERRIDE` al comando: sin ese permiso no se puede abrir el socket de otro usuario.

### Salud de los discos

El agente ve desde el principio los arrays mdraid y los pools ZFS: si un array ha perdido un disco y si se está reconstruyendo. Para preguntar a un disco por su propio estado (SMART) necesita más permisos, así que de entrada está desactivado.

- **Un host nuevo**: activa **Salud de los discos (SMART)** en el asistente.
- **El servidor del hub**: vuelve a ejecutar el instalador con `--smart`.
- **El agente ya está en marcha**: elimina el contenedor y ejecuta el mismo comando con las líneas de abajo añadidas. La clave y el volumen no cambian.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Para el servicio de systemd, añade `KAZAMI_SMART=true` a `/etc/kazami-agent.env`, ejecuta `systemctl edit kazami-agent`, escribe las líneas de abajo y reinicia el servicio:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Importante.** `SYS_ADMIN` es un permiso amplio, parecido al de un administrador del sistema. El agente solo lo usa para leer, pero si te parece demasiado, deja SMART desactivado: los arrays y los pools se ven sin él.

El agente pregunta a los discos cada 10 minutos y no despierta a los que están en reposo. Mientras un disco duerme, ves su última respuesta. Con SMART obtienes también el espacio y los errores de los pools ZFS.

Los discos SAS y los que están detrás de una controladora RAID por hardware no se ven. Los discos virtuales no tienen estado de salud.

### Tarjetas gráficas

- **AMD e Intel** funcionan sin configurar nada. En Intel, el uso es la parte del tiempo en que la tarjeta no estaba en reposo.
- **NVIDIA** necesita el driver y NVIDIA Container Toolkit. Activa **Tarjeta gráfica NVIDIA** en el asistente o añade `--gpus all` al comando. Al servicio de systemd le basta el driver con su programa `nvidia-smi`.

El agente no despierta una tarjeta en reposo: su uso es cero.

## Página de un host

Abre un host de la lista para ver todas sus métricas: CPU, memoria, disco, red, carga media y temperatura. Si el servidor los tiene, también las tarjetas gráficas, los ventiladores y la batería. El periodo de los gráficos se elige arriba (1 h, 6 h, 24 h, 7 d); los datos se actualizan solos.

![Página de un host: gráficos y eventos](host.jpg)

Arrastra sobre cualquier gráfico para seleccionar un intervalo: se resalta en todos, y el botón **Logs de esta ventana** abre los logs del host justo de ese periodo.

El botón **Ampliar** muestra solo ese intervalo.

Los gráficos están uno debajo de otro y comparten el eje de tiempo: pasa el ratón por uno y verás qué pasaba en los demás en ese momento. La línea de puntos es la misma hora de ayer o, en periodos de más de un día, de hace una semana. Si el host dejó de responder, ese tiempo aparece en rojo en todos los gráficos.

A la derecha de los gráficos están los eventos del host, los contenedores que más lo cargan, el estado de sus discos, los logs que se recogen y los datos del servidor.

### Procesos

Debajo de los gráficos de CPU y memoria ves qué programas cargaban el servidor. Arrastra sobre un pico y la lista mostrará quién lo causó, aunque fuera anoche. Sin selección, muestra los últimos cinco minutos.

- **Una línea es un programa.** Veinte procesos `php-fpm` en un contenedor son una sola línea con el número 20.
- **Junto al nombre** está el contenedor, con un enlace, o la unidad de systemd.
- **La CPU** es la media del intervalo elegido; el 100 % es un núcleo. **La memoria** es la máxima de ese intervalo; lo que comparten los procesos de un programa se cuenta una sola vez.
- **Solo los que se notan.** El agente envía los diez primeros por CPU y los diez primeros por memoria, a partir del 1 % de un núcleo o de 50 MB. Que un programa no esté en la lista no significa que no esté en el servidor.
- **Los procesos breves**, como los pasos de una compilación, aparecen como carga del programa que los lanzó.

La página de un contenedor tiene la misma lista si en él trabaja más de un programa. Para los dashboards hay dos métricas predefinidas, **CPU de procesos** y **Memoria de procesos**, y también puedes preguntar a Kazami AI: «¿qué cargaba db-01 a las tres de la madrugada?».

De forma predeterminada, el agente envía solo los nombres de los programas, porque en los argumentos puede haber contraseñas. Si necesitas los argumentos, pon `KAZAMI_PROCESSES=args` en el propio servidor. El agente oculta todo lo que parece una contraseña antes de enviar nada, pero es imposible reconocer todos los secretos. `KAZAMI_PROCESSES=off` lo desactiva. Ninguna de las dos cosas se puede cambiar desde el hub.

El kernel solo dice cuánto leen y escriben en disco los procesos si hay permiso `SYS_PTRACE`: añade `--cap-add SYS_PTRACE` al comando del agente. Ese permiso deja leer la memoria de cualquier programa del servidor, así que no lo des sin necesidad.

### Logs de archivos

¿Un programa escribe sus logs en un archivo y no en el stdout de un contenedor? El agente también los lee.

1. Haz clic en **Configurar** en la tarjeta **Logs** de la página del host.
2. Elige un archivo entre los que ha encontrado el agente o haz clic en **Añadir archivo** e introduce la ruta completa. Puede llevar `*` y `?`: `/var/log/nginx/*.log`.
3. Revisa el nombre: con él aparecerán las líneas en **Logs**. Si es el nombre de un servicio sin contenedor, las líneas estarán también en la página de ese servicio.
4. Guarda. En medio minuto verás junto al archivo si el agente lo está leyendo y, si no, por qué.

Kazami extrae por sí solo los campos de los archivos de nginx, Postgres y MySQL: puedes buscar `status:>=500` o contar líneas por `path`. De eso se encarga el interruptor que hay bajo el archivo; basta con activarlo una vez.

- **Las líneas antiguas** no se envían: solo la última hora y, a partir de ahí, todo lo nuevo.
- **La rotación** no pierde líneas. Con `copytruncate`, no comprimas la copia enseguida (`delaycompress`): el agente lee de ella las últimas líneas. Tras un reinicio, sigue por donde iba.
- **Las entradas de varias líneas**, como un error con su stack, llegan como una sola.
- **Los archivos comprimidos** (`.gz`) y los binarios no se leen.
- Un host puede tener hasta 20 rutas y 100 archivos.

**Otras carpetas.** El agente solo lee `/var/log`: de lo contrario, quien entrara en el hub podría leer cualquier archivo del servidor. Las demás carpetas las permite el dueño del servidor, en el propio servidor:

- **Un host nuevo**: indícalas en **Carpetas con logs**, en el asistente.
- **El servidor del hub**: añade la línea `KAZAMI_LOGS_ALLOW=/srv/shop/logs` a `/opt/kazami/.env` y ejecuta allí `docker compose up -d`.
- **Un agente que ya está en marcha**: elimina su contenedor y ejecuta el mismo comando con `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs` añadido. La clave y el volumen no cambian.

El agente no abre un enlace que lleve fuera de una carpeta permitida.

### Discos y arrays

La sección aparece cuando el agente conoce discos, arrays RAID o pools ZFS. Lo que requiere atención va primero.

| Estado | Qué significa | Qué hacer |
| --- | --- | --- |
| **en buen estado** | Todo va bien | — |
| **sin redundancia** | El array o el pool funciona, pero no aguantará otro fallo, o el pool tiene errores | Cambia el disco que se ha perdido |
| **a punto de fallar** | El propio disco dice que ya toca cambiarlo | Revisa la copia de seguridad y cambia el disco |
| **averiado** | El array o el pool se ha detenido | Recupera los datos |
| **sin datos** | El disco no informa de su estado | — |

Los sectores pendientes de reasignar y los ilegibles son mala señal, aunque el propio disco se considere en buen estado.

### Mover o quitar un host

El botón **Gestión**, en la parte superior de la página, lo ven quienes pueden modificar hosts.

- **Proyecto del host.** Los datos nuevos van al proyecto elegido; los gráficos anteriores se quedan en el de antes. Lo que elijas aquí prevalece sobre la clave del agente: la clave solo decide en la primera conexión.
- **Quitar host.** El host desaparece de las listas y su agente deja de enviar datos. Las métricas ya recogidas se conservan hasta que acabe su retención.

Si cambias `KAZAMI_HOSTNAME`, sigue siendo el mismo host y los enlaces antiguos funcionan. En los gráficos, los datos con el nombre anterior quedan aparte.

## Servicios

Un **servicio** es un programa, por ejemplo una API o una base de datos, tenga los contenedores que tenga. No hay que configurar nada, Kazami encuentra los servicios por sí solo:

- **Docker Compose y Podman**: un servicio del archivo compose. Si tiene varios contenedores en un servidor, sigue siendo un solo servicio.
- **Docker Swarm**: un servicio de un stack con sus contenedores en todos los servidores.
- **Un contenedor sin Compose**: un servicio con el nombre del contenedor.
- **OTLP**: un programa que envía sus propias métricas, logs y trazas, según su `service.name`.

La página de un servicio reúne en un mismo eje de tiempo las peticiones, la carga de todos sus contenedores y los logs. Las peticiones, los errores y el tiempo de respuesta aparecen si el programa envía trazas o métricas HTTP por OTLP. Debajo de los gráficos están los errores frecuentes de los logs; a la derecha, los eventos, los hosts, los contenedores y las fuentes de datos. **«2 de 3 contenedores en marcha»** cuenta los contenedores que ha encontrado Kazami: uno eliminado desaparece de los dos números.

### Métricas de bases de datos y nginx

Kazami reconoce **PostgreSQL**, **MySQL** y MariaDB, **Redis** y Valkey, y **nginx** por la imagen del contenedor. Para ellos hay gráficos y reglas predefinidos: conexiones, consultas, aciertos de caché, memoria, tamaño de las bases.

1. Abre el servicio y haz clic en **Conectar métricas**.
2. Ejecuta el comando que se muestra. Crea un usuario que solo puede leer estadísticas, con la contraseña ya generada. En nginx es un bloque de configuración.
3. Haz clic en **Verificar**. Si algo falla, Kazami lo dice con palabras: no hay conexión, la contraseña no es válida, falta un permiso.
4. Haz clic en **Ver los gráficos**. También se activan las reglas predefinidas. Cada una cubre todos los programas de ese tipo del proyecto.

No hay que instalar nada: la base de datos la lee el agente del mismo host. Tampoco hace falta publicar su puerto.

- **Un programa sin contenedor.** En **Servicios**, haz clic en **Añadir servicio** y elige el programa y el host.
- **Tu propia imagen.** Si Kazami no ha reconocido el programa, haz clic en su tipo, bajo el nombre del servicio, y elige el correcto. La etiqueta de contenedor `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) hace lo mismo.
- **Ya hay un exporter.** En la ventana, haz clic en **¿Ya hay un exporter que recoge las métricas?** y elige su fuente.
- **Tus propios gráficos.** **Copiar a dashboards** crea una copia de la página que puedes modificar. La página original se actualiza junto con Kazami.

#### Dónde se guarda la contraseña

Normalmente la guarda el hub, cifrada. Si no te conviene, elige **En un archivo del host**: pon la contraseña en un archivo de `/etc/kazami/secrets` e indica a Kazami solo el nombre del archivo. El agente la lee y nunca la envía al hub. Si cambias la contraseña, basta con corregir el archivo.

#### Qué puede hacer el agente

- PostgreSQL, MySQL y Redis se leen con exporters de Prometheus. Ya están en la imagen del agente y solo se ejecutan mientras haya conectada una base de datos de ese tipo. Si el agente funciona como servicio de systemd, descomprime el archivo `kazami-exporters` de la release en `/usr/local/lib/kazami-agent`.
- Un exporter no recibe los permisos del agente: no puede acceder a los archivos del servidor ni a Docker. Para eso hace falta Linux 5.13 o posterior. En los kernels anteriores al 6.7, sus conexiones salientes no se limitan al puerto de la base de datos.
- No hay estadísticas por tabla: en una base de datos grande son decenas de miles de series. Si las necesitas, ejecuta tu propio postgres_exporter y conéctalo como fuente.
- Si has compilado tu propio exporter, indícalo en el servidor: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, y lo mismo con `MYSQL` y `REDIS`. Tiene que ser un binario estático.

### Un servicio en varios servidores

El mismo archivo compose en dos servidores aparece en Kazami como dos servicios: casi siempre son programas distintos. Si es un solo programa, haz clic en **Unir** en la página del servicio y la carga y los gráficos serán comunes. **Separar por host** lo deshace. Los enlaces antiguos funcionan en ambos casos. Los servicios de Swarm se unen solos.

### Vincular datos OTLP con contenedores

Si un programa envía el id de su contenedor (el atributo `container.id`, que muchos SDK añaden), Kazami muestra sus datos en la página del servicio por sí solo. Si no, abre el servicio del programa, haz clic en **Elegir sus contenedores** y escoge el que corresponda. El icono que hay junto a la fuente quita el vínculo. Lo que elijas prevalece sobre el vínculo automático.

### Servicios o contenedores en el menú

El menú de la izquierda muestra una de las dos listas; la otra está en la pestaña de al lado. Se elige en **Ajustes → General → Servicios y contenedores**, para toda la organización. Las organizaciones nuevas empiezan con **Servicios**. Si cada programa tiene un solo contenedor, es más cómodo **Contenedores**.

## Contenedores

En la parte inferior de la página de un host están sus contenedores con las métricas principales. Para verlos de todos los hosts, ve a **Contenedores**.

Estados de un contenedor:

| Estado | Qué significa |
| --- | --- |
| **En marcha** | Todo va bien. |
| **Healthcheck fallido** | El contenedor está en marcha, pero su healthcheck falla. |
| **Bucle de reinicios** | El contenedor se cae y se reinicia una y otra vez. |
| **Caído** | El contenedor terminó con un error. |
| **Detenido** | El contenedor terminó sin errores o se detuvo a mano. |
| **Sin conexión** | El agente del host no responde, así que no se conoce el estado. |

Un bucle de reinicios son tres reinicios o más en 10 minutos. La columna **Reinicios** muestra cuántos hubo en la última hora.

Un contenedor caído dice por qué falló: el código de salida, la falta de memoria y la última línea que escribió. Si esa línea no se debe mostrar, ponle al contenedor la etiqueta `kazami.logs=false`.

Un contenedor eliminado desaparece de las listas al momento. Si falló antes de que lo eliminaran, se queda un día más para que no se te escape.

Haz clic en un contenedor para ver sus detalles, gráficos, logs y **Eventos**: arranques, caídas y reinicios de los últimos 30 días. Si está fallando ahora mismo, el tiempo desde que empezó el fallo aparece resaltado en todos los gráficos.

### Control de contenedores

Desde su página, un contenedor se puede **iniciar**, **detener** y **reiniciar**. De entrada está desactivado: el permiso se da en el propio servidor y nadie puede activarlo desde Kazami, ni siquiera el propietario.

- **Un host nuevo**: activa **Permitir el control** en el asistente.
- **El servidor del hub**: vuelve a ejecutar el instalador con `--actions`.
- **El agente ya está en marcha**: elimina el contenedor del agente y ejecuta el mismo comando con `-e KAZAMI_ACTIONS=true` añadido. La clave y el volumen no cambian.

Los botones los ven el propietario, los administradores y quienes tengan en su rol el permiso **Control de contenedores**. Un ingeniero no lo tiene de forma predeterminada. Ni los tokens de API, ni Kazami AI, ni los asistentes conectados por MCP pueden controlar contenedores.

Para detener o reiniciar hay que confirmar con un segundo clic. Cada acción queda en el **Registro de auditoría**: quién hizo qué y cuándo y, si falló, por qué. Si el agente no contesta en 10 segundos, la orden se cancela y ya no se ejecutará más tarde.

Para prohibirlo en un contenedor concreto, ponle la etiqueta `kazami.actions=false`. El hub y el agente ya la llevan. Kazami no puede eliminar contenedores, cambiar su configuración ni abrir un terminal en ellos.

> **Importante.** Con este permiso, quien entre en el hub puede detener contenedores del servidor. Actívalo solo donde de verdad lo necesites y pide a tu equipo que active el segundo factor.

### Docker Swarm

Pon un agente en cada servidor del clúster: solo ve los contenedores del suyo. No hay que configurar nada.

- Un contenedor se llama por su puesto en el servicio: `shop_api.2` es el segundo contenedor del servicio `api` del stack `shop`. Cuando Swarm lo sustituye por otro nuevo, el historial y los gráficos continúan con el mismo nombre.
- En **Contenedores**, la agrupación **Stack** reúne los stacks de Swarm y los proyectos de Compose, y **Servicio**, todos los contenedores de un servicio.
- Swarm no reinicia un contenedor caído, sino que crea otro. Kazami lo cuenta como reinicio, así que aquí también se ven los bucles de reinicios.
- Estos contenedores no tienen botones de control: Swarm pondría enseguida otro en lugar del detenido. Actúa sobre el propio servicio, por ejemplo con `docker service update --force shop_api`.
- Para ver el clúster en conjunto, con sus servidores, el número necesario de contenedores y lo que no arranca, activa los [clústeres](clusters). Allí se explica también cómo conectar Kubernetes.
