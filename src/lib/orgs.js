import { t } from '@/i18n'

/** Organization badge colors */
export const ORG_TINTS = ['blue', 'green', 'orange', 'ink']

/** Why the organization cannot be entered right now; empty means it can */
export const closed = (o) => (o.ipAllowed === false ? t('settings.orgs.ipClosed') : o.ssoRequired ? t('settings.orgs.ssoClosed') : '')
