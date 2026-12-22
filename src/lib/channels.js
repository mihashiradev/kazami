import { BellDot, BellRing, Brackets, Hash, Mail, Megaphone, MessageCircle, MessagesSquare, Radio, Send, Siren, Users, Webhook } from 'lucide-vue-next'
import { t } from '@/i18n'

const hostOf = (url) => {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}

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
    type: 'teams',
    label: 'Microsoft Teams',
    icon: Users,
    color: '#5b5fc7',
    fields: [
      { key: 'url', label: 'Workflow webhook URL', placeholder: 'https://….logic.azure.com/workflows/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channelLabel'), placeholder: 'Ops' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'mattermost',
    label: 'Mattermost',
    icon: MessagesSquare,
    color: '#1e6bb8',
    fields: [
      { key: 'url', label: 'Incoming webhook URL', placeholder: 'https://chat.example.com/hooks/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channelLabel'), placeholder: '#ops' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'matrix',
    label: 'Matrix',
    icon: Brackets,
    color: '#6f8490',
    fields: [
      { key: 'url', label: t('notifications.field.server'), placeholder: 'https://matrix.org', required: true },
      { key: 'room', label: t('notifications.field.room'), placeholder: '!AbCdEf:matrix.org', required: true },
      { key: 'token', label: t('notifications.field.accessToken'), placeholder: 'syt_…', secret: true, required: true },
    ],
    target: (c) => c.room,
  },
  {
    type: 'ntfy',
    label: 'ntfy',
    icon: Megaphone,
    color: '#338574',
    fields: [
      { key: 'url', label: t('notifications.field.server'), placeholder: 'https://ntfy.sh', required: true },
      { key: 'topic', label: t('notifications.field.topic'), placeholder: 'kazami-7f3a91', required: true },
      { key: 'token', label: t('notifications.field.accessToken'), placeholder: 'tk_…', secret: true },
    ],
    target: (c) => `${hostOf(c.url)}/${c.topic}`,
  },
  {
    type: 'gotify',
    label: 'Gotify',
    icon: Radio,
    color: '#3a86b7',
    fields: [
      { key: 'url', label: t('notifications.field.server'), placeholder: 'https://gotify.example.com', required: true },
      { key: 'token', label: t('notifications.field.appToken'), placeholder: 'A…', secret: true, required: true },
    ],
    target: (c) => hostOf(c.url),
  },
  {
    type: 'pushover',
    label: 'Pushover',
    icon: BellDot,
    color: '#2b88d9',
    fields: [
      { key: 'user', label: t('notifications.field.pushoverUser'), placeholder: 'u…', required: true },
      { key: 'token', label: t('notifications.field.appToken'), placeholder: 'a…', secret: true, required: true },
    ],
    target: () => 'pushover.net',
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
    target: (c) => hostOf(c.url),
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
