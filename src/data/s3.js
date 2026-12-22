// Storage for hub backups: Amazon S3, Cloudflare R2 and any S3-compatible one.
// Addresses and regions are from the providers' docs; every field can be edited by hand.
import { t } from '@/i18n'
import { demoName } from '@/lib/people'

export const AWS_REGIONS = [
  ['us-east-1', 'nVirginia'],
  ['us-east-2', 'ohio'],
  ['us-west-2', 'oregon'],
  ['ca-central-1', 'canada'],
  ['eu-central-1', 'frankfurt'],
  ['eu-west-1', 'ireland'],
  ['eu-west-2', 'london'],
  ['eu-west-3', 'paris'],
  ['eu-north-1', 'stockholm'],
  ['eu-south-1', 'milan'],
  ['me-central-1', 'uae'],
  ['ap-south-1', 'mumbai'],
  ['ap-southeast-1', 'singapore'],
  ['ap-northeast-1', 'tokyo'],
  ['sa-east-1', 'saoPaulo'],
].map(([value, city]) => ({ value, label: `${value} · ${t(`s3.cities.${city}`)}` }))

export const AWS_CLASSES = [
  { value: 'STANDARD', label: 'Standard', hint: t('s3.awsClasses.standard') },
  { value: 'STANDARD_IA', label: 'Standard-IA', hint: t('s3.awsClasses.ia') },
  { value: 'INTELLIGENT_TIERING', label: 'Intelligent-Tiering', hint: t('s3.awsClasses.tiering') },
  { value: 'GLACIER_IR', label: 'Glacier Instant Retrieval', hint: t('s3.awsClasses.glacier') },
]

export const R2_CLASSES = [
  { value: 'STANDARD', label: 'Standard', hint: t('s3.r2Classes.standard') },
  { value: 'STANDARD_IA', label: 'Infrequent Access', hint: t('s3.r2Classes.ia') },
]

// Quick presets for S3-compatible services: they fill in the address, region and addressing style
export const COMPAT_PRESETS = [
  { id: 'minio', name: 'MinIO', endpoint: 'http://minio:9000', region: 'us-east-1', pathStyle: true, regions: null, hint: t('s3.presets.minio') },
  { id: 'b2', name: 'Backblaze B2', endpoint: 'https://s3.us-west-004.backblazeb2.com', region: 'us-west-004', pathStyle: false, regions: ['us-west-001', 'us-west-002', 'us-west-004', 'us-east-005', 'eu-central-003'], tpl: (r) => `https://s3.${r}.backblazeb2.com`, hint: t('s3.presets.b2') },
  { id: 'wasabi', name: 'Wasabi', endpoint: 'https://s3.eu-central-1.wasabisys.com', region: 'eu-central-1', pathStyle: false, regions: ['us-east-1', 'us-east-2', 'us-west-1', 'eu-central-1', 'eu-central-2', 'eu-west-1', 'ap-northeast-1'], tpl: (r) => `https://s3.${r}.wasabisys.com`, hint: t('s3.presets.wasabi') },
  { id: 'do', name: 'DigitalOcean Spaces', endpoint: 'https://fra1.digitaloceanspaces.com', region: 'fra1', pathStyle: false, regions: ['nyc3', 'sfo3', 'ams3', 'fra1', 'sgp1', 'syd1'], tpl: (r) => `https://${r}.digitaloceanspaces.com`, hint: t('s3.presets.do') },
  { id: 'hetzner', name: 'Hetzner', endpoint: 'https://fsn1.your-objectstorage.com', region: 'fsn1', pathStyle: false, regions: ['fsn1', 'nbg1', 'hel1'], tpl: (r) => `https://${r}.your-objectstorage.com`, hint: t('s3.presets.hetzner') },
  { id: 'custom', name: t('s3.presets.customName'), endpoint: '', region: 'us-east-1', pathStyle: true, regions: null, hint: t('s3.presets.custom') },
]
export const compatPreset = (id) => COMPAT_PRESETS.find((p) => p.id === id) ?? COMPAT_PRESETS.at(-1)

export const PROVIDERS = [
  { id: 'aws', name: 'Amazon S3', short: 'S3', hint: t('s3.providers.aws') },
  { id: 'r2', name: 'Cloudflare R2', short: 'R2', hint: t('s3.providers.r2') },
  { id: 's3', name: t('s3.providers.s3Name'), short: 'S3', hint: t('s3.providers.s3') },
]

/** Empty form: each provider has its own fields */
export const emptyStorage = () => ({
  provider: 'aws',
  aws: { region: 'eu-central-1', bucket: '', prefix: 'hub/', storageClass: 'STANDARD_IA', sse: 'AES256', kmsKeyId: '', auth: 'keys', accessKeyId: '' },
  r2: { accountId: '', jurisdiction: 'default', bucket: '', prefix: 'hub/', storageClass: 'STANDARD', accessKeyId: '' },
  s3: { preset: 'minio', endpoint: 'http://minio:9000', region: 'us-east-1', bucket: '', prefix: 'hub/', pathStyle: true, verifyTls: true, sse: 'none', accessKeyId: '' },
})

export function storageSeed() {
  return {
    provider: 'aws',
    aws: {
      region: 'eu-central-1',
      bucket: 'kazami-backups',
      prefix: 'hub/',
      storageClass: 'STANDARD_IA',
      sse: 'AES256',
      kmsKeyId: '',
      auth: 'keys',
      accessKeyId: 'AKIAIOSFODNN7EXAMPLE',
      secret: { last4: 'EKEY', setAt: Date.now() - 64 * 86400000 },
    },
    r2: { accountId: '', jurisdiction: 'default', bucket: '', prefix: 'hub/', storageClass: 'STANDARD', accessKeyId: '', secret: null },
    s3: { preset: 'minio', endpoint: 'http://minio:9000', region: 'us-east-1', bucket: '', prefix: 'hub/', pathStyle: true, verifyTls: true, sse: 'none', accessKeyId: '', secret: null },
    lastTest: { ok: true, at: Date.now() - 3 * 3600000, provider: 'aws', fingerprint: null, ms: 84, by: demoName('danil') },
  }
}

// ——— Calculations and checks ———

const cleanPrefix = (p) => (p ?? '').trim().replace(/^\/+/, '').replace(/\/{2,}/g, '/').replace(/([^/])$/, '$1/')

export function endpointOf(st) {
  if (st.provider === 'aws') return `https://s3.${st.aws.region}.amazonaws.com`
  if (st.provider === 'r2') {
    const id = st.r2.accountId || '<account-id>'
    return `https://${id}${st.r2.jurisdiction === 'eu' ? '.eu' : ''}.r2.cloudflarestorage.com`
  }
  return st.s3.endpoint
}

export const conf = (st) => st[st.provider]
export const urlOf = (st) => `s3://${conf(st).bucket || t('s3.bucketPh')}/${cleanPrefix(conf(st).prefix)}`

function bucketError(name, provider) {
  if (!name) return t('s3.errors.bucketRequired')
  if (name.length < 3 || name.length > 63) return t('s3.errors.bucketLength')
  if (provider === 'r2') return /^[a-z0-9][a-z0-9-]*[a-z0-9]$/.test(name) ? '' : t('s3.errors.r2BucketChars')
  if (!/^[a-z0-9][a-z0-9.-]*[a-z0-9]$/.test(name)) return t('s3.errors.bucketChars')
  if (name.includes('..')) return t('s3.errors.doubleDot')
  if (/^\d+\.\d+\.\d+\.\d+$/.test(name)) return t('s3.errors.ipLike')
  return ''
}

/** Field errors: { field: 'text' }; secret — the typed secret, stored — this provider's secret is already on the hub */
export function validate(st, secret, stored = false) {
  const e = {}
  const c = conf(st)
  const checkSecret = () => {
    const text = stored && !secret ? null : secretError(st.provider, secret)
    if (text) e.secret = text
  }
  const b = bucketError(c.bucket, st.provider)
  if (b) e.bucket = b
  if (/^\//.test(c.prefix ?? '') || /\.\./.test(c.prefix ?? '')) e.prefix = t('s3.errors.prefix')

  if (st.provider === 'aws') {
    if (c.sse === 'aws:kms' && c.kmsKeyId && !/^(arn:aws:kms:[a-z0-9-]+:\d{12}:(key|alias)\/\S+|alias\/\S+|[0-9a-f-]{36})$/.test(c.kmsKeyId))
      e.kmsKeyId = t('s3.errors.kmsKeyId')
    if (c.auth === 'keys') {
      if (!/^(AKIA|ASIA)[A-Z0-9]{16}$/.test(c.accessKeyId)) e.accessKeyId = t('s3.errors.awsKeyId')
      checkSecret()
    }
  } else if (st.provider === 'r2') {
    if (!/^[0-9a-f]{32}$/.test(c.accountId)) e.accountId = t('s3.errors.r2AccountId')
    if (!/^[0-9a-f]{32}$/.test(c.accessKeyId)) e.accessKeyId = t('s3.errors.r2KeyId')
    checkSecret()
  } else {
    if (!/^https?:\/\/[^\s/]+(:\d+)?\/?$/.test(c.endpoint)) e.endpoint = t('s3.errors.endpoint')
    if (!c.region) e.region = t('s3.errors.region')
    if (!c.accessKeyId || c.accessKeyId.length < 3) e.accessKeyId = t('s3.errors.keyIdRequired')
    checkSecret()
  }
  return e
}

/** Secret format on input */
export function secretError(provider, value) {
  const v = value.trim()
  if (!v) return t('s3.errors.secretEmpty')
  if (provider === 'aws' && !/^[A-Za-z0-9/+=]{40}$/.test(v)) return t('s3.errors.awsSecret')
  if (provider === 'r2' && !/^[0-9a-f]{64}$/.test(v)) return t('s3.errors.r2Secret')
  if (v.length < 8) return t('s3.errors.secretShort')
  return null
}

/** Minimal IAM policy for the hub: write, read, list and delete old copies */
export function iamPolicy(st) {
  const c = st.aws
  const bucket = c.bucket || 'kazami-backups'
  const prefix = cleanPrefix(c.prefix)
  const statements = [
    {
      Effect: 'Allow',
      Action: ['s3:ListBucket'],
      Resource: `arn:aws:s3:::${bucket}`,
      ...(prefix ? { Condition: { StringLike: { 's3:prefix': [`${prefix}*`] } } } : {}),
    },
    {
      Effect: 'Allow',
      Action: ['s3:PutObject', 's3:GetObject', 's3:DeleteObject', 's3:AbortMultipartUpload'],
      Resource: `arn:aws:s3:::${bucket}/${prefix}*`,
    },
  ]
  if (c.sse === 'aws:kms') statements.push({ Effect: 'Allow', Action: ['kms:Encrypt', 'kms:Decrypt', 'kms:GenerateDataKey'], Resource: c.kmsKeyId || t('s3.kmsArnPh') })
  return JSON.stringify({ Version: '2012-10-17', Statement: statements }, null, 2)
}
