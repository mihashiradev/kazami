---
title: Primeros pasos
description: Qué es Kazami, de qué partes consta y qué hacer el primer día.
---

Kazami recoge las métricas, los logs y el estado de los contenedores de tus servidores y lo muestra todo en un mismo sitio. Cuando algo falla, envía una alerta adonde la vayas a ver.

![Resumen: la salud de todo el sistema en una pantalla](overview.jpg)

## De qué partes consta Kazami

| Parte | Qué es |
| --- | --- |
| **Hub** | El servidor de Kazami: recibe los datos, los guarda y sirve esta interfaz. |
| **Agente** | Un contenedor pequeño en cada host. Recoge las métricas del sistema y de los contenedores, además de los logs de estos. |
| **Host** | Una máquina con el agente: un servidor, una máquina virtual, una Raspberry Pi. |
| **Fuente** | Todo lo que envía datos sin agente: OpenTelemetry, Prometheus, syslog. |
| **Proyecto** | Un grupo de hosts y fuentes, por ejemplo, Production, Staging o Edge. Cada proyecto tiene sus propios miembros y alertas. |

## Por dónde empezar

1. **Añade un host.** El servidor en el que el script ha instalado el hub ya está en la lista. Para los demás, ve a [Hosts](hosts) → **Añadir host**. El asistente te da un solo comando `docker run`: ejecútalo en el servidor y el host aparecerá en la lista en un minuto.
2. **Reparte los hosts por proyectos.** Así las alertas y las notificaciones llegan a quien corresponde.
3. **Configura las notificaciones.** En **Alertas → Notificaciones**, añade un canal: Telegram, Slack, Discord, correo o webhook. Más detalles en [Alertas y notificaciones](alerts).
4. **Invita a tu equipo.** **Ajustes → Usuarios → Invitar**. Los roles se explican en [Ajustes y accesos](settings).

> **Consejo.** La forma más rápida de moverte por Kazami es la búsqueda: pulsa <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> en Mac) o <kbd>/</kbd> y empieza a escribir el nombre de un host, un contenedor o una sección.

## Qué significan los colores

- **Verde**: todo va bien.
- **Naranja**: aviso. Un valor supera su umbral o hay una alerta sin reconocer.
- **Rojo**: fallo. Un host no responde, un contenedor se ha caído o hay una alerta crítica disparada.
- **Gris**: no hay datos o el elemento está desactivado.

Los colores significan lo mismo en todas partes: en el resumen, en la lista de hosts, en los gráficos y en las alertas.
