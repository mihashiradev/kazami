// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'El hub no responde. Revisa la conexión e inténtalo de nuevo.',
  badAnswer: 'El hub ha dado una respuesta inesperada (código {status}). Los detalles están en su log.',
  requestId: 'Número de petición: {id}.',
  down: {
    title: 'El hub no responde',
    text: 'La interfaz se ha abierto, pero no han llegado datos del hub. Comprueba que esté en marcha y accesible en esta dirección.',
    retry: 'Reintentar',
  },
  stub: {
    title: 'Esta sección todavía no está conectada al hub',
    text: 'Llegará en una de las próximas versiones. Ya funcionan:',
    profile: 'Perfil',
    api: 'API y tokens',
    security: 'Seguridad',
  },
  link: {
    badTitle: 'Este enlace no funciona',
    badInvite: 'Pide a quien te invitó que vuelva a enviar la invitación.',
    badReset: 'Solicita un enlace nuevo en la página de inicio de sesión.',
    failed: 'No se ha podido comprobar el enlace',
    toSignIn: 'Ir al inicio de sesión',
  },
  invite: {
    page: 'Invitación',
    title: 'Invitación a {org}',
    textNew: 'Tu rol es «{role}». Iniciarás sesión con {email}: solo falta escribir tu nombre y elegir una contraseña.',
    textAccount: 'Tu rol es «{role}». {email} ya tiene una cuenta, así que no hace falta una contraseña nueva.',
    accept: 'Aceptar la invitación',
    signIn: 'Entrar como {email}',
    textSso: 'Tu rol es «{role}». Esta organización usa SSO: inicia sesión en su proveedor como {email}.',
    orPassword: 'o con contraseña',
  },
  reset: {
    title: 'Contraseña nueva',
    text: 'Para la cuenta {email}. Tendrás que volver a iniciar sesión en todos los dispositivos.',
    password: 'Contraseña nueva',
    save: 'Guardar la contraseña',
    doneTitle: 'Contraseña cambiada',
    doneText: 'Inicia sesión con la contraseña nueva.',
  },
  mfa: {
    title: 'Hace falta un segundo factor',
    text: 'Tu organización lo exige para tu rol. Configura una aplicación de autenticación para continuar.',
  },
}
