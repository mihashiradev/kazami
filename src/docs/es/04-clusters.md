---
title: Clústeres
description: Docker Swarm y Kubernetes en conjunto. Servidores, servicios, cuántos contenedores hacen falta y por qué hay menos.
---

El agente de un servidor solo ve sus propios contenedores. La sección **Clústeres** añade lo que sabe el propio clúster: qué servidores lo forman, cuántos contenedores necesita cada servicio y qué no arranca. Por ahora Kazami entiende **Docker Swarm** y **Kubernetes**: el normal, k3s, RKE2 y los de las nubes.

## Cómo activarlos

Los clústeres están desactivados hasta que los pidas. El propietario del hub los activa en el asistente de configuración o, más tarde, en **Ajustes → Datos y copias**, en el bloque **Funciones**. La sección **Clústeres** aparece entonces en el menú.

Mientras están desactivados, los agentes no preguntan nada sobre el clúster, y sus hosts y servicios se ven como siempre.

## Conectar Docker Swarm

- **Los agentes ya están en los servidores.** No hay que hacer nada: el clúster aparece en un minuto. Basta con un agente en al menos un manager.
- **Todavía no hay agentes.** Haz clic en **Conectar clúster** y ejecuta el comando en un manager. Swarm instala el agente en cada servidor, también en los que se unan después.

> El agente solo lee. La descripción de un servicio incluye variables de entorno, en las que puede haber contraseñas: el agente las descarta y nunca las envía al hub.

### Si no ves el clúster

Solo los managers saben de Swarm. Si el agente está únicamente en los workers, la página lo dice y los nombra. Instala el agente en cualquier manager.

Si hay agentes en varios managers, uno de ellos informa sobre el clúster. Cuando deja de responder, el hub se lo pide a otro en un par de minutos.

## Conectar Kubernetes

Aquí trabajan dos partes de un mismo agente: un pod en cada nodo y otro más, `kazami-cluster`, que informa sobre el clúster en conjunto.

Abre **Clústeres → Conectar clúster → Kubernetes**, elige un proyecto y dónde se ejecuta el clúster, y lanza el comando donde tengas configurado `kubectl`. La ventana espera los primeros datos y abre la página del clúster, normalmente en menos de un minuto.

- **Helm** es un solo comando, que también sirve para actualizar el agente. Todos los ajustes están en [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** hace lo mismo sin Helm: un archivo ya preparado y la clave en un Secret.

> El agente solo lee. No tiene acceso a los Secrets ni a los ConfigMaps, no puede ejecutar comandos en los pods y no cambia nada. Descarta las variables y los argumentos de los pods y nunca los envía al hub.

El agente de un nodo necesita las carpetas del servidor: de ahí toma las métricas y los logs. Si el clúster no se las da a los pods, permítelo para el namespace `kazami`: el comando está en la misma ventana.

- **GKE Autopilot, EKS Fargate.** No dejan instalar nada en los nodos, así que solo funciona `kazami-cluster`. Se ven el estado, los eventos y las causas, pero no la carga de los nodos ni los logs de los pods.
- **OpenShift.** Elígelo en la ventana: el chart añade el permiso que necesita.

### En qué se diferencia de Swarm

- **Nombres de los contenedores.** Los nombres de los pods son aleatorios, así que un contenedor se llama por el número de su puesto: `shop_api.1`. Un pod nuevo ocupa el puesto del anterior y los gráficos continúan. El nombre del pod está en la página del contenedor y en los logs, y se puede buscar por él.
- **Los avisos de Kubernetes** se guardan en los logs, con el tipo de fuente **Kubernetes**. El propio clúster solo los recuerda durante una hora, más o menos.
- **Una actualización está atascada.** Si la versión nueva no arranca y funciona la anterior, la página lo dice.
- **Los volúmenes** muestran cuánto espacio tienen ocupado. **Las tareas programadas**, cómo acabó la última ejecución.
- **La etiqueta `cluster`** está en todas las métricas de nodos y pods.
- Los contenedores no se pueden iniciar ni detener desde Kazami: en Kubernetes eso lo decide el propio clúster.

### Si falta algo

- **«Todavía no hay datos del clúster en conjunto»**: revisa el pod `kazami-cluster` en el namespace `kazami`.
- **«El clúster no deja al agente leer»**: el rol `kazami-cluster` tiene menos permisos de los necesarios. Vuelve a ejecutar el comando de la ventana.
- **«Otro agente fuera de Kubernetes vigila el nodo»**: en el servidor sigue habiendo un agente en Docker. Quítalo; si no, los datos llegan dos veces.
- **Los contenedores no tienen gráficos**: el agente del nodo no puede consultar el kubelet. La causa está en la página del host.

## La página de un clúster

Arriba está el estado en una frase: «Funciona, pero 2 servicios están incompletos». Debajo:

- **Qué no arranca**: el servicio, la causa y cuántos contenedores faltan.
- **General**: los servidores, los contenedores necesarios y en marcha, y la carga de los servidores en un mismo eje de tiempo. Al lado están los eventos del clúster de los últimos 30 días.
- **Servidores**: rol, estado y carga. Los que están en mantenimiento aparecen marcados.
- **Servicios**: cuántos contenedores hay en marcha de los necesarios. También aparecen los servicios sin ningún contenedor.
- **Volúmenes**: qué volúmenes necesitan los servicios y dónde se ejecutan estos.

| Causa | Qué revisar |
| --- | --- |
| No hay ningún servidor adecuado | Si hay memoria y núcleos suficientes y si las restricciones de ubicación son demasiado estrictas |
| La imagen no se descarga | El nombre y el tag de la imagen, y el acceso al registry desde los servidores |
| Se cae al arrancar | Las últimas líneas del log del servicio y el código de salida |
| El healthcheck falla | El propio healthcheck y el tiempo que el programa necesita para arrancar |
| No arranca | Los volúmenes, los puertos y las redes en la descripción del servicio |

En la página de un servicio aparece «2 de 3 necesarios en marcha»; en la de un host, su rol en el clúster. Las listas de hosts y servicios se pueden filtrar por clúster.

## Alertas

Las reglas vienen ya preparadas, una por cada tipo de problema. El mensaje incluye la causa, el código de salida y la última línea que escribió el programa:

- **No hay servidor para un servicio** durante más de dos minutos.
- **Un contenedor se cae una y otra vez**: tres caídas en 10 minutos.
- **Un servicio está incompleto** durante más de cinco minutos. Una actualización normal tarda menos.
- **Una imagen no se descarga** durante más de dos minutos.
- **Una actualización está atascada**: la versión nueva lleva más de cinco minutos sin arrancar y funciona la anterior.
- **Un volumen se está llenando**: lleva más de cinco minutos por encima del 90 %. Los volúmenes en el disco de un nodo no cuentan: de ellos se ocupa la regla de los discos.
- **Una tarea ha fallado**: la última ejecución terminó con un error.
- **Un servidor del clúster no responde** durante más de dos minutos. Si su agente tampoco responde, recibes una sola alerta, la del host.

Cada problema da una sola alerta: si un pod se reinicia a menudo o no pasa su probe, no llega otra diciendo que el servicio está incompleto.

Si sacas un servidor del clúster y lo apagas, no es un incidente: desaparece de la lista de hosts sin ninguna alerta. Cuando lo vuelvas a encender, reaparecerá solo con todo su historial.

En tus propias reglas y gráficos puedes usar las métricas `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` y `cluster_node_ready`, con las etiquetas `cluster`, `namespace` y `service`.

## Kazami AI

Pregunta con tus propias palabras: «¿por qué no arranca api en production?». Kazami AI ve el estado del clúster, las causas, los volúmenes, las tareas y los eventos, siempre dentro de lo que puedes ver tú.

## Nombre y eliminación

El primer clúster se llama `swarm` o `kubernetes`. Puedes renombrarlo en el menú de su página: las métricas y las alertas continuarán con el nombre nuevo.

Un clúster que lleva un tiempo sin enviar datos se puede quitar. Los hosts, los servicios y las métricas se conservan.
