// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Aucun accès',
    read: 'Lecture',
    write: 'Modification',
  },
  resources: {
    hosts: { label: 'Hôtes et agents', hint: 'Ajout d’hôtes, tags, retrait d’agents' },
    containers: { label: 'Gestion des conteneurs', hint: 'Démarrer, arrêter et redémarrer là où le serveur l’autorise' },
    telemetry: { label: 'Métriques et logs', hint: 'Explorateur de métriques, recherche dans les logs, logs des conteneurs' },
    dashboards: { label: 'Tableaux de bord', hint: 'Création et modification des tableaux de bord' },
    alerts: { label: 'Règles d’alerte', hint: 'Seuils, conditions, gravité' },
    incidents: { label: 'Réaction aux alertes', hint: 'Acquitter, mettre en silence' },
    notifications: { label: 'Notifications', hint: 'Canaux et routes' },
    sources: { label: 'Sources et clés d’envoi', hint: 'Connexion des sources, création des clés' },
    ai: { label: 'Kazami AI', hint: 'Chats avec l’IA sur les données de supervision' },
    projects: { label: 'Projets', hint: 'Création des projets et leurs paramètres' },
    users: { label: 'Utilisateurs et rôles', hint: 'Invitations et rôles' },
    org: { label: 'Paramètres de l’organisation', hint: 'Hub, SSO, conservation, sauvegardes, clés LLM, jetons API' },
  },
  roles: {
    owner: { name: 'Propriétaire', description: 'Accès complet, y compris supprimer l’organisation et en transférer la propriété' },
    admin: { name: 'Administrateur', description: 'Gère tout, sauf la propriété de l’organisation' },
    editor: { name: 'Ingénieur', description: 'Travaille avec la supervision : hôtes, tableaux de bord, règles, réaction aux alertes' },
    viewer: { name: 'Lecteur', description: 'Lecture seule : graphiques, logs, alertes' },
  },
}
