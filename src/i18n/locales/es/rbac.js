// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Sin acceso',
    read: 'Ver',
    write: 'Editar',
  },
  resources: {
    hosts: { label: 'Hosts y agentes', hint: 'Añadir hosts, poner tags, quitar agentes' },
    containers: { label: 'Control de contenedores', hint: 'Iniciar, detener y reiniciar donde el servidor lo permita' },
    telemetry: { label: 'Métricas y logs', hint: 'Explorador de métricas, búsqueda en logs, logs de contenedores' },
    dashboards: { label: 'Dashboards', hint: 'Crear y editar dashboards' },
    alerts: { label: 'Reglas de alerta', hint: 'Umbrales, condiciones, gravedad' },
    incidents: { label: 'Respuesta a alertas', hint: 'Reconocer, silenciar' },
    notifications: { label: 'Notificaciones', hint: 'Canales y rutas' },
    sources: { label: 'Fuentes y claves de ingesta', hint: 'Conectar fuentes, crear claves' },
    ai: { label: 'Kazami AI', hint: 'Chats con la IA sobre los datos de monitorización' },
    projects: { label: 'Proyectos', hint: 'Crear proyectos y cambiar sus ajustes' },
    users: { label: 'Usuarios y roles', hint: 'Invitaciones y roles' },
    org: { label: 'Ajustes de la organización', hint: 'Hub, SSO, retención, copias de seguridad, claves de LLM, tokens de API' },
  },
  roles: {
    owner: { name: 'Propietario', description: 'Acceso completo, incluso para eliminar la organización y transferir la propiedad' },
    admin: { name: 'Administrador', description: 'Lo gestiona todo salvo la propiedad de la organización' },
    editor: { name: 'Ingeniero', description: 'Trabaja con la monitorización: hosts, dashboards, reglas, respuesta a alertas' },
    viewer: { name: 'Lector', description: 'Solo lectura: gráficos, logs, alertas' },
  },
}
