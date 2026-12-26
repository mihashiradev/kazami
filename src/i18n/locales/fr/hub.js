// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Le hub ne répond pas. Vérifiez votre connexion et réessayez.',
  badAnswer: 'Le hub a donné une réponse inattendue (code {status}). Son log donne les détails.',
  requestId: 'Numéro de requête : {id}.',
  down: {
    title: 'Le hub ne répond pas',
    text: 'L’interface s’est ouverte, mais aucune donnée n’est arrivée du hub. Vérifiez qu’il tourne et qu’il est joignable à cette adresse.',
    retry: 'Réessayer',
  },
  stub: {
    title: 'Cette section n’est pas encore reliée au hub',
    text: 'Elle arrivera dans une prochaine version. Déjà disponibles :',
    profile: 'Profil',
    api: 'API et jetons',
    security: 'Sécurité',
  },
  link: {
    badTitle: 'Ce lien ne fonctionne pas',
    badInvite: 'Demandez à la personne qui vous a invité de renvoyer l’invitation.',
    badReset: 'Demandez un nouveau lien sur la page de connexion.',
    failed: 'Impossible de vérifier le lien',
    toSignIn: 'Aller à la connexion',
  },
  invite: {
    page: 'Invitation',
    title: 'Invitation à rejoindre {org}',
    textNew: 'Votre rôle est « {role} ». Vous vous connecterez avec {email} : indiquez simplement votre nom et choisissez un mot de passe.',
    textAccount: 'Votre rôle est « {role} ». {email} a déjà un compte, aucun nouveau mot de passe n’est nécessaire.',
    accept: 'Accepter l’invitation',
    signIn: 'Se connecter avec {email}',
    textSso: 'Votre rôle est « {role} ». Cette organisation utilise le SSO : connectez-vous chez son fournisseur avec {email}.',
    orPassword: 'ou avec un mot de passe',
  },
  reset: {
    title: 'Nouveau mot de passe',
    text: 'Pour le compte {email}. Vous devrez vous reconnecter sur tous vos appareils.',
    password: 'Nouveau mot de passe',
    save: 'Enregistrer le mot de passe',
    doneTitle: 'Mot de passe modifié',
    doneText: 'Connectez-vous avec votre nouveau mot de passe.',
  },
  mfa: {
    title: 'Double authentification requise',
    text: 'Votre organisation l’exige pour votre rôle. Configurez une application d’authentification pour continuer.',
  },
}
