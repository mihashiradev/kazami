---
title: Ajustes y accesos
description: Usuarios, roles, acceso con SSO, correo, retención de datos, copias de seguridad y registro de auditoría.
---

Los ajustes de la organización están disponibles para los administradores y el propietario: **Ajustes**, al final del menú de la izquierda.

![Ajustes → General](settings.jpg)

## General

- **Organización**: nombre, URL pública del hub, correo de contacto.
- **Idioma**: el idioma de la interfaz. Es un ajuste personal y se aplica en este navegador.
- **Hora**: zona horaria, primer día de la semana, formato de hora.
- **Resumen**: qué vista de la página principal ves.
- **Servicios y contenedores**: cuál de las dos listas aparece en el menú de toda la organización; se explica en [Hosts, servicios y contenedores](hosts).
- **Servidor de correo**: por él salen las invitaciones, los cambios de contraseña y las notificaciones. Guarda los ajustes y haz clic en **Enviar un correo de prueba**. Si cambias la dirección del servidor, hay que volver a introducir la contraseña.
- **Hub**: la versión y las direcciones para los agentes y los programas. Los propietarios del hub ven además cuánto ocupan los datos y cuánto queda libre en el disco, se enteran de las versiones nuevas y pueden cambiar el detalle del log. Cómo actualizar se explica en [Instalar y actualizar el hub](install).

## Usuarios y roles

**Usuarios → Invitar**: introduce las direcciones de correo y un rol. La invitación llega por correo.

Roles de la organización:

| Rol | Qué puede hacer |
| --- | --- |
| **Propietario** | Acceso completo, incluso para eliminar la organización. |
| **Administrador** | Todo salvo la propiedad de la organización. |
| **Ingeniero** | Hosts, dashboards, reglas, respuesta a alertas. No puede controlar contenedores. |
| **Lector** | Solo ve gráficos, logs y alertas. |

En **Roles y permisos** puedes crear un rol propio y elegir **Sin acceso**, **Ver** o **Editar** para cada área.

## Acceso con SSO

**Acceso con SSO** conecta Keycloak, Okta, Google Workspace, Azure AD y otros proveedores por OIDC o SAML. Cuando lo tengas configurado, haz clic en **Probar**: Kazami intentará iniciar sesión con un usuario de prueba.

> **Importante.** El acceso con contraseña se puede desactivar en **Seguridad**, pero solo después de probar el SSO con éxito: de lo contrario, nadie podría entrar.

## Seguridad

Longitud de la contraseña, segundo factor obligatorio, duración de la sesión y acceso por IP. Aquí se indica también cuánto tiempo conservar el registro de auditoría.

## Registro de auditoría

La página **Registro de auditoría** muestra quién cambió qué en la organización, así como los inicios de sesión aceptados y rechazados. Filtra las entradas por persona, tema y periodo. Los cambios de los ajustes muestran el valor anterior y el nuevo. **Descargar CSV** exporta lo que hayas filtrado.

## Datos

- **Retención**: cuántos días conservar las métricas, los logs y las trazas. Un proyecto puede tener su propia retención para las métricas y los logs.
- **Funciones**: qué está activado en todo el hub, para todas sus organizaciones. Se elige por primera vez en el asistente de configuración y se cambia aquí. Este bloque lo ven los propietarios de la primera organización que se creó.
  - **[Trazas](data#trazas)**. Si están desactivadas, la sección desaparece del menú y el hub rechaza las trazas de los programas. Las ya guardadas se quedan hasta que acabe su retención; **Eliminar ahora** las borra al momento.
  - **[Comprobaciones de disponibilidad](checks)**. Si están desactivadas, nadie consulta las direcciones, y tampoco funcionan la sección, las reglas predefinidas ni las páginas de estado. Los ajustes y el historial se conservan.
  - **[Clústeres](clusters)**. Muestran Docker Swarm y Kubernetes en conjunto. Si los desactivas, desaparecen la sección y las reglas predefinidas; los hosts y los servicios se ven como siempre.
- **Reducir las métricas antiguas**: los puntos anteriores al plazo elegido se sustituyen por medias de 5 minutos o de una hora. Los gráficos de varios meses cargan antes y ocupan varias veces menos. Los máximos se guardan aparte, así que `max_over_time` sigue mostrando los picos breves.

En las organizaciones nuevas la reducción está activada: a partir de 7 días y con un paso de 5 minutos. En las que ya existían antes de la actualización, tienes que activarla tú.

> **Importante.** Tras la reducción, los puntos originales no se pueden recuperar. Por eso el hub pide confirmación para activarla y para elegir un plazo más corto.

## Copias de seguridad

Una copia de seguridad es una copia de todo el hub: los ajustes, las métricas y los logs de todas las organizaciones. La gestionan los propietarios de la primera organización que se creó.

1. Rellena **Almacenamiento de copias**: Amazon S3, Cloudflare R2 o cualquier almacenamiento compatible con S3 (MinIO, Backblaze B2, Wasabi y otros).
2. Haz clic en **Probar conexión**. El hub verifica paso a paso la dirección, las claves, el bucket, la escritura, la lectura y la eliminación. Después haz clic en **Guardar**.
3. Activa **Hacer copias de seguridad** y elige la hora y cuántas copias conservar.

El hub solo envía lo que todavía no está en el almacenamiento, así que la segunda copia y las siguientes son rápidas. Aun así, cada copia está completa: para restaurarla no hacen falta las demás. Si andas justo de espacio, elige una copia sin logs o solo con los ajustes. Las trazas no entran en la copia hasta que actives **Copiar las trazas**: son grandes y pronto quedan obsoletas.

Si una copia falla, el hub lo vuelve a intentar a los 15 minutos. Si falla otra vez, los propietarios del hub reciben un correo y en **Alertas** aparece **No hay ninguna copia de seguridad reciente del hub**.

> **Importante.** Las copias de seguridad se cifran con `KAZAMI_SECRET_KEY`, del entorno del hub. Guarda una copia de la clave fuera del hub y lejos de las propias copias. Sin ella no se pueden abrir.

### Restaurar el hub

La máquina nueva necesita la misma clave, acceso al almacenamiento y un directorio de datos vacío:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Para Amazon S3, usa `--region` en lugar de `--endpoint`. Después inicia el hub como siempre. Todo el mundo tendrá que volver a iniciar sesión. Si el hub antiguo sigue en marcha, detenlo: de lo contrario, los dos enviarán notificaciones.

Opciones útiles:

| Opción | Qué hace |
| --- | --- |
| `--list` | Muestra qué copias hay. |
| `--verify-only` | Descarga y verifica una copia sin cambiar nada. |
| `--backup` | Usa la copia indicada en lugar de la última. |
| `--project acme/shop` | Recupera los datos de un solo proyecto con el hub detenido. |

Verifica una copia con `--verify-only` al menos una vez al mes.

### Copia de seguridad sin S3

`kazami-hub backup --to /mnt/backup` copia el hub a un directorio, por ejemplo en otro disco. Para ello hay que detener el hub. Se restaura con el mismo comando: `kazami-hub restore --from /mnt/backup`.
