export interface Branding {
  displayName: string
  legalName: string
  logoAssetId?: string
  faviconAssetId?: string
  primaryColor: string
  accentColor: string
  loginMessage: string
  supportEmail: string
  updatedBy?: string
  updatedAt?: string
  logoUrl?: string
  faviconUrl?: string
}

export interface RolePermissionMatrix {
  roles: Role[]
  permissions: Permission[]
  assignments: Record<string, string[]>
}

export interface Role {
  id: string
  name: string
  description: string
  builtIn: boolean
}

export interface User {
  id: string
  username: string
  displayName: string
  email?: string
  active: boolean
  createdAt: string
  updatedAt: string
  lastLoginAt?: string
  roles: Role[]
  primaryRole?: string
}

export interface Permission {
  id: string
  description: string
}

export interface Me {
  user: User
  roles: Role[]
  permissions: string[]
  csrfToken?: string
  expiresAt?: string
}

export interface TemplateFolder {
  id: string
  parentId?: string
  siteId?: string
  name: string
  slug: string
  sortOrder: number
  createdAt: string
}

export interface TemplateTag {
  id: string
  name: string
  count?: number
}

export interface TemplateSummary {
  id: string
  name: string
  description?: string
  folderId?: string
  siteId?: string
  status: 'draft' | 'published' | 'archived'
  ownerId?: string
  latestVersion: number
  thumbnailAssetId?: string
  createdAt: string
  updatedAt: string
  lastUsedAt?: string
  tags: string[]
  favorite: boolean
  draftRevision?: number
}

export interface TemplateDraft {
  templateId: string
  baseVersion: number
  revision: number
  content: unknown
  updatedBy?: string
  updatedAt: string
}

export interface TemplateVersion {
  id: string
  templateId: string
  version: number
  schemaVersion: number
  content: unknown
  contentHash: string
  changelog?: string
  createdBy?: string
  createdAt: string
  publishedBy?: string
  publishedAt: string
}

export interface ApiErrorBody {
  error: { code: string; message: string; details?: unknown }
}

export interface SerialSettings {
  start?: number
  step?: number
  padding?: number
}

export interface CodeRule {
  pattern?: string
  scope?: 'global' | 'template' | 'product' | 'lot' | string
  start?: number
  step?: number
  padding?: number
  reset?: 'never' | 'daily' | 'monthly' | 'yearly' | string
}

export interface TemplateMetadata {
  description?: string
  author?: string
  company?: string
  department?: string
  tags?: string[]
  revision?: string
  notes?: string
  createdAt?: string
  modifiedAt?: string
  custom?: Record<string, string>
  [key: string]: unknown
}

export interface TemplatePage {
  id: string
  name?: string
  dpi?: number
  size?: { widthMm: number; heightMm: number }
  layout?: Record<string, unknown>
  elements: TemplateElement[]
  groups?: LayerGroup[]
  [key: string]: unknown
}

export interface TemplateDoc {
  schemaVersion: number
  id?: string
  name?: string
  version?: number
  size: { widthMm: number; heightMm: number }
  dpi?: number
  layout?: Record<string, unknown>
  metadata?: TemplateMetadata
  serial?: SerialSettings
  code?: CodeRule
  pages: TemplatePage[]
  [key: string]: unknown
}

// Single-page view consumed by the Konva editor.
export interface EditorDoc {
  schemaVersion: number
  id?: string
  name?: string
  version?: number
  size: { widthMm: number; heightMm: number }
  dpi?: number
  layout?: Record<string, unknown>
  metadata?: TemplateMetadata
  serial?: SerialSettings
  code?: CodeRule
  elements: TemplateElement[]
  groups?: LayerGroup[]
  [key: string]: unknown
}

export interface TemplateElementStyle {
  fontFamily?: string
  fontSizePt?: number
  bold?: boolean
  italic?: boolean
  underline?: boolean
  strikethrough?: boolean
  align?: 'left' | 'center' | 'right'
  verticalAlign?: 'top' | 'middle' | 'bottom'
  lineSpacing?: number
  imageFit?: 'contain' | 'cover' | 'stretch'
  color?: string
  fill?: string
  stroke?: string
  strokeWidthMm?: number
  cornerRadiusMm?: number
  lineStyle?: string
  [key: string]: unknown
}

export type BarcodeSymbology =
  | 'code128'
  | 'code39'
  | 'code93'
  | 'ean13'
  | 'ean8'
  | 'upca'
  | 'upce'
  | 'gs1-128'
  | 'gs1databar'
  | 'gs1databartruncated'
  | 'gs1databarstacked'
  | 'gs1databarstackedomni'
  | 'gs1databarlimited'
  | 'gs1databarexpanded'
  | 'gs1databarexpandedstacked'
  | 'itf'
  | 'itf14'
  | 'codabar'
  | 'industrial2of5'
  | 'matrix2of5'
  | 'msi'
  | 'postnet'
  | 'upcaddon'
  | 'bookland'
  | 'uspsimb'
  | 'qr'
  | 'microqr'
  | 'rmqr'
  | 'datamatrix'
  | 'gs1datamatrix'
  | 'pdf417'
  | 'micropdf417'
  | 'maxicode'
  | 'aztec'
  | 'gs1qr'

export interface BarcodeSpec {
  symbology: BarcodeSymbology | string
  data: string
  showText?: boolean
  quietZoneMm?: number
  errorCorrection?: 'L' | 'M' | 'Q' | 'H' | string
  textSizeMm?: number
  textOffsetMm?: number
  guardBarHeightMm?: number
  [key: string]: unknown
}

export interface LayerGroup {
  id: string
  name: string
  collapsed?: boolean
  hidden?: boolean
  locked?: boolean
  [key: string]: unknown
}

export interface TextRun {
  text: string
  bold?: boolean
  italic?: boolean
  fontFamily?: string
  fontSizePt?: number
  color?: string
  subscript?: boolean
  superscript?: boolean
  underline?: boolean
  strikethrough?: boolean
  highlight?: string
  [key: string]: unknown
}

export interface TableCell {
  text?: string
  runs?: TextRun[]
  binding?: { field: string }
  align?: 'left' | 'center' | 'right' | string
  verticalAlign?: 'top' | 'middle' | 'bottom' | string
  bold?: boolean
  fontFamily?: string
  fontSizePt?: number
  color?: string
  fill?: string
  [key: string]: unknown
}

export interface TableRow {
  heightMm: number
  cells: TableCell[]
}

export interface TableSpec {
  columns?: number[]
  rows?: TableRow[]
  borderColor?: string
  borderWidthMm?: number
  cellPaddingMm?: number
  headerRows?: number
  headerAlign?: string
  headerVerticalAlign?: string
  dataAlign?: string
  dataVerticalAlign?: string
  [key: string]: unknown
}

export interface TemplateElement {
  id: string
  type: 'text' | 'richtext' | 'rect' | 'line' | 'ellipse' | 'barcode' | 'image' | 'table'
  name?: string
  shape?: string
  x: number
  y: number
  w: number
  h: number
  rotation: number
  z: number
  hidden?: boolean
  locked?: boolean
  style: TemplateElementStyle
  text?: string
  src?: string
  binding?: { field: string }
  barcode?: BarcodeSpec
  groupId?: string
  runs?: TextRun[]
  table?: TableSpec
  flipX?: boolean
  flipY?: boolean
  [key: string]: unknown
}

export interface Printer {
  id: string
  name: string
  siteId?: string
  protocol: 'zpl' | 'tspl' | 'sidecar' | string
  mode: 'native' | 'raster' | 'sidecar' | string
  address: string
  protocolConfig?: Record<string, unknown>
  dpi: number
  darkness: number
  speed: number
  gapMm: number
  offsetXMm: number
  offsetYMm: number
  mediaType: 'gap' | 'blackmark' | 'continuous' | string
  enabled: boolean
  retryLimit: number
  retryDelaySeconds: number
  agentId?: string
  agentName?: string
  folderId?: string
  folderName?: string
  operatingStart?: string
  operatingEnd?: string
  operatingDays?: number[]
  failureAlerts: boolean
  lastCheckAt?: string
  lastCheckStatus: 'online' | 'offline' | 'unknown' | string
  lastCheckError?: string
  lastOfflineAlertAt?: string
  activeJobs?: number
  createdAt: string
  updatedAt: string
}

export interface PrintJob {
  id: string
  templateId: string
  templateName?: string
  templateVersion: number
  printerId: string
  printerName?: string
  printerAddress?: string
  status: 'queued' | 'sending' | 'sent' | 'failed' | 'cancelled' | string
  copies: number
  bytes: number
  payloadSha256?: string
  error?: string
  requestedBy?: string
  scheduleId?: string
  batchId?: string
  rowIndex?: number
  source?: string
  attempts?: number
  nextAttemptAt?: string
  reprintOf?: string
  createdAt: string
  startedAt?: string
  completedAt?: string
}

export interface PrintJobEvent {
  id: string
  jobId: string
  status: string
  message?: string
  actorId?: string
  at: string
}

export interface FieldFormat {
  type?: 'string' | 'number' | 'date' | 'boolean' | 'concat'
  trim?: boolean
  case?: 'upper' | 'lower' | 'title' | ''
  maxLength?: number
  prefix?: string
  suffix?: string
  default?: string
  decimals?: number
  thousands?: boolean
  decimalSeparator?: string
  dateInput?: string
  dateFormat?: string
  timezone?: string
  trueLabel?: string
  falseLabel?: string
  pattern?: string
  replacement?: string
  fields?: string[]
  separator?: string
}

export interface PrintProfile {
  id: string
  name: string
  description?: string
  connectorId: string
  connectorName?: string
  query?: string
  params?: Record<string, string>
  formats?: Record<string, FieldFormat>
  templateId: string
  templateName?: string
  templateVersion: number
  printerId: string
  printerName?: string
  copies: number
  rowLimit: number
  mode: 'per_row' | 'first_row' | string
  enabled: boolean
  folderId?: string
  folderName?: string
  createdBy?: string
  createdAt: string
  updatedAt: string
}

export interface PrintSchedule {
  id: string
  name: string
  templateId: string
  templateName?: string
  templateVersion: number
  printerId: string
  printerName?: string
  profileId?: string
  profileName?: string
  connectorId?: string
  connectorName?: string
  query?: string
  params?: Record<string, string>
  rowLimit?: number
  copies: number
  scheduleType: 'daily' | 'weekly' | 'interval' | string
  timeOfDay: string
  weekdays: number[]
  intervalMinutes: number
  timezone: string
  enabled: boolean
  nextRunAt?: string
  lastRunAt?: string
  lastStatus?: string
  lastError?: string
  createdBy?: string
  createdAt: string
  updatedAt: string
}

export interface PrintBatch {
  id: string
  name: string
  templateId: string
  templateName?: string
  templateVersion: number
  printerId: string
  printerName?: string
  copies: number
  status: 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | string
  total: number
  completed: number
  failed: number
  cancelled: number
  datasetName: string
  error?: string
  createdBy?: string
  createdAt: string
  startedAt?: string
  finishedAt?: string
}

export interface AgentConfig {
  serverUrl: string
  token: string
  workDir: string
  pollSeconds: number
  heartbeatSeconds: number
  insecureSkipVerify: boolean
  caPem?: string
}

export interface Agent {
  id: string
  name: string
  siteId?: string
  platform?: string
  hostname?: string
  version?: string
  status: 'enrolled' | 'online' | 'offline' | 'revoked' | string
  tokenPrefix: string
  lastSeenAt?: string
  createdBy?: string
  createdAt: string
  updatedAt: string
  revokedAt?: string
  printerCount?: number
  folderId?: string
  folderName?: string
  operatingStart?: string
  operatingEnd?: string
  operatingDays?: number[]
  offlineAlerts: boolean
  heartbeatSeconds: number
  lastOfflineAlertAt?: string
}

export interface Connector {
  id: string
  name: string
  kind: 'postgres' | 'mysql' | 'sqlserver' | 'sqlite' | string
  host?: string
  port?: number
  database?: string
  username?: string
  hasSecret: boolean
  path?: string
  sslMode?: string
  query?: string
  queryLimit: number
  timeoutSeconds: number
  status: 'draft' | 'active' | 'disabled' | string
  lastTestAt?: string
  lastTestStatus?: string
  lastTestError?: string
  schemaFingerprint?: string
  schemaDrift: boolean
  options?: Record<string, unknown>
  fieldMap: Record<string, string>
  lastHealthAt?: string
  healthStatus?: 'ok' | 'failed' | 'drift' | 'unknown' | string
  healthError?: string
  healthFailCount?: number
  driftDetectedAt?: string
  createdBy?: string
  createdAt: string
  updatedAt: string
}

export interface ConnectorColumn {
  name: string
  type: string
  nullable: boolean
}

export interface ConnectorPreview {
  columns: ConnectorColumn[]
  rows: Record<string, unknown>[]
  rowCount: number
  truncated: boolean
  fingerprint: string
  elapsedMs: number
  schemaDrift?: boolean
}


export interface ConnectorTable {
  schema: string
  name: string
  type: string
  columns: ConnectorColumn[]
}

export interface SystemSettings {
  sidecarPrintEnabled: boolean
  sessionTimeoutMinutes: number
  retentionEnabled: boolean
  retentionDays: number
  retentionCron: string
  backupEnabled: boolean
  backupCron: string
  backupRepoPath: string
  backupMountPoint: string
  backupRepoPassword?: string
  backupRepoPasswordSet: boolean
  backupProtocol: string
  backupServer: string
  backupShare: string
  backupSmbUsername: string
  backupSmbPassword?: string
  backupSmbPasswordSet: boolean
  backupSecurity: string
  backupKerberosPrincipal: string
  backupKerberosKeytab: string
  backupKerberosPassword?: string
  backupKerberosPasswordSet: boolean
  backupRetentionDaily: number
  backupRetentionWeekly: number
  backupRetentionMonthly: number
}

export interface ResticSnapshot {
  id: string
  shortId: string
  time: string
  hostname?: string
  tags?: string[]
  paths?: string[]
}

export interface ResticStatus {
  available: boolean
  path?: string
  version?: string
  repoPath?: string
  mountPoint?: string
  mountOk: boolean
  repoOk: boolean
  error?: string
}

export interface PendingRestoreInfo {
  pending: boolean
  size: number
  stagedAt?: string
}

export interface BackupRun {
  id: string
  fileName: string
  destinationType: string
  destinationPath: string
  bytes: number
  status: string
  error?: string
  createdBy?: string
  createdAt: string
  engine?: string
  snapshotId?: string
  durationMs?: number
}

export interface FeatureFlags {
  sidecarPrintEnabled: boolean
}

export interface NotificationSettings {
  enabled: boolean
  provider: 'resend' | 'webhook' | string
  fromAddress: string
  recipients: string
  hasApiKey: boolean
  webhookUrl: string
  notifyHealthFailed: boolean
  notifyDrift: boolean
  notifyRecovered: boolean
  smtpHost: string
  smtpPort: number
  smtpUsername: string
  smtpAuth: 'password' | 'oauth2' | string
  smtpTls: 'starttls' | 'tls' | 'none' | string
  hasSmtpPassword: boolean
  oauthProvider: 'google' | 'microsoft' | 'custom' | string
  oauthClientId: string
  oauthTenant: string
  oauthTokenUrl: string
  oauthScope: string
  hasOAuthClientSecret: boolean
  hasOAuthRefreshToken: boolean
  webhookAuth: 'none' | 'basic' | 'bearer' | 'apikey' | string
  webhookUsername: string
  hasWebhookSecret: boolean
  webhookApiKeyHeader: string
  hasWebhookHmacSecret: boolean
  webhookHmacHeader: string
  updatedBy?: string
  updatedAt: string
}

export interface AuditEvent {
  eventId: string
  segmentId: number
  eventSeq: number
  occurredAt: string
  recordedAt: string
  actorType: string
  actorId?: string
  actorName?: string
  action: string
  resourceType: string
  resourceId?: string
  outcome: string
  severity: string
  requestId?: string
  traceId?: string
  jobId?: string
  agentId?: string
  printerId?: string
  templateId?: string
  templateVersion?: number
  sourceIp?: string
  reason?: string
  metadata?: Record<string, unknown>
  prevHash: string
  eventHash: string
}

export interface NotificationProfile {
  id: string
  name: string
  enabled: boolean
  recipients: string
  events: string[]
  subjectTemplate: string
  bodyTemplate: string
  createdAt: string
  updatedAt: string
}

export interface NotificationOutboxItem {
  id: string
  event: string
  provider: string
  subject: string
  body: string
  status: string
  attempts: number
  nextAttemptAt?: string
  lastError?: string
  createdAt: string
  sentAt?: string
}

export interface ValidationIssue {
  elementId: string
  elementName?: string
  severity: 'warning' | 'error'
  code: string
  message: string
}

export interface PrinterCodeImport {
  template: TemplateSummary
  content: unknown
  format: string
  warnings: string[]
}

export interface PagePreview {
  dataUrl: string
  widthPx: number
  heightPx: number
  dpi: number
  mediaWidthMm: number
  mediaHeightMm: number
  columns: number
  rows: number
}
