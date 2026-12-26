---
title: Preguntas frecuentes y atajos de teclado
description: Respuestas breves a las dudas habituales.
---

## Atajos de teclado

| Teclas | Acción |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> o <kbd>⌘</kbd> <kbd>K</kbd> | Buscar hosts, contenedores, alertas, dashboards, secciones y documentación |
| <kbd>/</kbd> | También abre la búsqueda si el cursor no está en un campo de texto |
| <kbd>Esc</kbd> | Cerrar una ventana, un menú o los detalles de una línea de log |

## Dudas habituales

### Un host se ha quedado sin conexión. ¿Qué reviso?

Comprueba que el contenedor del agente esté en marcha: `docker ps | grep kazami-agent`. Si lo está, mira si el servidor llega a la dirección del hub y si un firewall bloquea el puerto de ingesta.

Después mira qué dice el propio agente: `docker logs kazami-agent`. Ahí está la causa: una clave incorrecta, una dirección inaccesible o que el host se ha quitado de Kazami.

### ¿Por qué no me ha llegado una notificación?

Revisa tres cosas: que la alerta esté de verdad **disparada** y no **pendiente**; que no tenga un **Silencio**; y que la ruta de **Alertas → Notificaciones** lleve al canal correcto. El botón **Probar** del canal muestra si los mensajes llegan.

### ¿Cómo actualizo Kazami?

El hub informa de las versiones nuevas en **Ajustes → General**. Lo que hay que hacer después está en [Instalar y actualizar el hub](install#actualización).

### ¿Cuánto tiempo se conservan los datos?

El que indiques en **Ajustes → Datos y copias → Retención**. Un proyecto puede tener su propia retención. Si las métricas antiguas se reducen, un gráfico de varios meses muestra medias en lugar de cada punto: lo indica un aviso debajo del gráfico.

### ¿Cómo cambio el idioma de la interfaz?

**Ajustes → General → Idioma**. La página se recargará en el idioma elegido.

### ¿Cómo activo el tema oscuro?

Haz clic en tu nombre, abajo a la izquierda, y elige **Oscuro**. **Sistema** sigue el tema de tu ordenador. La elección se guarda en este navegador; en otro hay que hacerla aparte.

### ¿Dónde cambio la contraseña o activo el segundo factor?

En **Perfil**: el menú de la cuenta, abajo a la izquierda → **Perfil**.
