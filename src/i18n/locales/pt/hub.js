// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'O hub não responde. Verifique a ligação e tente de novo.',
  badAnswer: 'O hub deu uma resposta inesperada (código {status}). Os detalhes estão no registo do hub.',
  requestId: 'Número do pedido: {id}.',
  down: {
    title: 'O hub não responde',
    text: 'A interface abriu, mas não chegaram dados do hub. Verifique se está em execução e acessível neste endereço.',
    retry: 'Tentar de novo',
  },
  stub: {
    title: 'Esta secção ainda não está ligada ao hub',
    text: 'Chegará numa das próximas versões. Já funcionam:',
    profile: 'Perfil',
    api: 'API e tokens',
    security: 'Segurança',
  },
  link: {
    badTitle: 'Esta ligação não funciona',
    badInvite: 'Peça um novo convite a quem enviou este.',
    badReset: 'Peça uma nova ligação na página de início de sessão.',
    failed: 'Não foi possível verificar a ligação',
    toSignIn: 'Ir para o início de sessão',
  },
  invite: {
    page: 'Convite',
    title: 'Convite para {org}',
    textNew: 'A sua função é «{role}». O início de sessão faz-se com {email}: basta indicar o nome e escolher uma palavra-passe.',
    textAccount: 'A sua função é «{role}». {email} já tem uma conta, por isso não é precisa uma nova palavra-passe.',
    accept: 'Aceitar o convite',
    signIn: 'Iniciar sessão como {email}',
    textSso: 'A sua função é «{role}». Esta organização utiliza SSO: inicie sessão no fornecedor dela como {email}.',
    orPassword: 'ou com uma palavra-passe',
  },
  reset: {
    title: 'Nova palavra-passe',
    text: 'Para a conta {email}. Será preciso iniciar sessão de novo em todos os dispositivos.',
    password: 'Nova palavra-passe',
    save: 'Guardar palavra-passe',
    doneTitle: 'Palavra-passe alterada',
    doneText: 'Inicie sessão com a nova palavra-passe.',
  },
  mfa: {
    title: 'É necessário um segundo fator',
    text: 'A organização exige-o para a sua função. Configure uma aplicação de autenticação para continuar.',
  },
}
