import { BellRing, Hash, Mail, MessageCircle, Send, Siren, Webhook } from 'lucide-vue-next'
import { t } from '@/i18n'

// Notification channel types.
// fields — what must be filled in; secret — a field that the hub stores encrypted and never returns
// (each type has at most one).
export const CHANNEL_TYPES = [
  {
    type: 'telegram',
    label: 'Telegram',
    icon: Send,
    color: '#2aa3d8',
    fields: [
      { key: 'token', label: t('notifications.field.botToken'), placeholder: '123456:ABC-DEF…', secret: true, required: true },
      { key: 'chat', label: t('notifications.field.chat'), placeholder: t('notifications.field.chatPlaceholder'), required: true },
    ],
    target: (c) => c.chat,
  },
  {
    type: 'slack',
    label: 'Slack',
    icon: Hash,
    color: '#8a63c9',
    fields: [
      { key: 'url', label: 'Incoming webhook URL', placeholder: 'https://hooks.slack.com/services/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channelLabel'), placeholder: '#infra-alerts' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'discord',
    label: 'Discord',
    icon: MessageCircle,
    color: '#5865f2',
    fields: [
      { key: 'url', label: 'Webhook URL', placeholder: 'https://discord.com/api/webhooks/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channelLabel'), placeholder: '#ops' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'email',
    label: t('notifications.type.email'),
    icon: Mail,
    color: '#d4892a',
    fields: [{ key: 'to', label: t('notifications.field.to'), placeholder: 'oncall@example.com, sre@example.com', required: true }],
    target: (c) => c.to,
  },
  {
    type: 'webhook',
    label: 'Webhook',
    icon: Webhook,
    color: '#5a9a6b',
    fields: [
      { key: 'url', label: 'URL', placeholder: 'https://example.com/alerts', required: true },
      { key: 'secret', label: t('notifications.field.signSecret'), placeholder: t('notifications.optional'), secret: true },
    ],
    target: (c) => {
      try {
        return new URL(c.url).host
      } catch {
        return c.url
      }
    },
  },
  {
    type: 'pagerduty',
    label: 'PagerDuty',
    icon: Siren,
    color: '#3f9a62',
    fields: [{ key: 'key', label: 'Integration key', placeholder: 'R0123…', secret: true, required: true }],
    target: () => 'Events API v2',
  },
  {
    type: 'incidentio',
    label: 'incident.io',
    icon: BellRing,
    color: '#c2533b',
    fields: [
      { key: 'source', label: t('notifications.field.source'), placeholder: '01HXYZ…', required: true },
      { key: 'token', label: t('notifications.field.apiToken'), placeholder: 'inc_…', secret: true, required: true },
    ],
    target: (c) => c.source,
  },
]
export const channelType = (type) => CHANNEL_TYPES.find((c) => c.type === type) ?? CHANNEL_TYPES[0]
export const secretField = (type) => channelType(type).fields.find((f) => f.secret)?.key
