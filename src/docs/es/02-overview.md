---
title: Resumen
description: La página principal: tres vistas y cómo montar tu propio conjunto de widgets.
---

**Resumen** es la primera página que ves al iniciar sesión. Responde a una sola pregunta, «¿va todo bien ahora mismo?», y te lleva directamente al problema.

## Tres vistas del resumen

La vista se elige en **Ajustes → General → Resumen**. Es un ajuste personal: cada usuario tiene la suya. Si no ves los ajustes de la organización, puedes elegirla también en tu perfil.

| Vista | Para qué sirve |
| --- | --- |
| **Clásico** | Gráficos de los hosts en el periodo elegido, alertas, contenedores, canales de notificación y fuentes. |
| **Sencillo** | El estado del sistema en una pantalla: qué está roto, dónde faltan recursos, qué hosts tienen problemas. Va bien tanto para desarrolladores como para quien está de guardia. |
| **A medida** | Tu propio conjunto de widgets: las métricas, los hosts, los proyectos, los logs, los enlaces y las notas que necesites. |

![Resumen sencillo: estado, problemas, recursos y hosts](overview.jpg)

## Vista sencilla

Arriba está la línea de estado: **Todo funciona**, **Funciona con avisos** o **Hay fallos**. Al lado, los contadores de hosts, contenedores, alertas y errores en los logs de la última hora: cada uno lleva a su sección.

- **Requiere atención**: alertas disparadas, contenedores caídos, canales que no entregan y fuentes sin proyecto. Lo más urgente va primero.
- **Recursos**: para la CPU, la memoria, el disco y la carga media ves el host más cargado y cuántos más superan el umbral. La carga media se calcula respecto al número de núcleos, así que se pueden comparar máquinas de distinto tamaño.
- **Hosts**: una tabla con los hosts con problemas y las máquinas más cargadas al principio.

> **Consejo.** Kazami nunca hace la media entre hosts: una media oculta el problema. Siempre ves la máquina concreta.

## Vista a medida

1. Elige la vista **A medida** y haz clic en **Personalizar**, en la parte superior de la página.
2. **Añadir widget** abre el catálogo: una métrica como número o gráfico, los hosts más cargados, un mapa de hosts, un host o un proyecto concreto, errores en los logs, enlaces, una nota.
3. En el modo de edición, cada widget tiene un tamaño (S, M, L, XL), flechas para cambiarlo de sitio, ajustes y un botón para quitarlo. También puedes arrastrarlo por el tirador.
4. Cada cambio se guarda al momento y verás la misma disposición en otro ordenador. **Listo** cierra el modo de edición.

¿Has quitado algo sin querer? Abajo aparece un botón para deshacerlo. **Restablecer** recupera el conjunto inicial.
