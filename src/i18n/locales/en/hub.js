// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'The hub isn’t responding. Check your connection and try again.',
  badAnswer: 'The hub gave an unexpected answer (code {status}). See its log for details.',
  requestId: 'Request number: {id}.',
  down: {
    title: 'The hub isn’t responding',
    text: 'The interface opened, but no data came from the hub. Check that it’s running and reachable at this address.',
    retry: 'Try again',
  },
  stub: {
    title: 'This section isn’t connected to the hub yet',
    text: 'It will arrive in one of the next versions. Working now:',
    profile: 'Profile',
    api: 'API and tokens',
    security: 'Security',
  },
  link: {
    badTitle: 'This link doesn’t work',
    badInvite: 'Ask the person who invited you to send the invitation again.',
    badReset: 'Request a new link on the sign-in page.',
    failed: 'Couldn’t check the link',
    toSignIn: 'Go to sign in',
  },
  invite: {
    page: 'Invitation',
    title: 'Invitation to {org}',
    textNew: 'Your role is “{role}”. You’ll sign in with {email}: just enter your name and choose a password.',
    textAccount: 'Your role is “{role}”. {email} already has an account, so no new password is needed.',
    accept: 'Accept invitation',
    signIn: 'Sign in as {email}',
    textSso: 'Your role is “{role}”. This organization uses SSO: sign in with its provider as {email}.',
    orPassword: 'or with a password',
  },
  reset: {
    title: 'New password',
    text: 'For the account {email}. You’ll have to sign in again on all devices.',
    password: 'New password',
    save: 'Save password',
    doneTitle: 'Password changed',
    doneText: 'Sign in with your new password.',
  },
  mfa: {
    title: 'Two-factor auth required',
    text: 'Your organization requires it for your role. Set up an authenticator app to continue.',
  },
}
