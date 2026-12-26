// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Sem acesso',
    read: 'Ver',
    write: 'Editar',
  },
  resources: {
    hosts: { label: 'Hosts e agentes', hint: 'Adicionar hosts, tags, remover agentes' },
    containers: { label: 'Controlo de contentores', hint: 'Iniciar, parar e reiniciar onde o servidor o permitir' },
    telemetry: { label: 'Métricas e logs', hint: 'Explorador de métricas, pesquisa de logs, logs dos contentores' },
    dashboards: { label: 'Dashboards', hint: 'Criar e editar dashboards' },
    alerts: { label: 'Regras de alerta', hint: 'Limiares, condições, gravidade' },
    incidents: { label: 'Resposta a alertas', hint: 'Reconhecer, silenciar' },
    notifications: { label: 'Notificações', hint: 'Canais e rotas' },
    sources: { label: 'Origens e chaves de receção', hint: 'Ligar origens, emitir chaves' },
    ai: { label: 'Kazami AI', hint: 'Conversas com a IA sobre os dados de monitorização' },
    projects: { label: 'Projetos', hint: 'Criar projetos e alterar as suas definições' },
    users: { label: 'Utilizadores e funções', hint: 'Convites e funções' },
    org: { label: 'Definições da organização', hint: 'Hub, SSO, retenção, backups, chaves de LLM, tokens de API' },
  },
  roles: {
    owner: { name: 'Proprietário', description: 'Acesso total, incluindo eliminar a organização e transferir a propriedade' },
    admin: { name: 'Administrador', description: 'Gere tudo, exceto a propriedade da organização' },
    editor: { name: 'Engenheiro', description: 'Trabalha com a monitorização: hosts, dashboards, regras, resposta a alertas' },
    viewer: { name: 'Observador', description: 'Só ver: gráficos, logs, alertas' },
  },
}
