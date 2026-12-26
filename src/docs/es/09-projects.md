---
title: Proyectos
description: Cómo agrupar hosts y dar acceso a tu equipo.
---

Un **proyecto** reúne los hosts, los contenedores, las fuentes y las alertas de un sistema o un entorno. Suele ser Production, Staging, un producto concreto o una sede.

## Dentro de un proyecto

Cada proyecto tiene sus propias pestañas:

- **Resumen**: la salud del proyecto y lo que requiere atención;
- **Hosts**, **Servicios** y **Contenedores**: solo las máquinas y los programas de este proyecto;
- **Alertas**: las reglas del proyecto y las alertas disparadas;
- **Ajustes**: nombre, descripción, retención de datos, miembros, fuentes y claves de ingesta.

## Miembros y roles

Puedes invitar a alguien a un proyecto con un rol propio de ese proyecto:

| Rol | Qué puede hacer |
| --- | --- |
| **Propietario** | Todo, incluso eliminar el proyecto. |
| **Administrador** | Miembros, claves, reglas de alerta. |
| **Ingeniero** | Hosts, dashboards, silencios y reconocimiento de alertas. |
| **Lector** | Solo lectura. |

> **Consejo.** El rol en un proyecto se suma al de la organización. Por ejemplo, un desarrollador puede ser lector en toda la organización e ingeniero en su propio proyecto.

## Cambiar de proyecto

El proyecto se elige encima del menú de la izquierda. La elección se aplica al resumen, los hosts, los contenedores, los dashboards, los logs y las alertas; no afecta a las consultas de **Métricas**. **Gestionar proyectos**, en la misma lista, abre todos los proyectos con su estado.
