import type {
  Agent,
  AgentConfig,
  AuditEvent,
  Branding,
  Connector,
  ConnectorPreview,
  ConnectorTable,
  NotificationOutboxItem,
  NotificationProfile,
  NotificationSettings,
  Me,
  Permission,
  PrinterCodeImport,
  PrintJob,
  PrintBatch,
  PrintJobEvent,
  PrintProfile,
  PrintSchedule,
  Printer,
  Role,
  RolePermissionMatrix,
  TemplateDraft,
  TemplateFolder,
  BackupRun,
  ResticSnapshot,
  ResticStatus,
  FeatureFlags,
  PendingRestoreInfo,
  SystemSettings,
  TemplateSummary,
  TemplateTag,
  TemplateVersion,
  User,
  ValidationIssue,
} from './types'

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

let csrfToken = ''
let unauthorizedHandler: (() => void) | null = null

export function setCSRF(token?: string) {
  csrfToken = token ?? ''
}

export function setUnauthorizedHandler(handler: (() => void) | null) {
  unauthorizedHandler = handler
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  if (!headers.has('Accept')) headers.set('Accept', 'application/json')
  if (init.body && !(init.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }
  if (method !== 'GET' && method !== 'HEAD' && csrfToken) {
    headers.set('X-CSRF-Token', csrfToken)
  }
  const res = await fetch(path, { ...init, headers, credentials: 'same-origin' })
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let body: unknown = null
  if (text) {
    try {
      body = JSON.parse(text)
    } catch {
      body = text
    }
  }
  if (!res.ok) {
    const err = body as { error?: { code?: string; message?: string } }
    if (res.status === 401 && !path.startsWith('/api/v1/auth/login') &&
        !path.startsWith('/api/v1/auth/me') && !path.startsWith('/api/v1/auth/logout')) {
      unauthorizedHandler?.()
    }
    throw new ApiError(
      res.status,
      err?.error?.code ?? 'request.failed',
      err?.error?.message ?? `Request failed (${res.status})`,
    )
  }
  return body as T
}

function query(params: Record<string, string | number | boolean | undefined>) {
  const q = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') q.set(key, String(value))
  }
  const raw = q.toString()
  return raw ? `?${raw}` : ''
}


async function requestBlob(path: string, init: RequestInit = {}): Promise<{ blob: Blob; filename: string }> {
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  if (!headers.has('Accept')) headers.set('Accept', '*/*')
  if (init.body && !(init.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  if (method !== 'GET' && method !== 'HEAD' && csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const res = await fetch(path, { ...init, headers, credentials: 'same-origin' })
  if (!res.ok) {
    const text = await res.text()
    let body: unknown = null
    try { body = JSON.parse(text) } catch { body = text }
    const err = body as { error?: { code?: string; message?: string } }
    if (res.status === 401 && !path.startsWith('/api/v1/auth/login') &&
        !path.startsWith('/api/v1/auth/me') && !path.startsWith('/api/v1/auth/logout')) {
      unauthorizedHandler?.()
    }
    throw new ApiError(
      res.status,
      err?.error?.code ?? 'request.failed',
      err?.error?.message ?? `Request failed (${res.status})`,
    )
  }
  const disposition = res.headers.get('Content-Disposition') ?? ''
  const match = /filename="?([^";]+)"?/i.exec(disposition)
  return { blob: await res.blob(), filename: match?.[1] ?? 'label' }
}

export const api = {
  async login(username: string, password: string) {
    const me = await request<Me>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    })
    setCSRF(me.csrfToken)
    return me
  },
  async me() {
    const me = await request<Me>('/api/v1/auth/me')
    setCSRF(me.csrfToken)
    return me
  },
  async logout() {
    await request<void>('/api/v1/auth/logout', { method: 'POST' })
    setCSRF('')
  },
  refreshSession: () =>
    request<{ expiresAt: string }>('/api/v1/auth/refresh', { method: 'POST' }),
  clientLog: (entry: { level: string; message: string; context?: unknown; stack?: string; route?: string; at?: string }) =>
    request<void>('/api/v1/client-logs', { method: 'POST', body: JSON.stringify(entry) }),

  getBranding: () => request<Branding>('/api/v1/branding'),
  updateBranding: (body: Branding) =>
    request<Branding>('/api/v1/branding', { method: 'PATCH', body: JSON.stringify(body) }),
  async uploadBranding(kind: 'logo' | 'favicon', file: File) {
    const form = new FormData()
    form.set('file', file)
    return request<Branding>(`/api/v1/branding/${kind}`, { method: 'POST', body: form })
  },

  listFolders: () => request<{ items: TemplateFolder[] }>('/api/v1/template-folders'),
  createFolder: (body: { name: string; parentId?: string }) =>
    request<TemplateFolder>('/api/v1/template-folders', { method: 'POST', body: JSON.stringify(body) }),
  updateFolder: (id: string, body: { name: string; sortOrder: number }) =>
    request<TemplateFolder>(`/api/v1/template-folders/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteFolder: (id: string) =>
    request<void>(`/api/v1/template-folders/${id}`, { method: 'DELETE' }),
  getFolderAccess: (id: string) =>
    request<{ userIds: string[] }>(`/api/v1/template-folders/${id}/access`),
  setFolderAccess: (id: string, userIds: string[]) =>
    request<void>(`/api/v1/template-folders/${id}/access`, {
      method: 'PUT',
      body: JSON.stringify({ userIds }),
    }),

  listTags: () => request<{ items: TemplateTag[] }>('/api/v1/template-tags'),
  createTag: (name: string) =>
    request<TemplateTag>('/api/v1/template-tags', { method: 'POST', body: JSON.stringify({ name }) }),
  updateTag: (id: string, name: string) =>
    request<TemplateTag>(`/api/v1/template-tags/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) }),
  deleteTag: (id: string) =>
    request<void>(`/api/v1/template-tags/${id}`, { method: 'DELETE' }),
  listFonts: () => request<{ items: string[]; custom?: { name: string; url: string }[] }>('/api/v1/fonts'),
  uploadFont: (file: File) => {
    const form = new FormData()
    form.set('file', file, file.name)
    return request<{ name: string; url: string }>('/api/v1/fonts', { method: 'POST', body: form })
  },
  deleteFont: (name: string) =>
    request<void>(`/api/v1/fonts/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  listTemplates: (params: { q?: string; folder?: string; tag?: string; status?: string; favorite?: boolean; limit?: number; offset?: number }) =>
    request<{ items: TemplateSummary[] }>(`/api/v1/templates${query(params)}`),
  getTemplate: (id: string) => request<TemplateSummary>(`/api/v1/templates/${id}`),
  createTemplate: (body: {
    name: string
    description?: string
    folderId?: string
    siteId?: string
    tags?: string[]
    content?: unknown
  }) => request<TemplateSummary>('/api/v1/templates', { method: 'POST', body: JSON.stringify(body) }),
  importPrinterCode: (body: { code: string; format?: string; name?: string; description?: string; tags?: string[]; folderId?: string }) =>
    request<PrinterCodeImport>('/api/v1/templates/import-printer-code', { method: 'POST', body: JSON.stringify(body) }),
  updateTemplate: (id: string, body: { name?: string; description?: string; folderId?: string; tags?: string[] }) =>
    request<TemplateSummary>(`/api/v1/templates/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  archiveTemplate: (id: string) =>
    request<void>(`/api/v1/templates/${id}/archive`, { method: 'POST' }),
  deleteTemplate: (id: string) =>
    request<void>(`/api/v1/templates/${id}`, { method: 'DELETE' }),
  recentTemplates: (limit = 10) =>
    request<{ items: TemplateSummary[] }>(`/api/v1/templates/recent?limit=${limit}`),
  favorite: (id: string, value: boolean) =>
    request<void>(`/api/v1/templates/${id}/favorite`, { method: value ? 'POST' : 'DELETE' }),
  uploadTemplateAsset: (templateId: string, file: File) => {
    const form = new FormData()
    form.set('file', file, file.name)
    return request<{ assetId: string; url: string; mime: string; bytes: number }>(
      `/api/v1/templates/${templateId}/assets`,
      { method: 'POST', body: form },
    )
  },
  uploadTemplateThumbnail: (id: string, image: Blob, filename = 'thumbnail.png') => {
    const form = new FormData()
    form.set('file', image, filename)
    return request<{ assetId: string; url: string; mime: string; width: number; height: number; bytes: number }>(
      `/api/v1/templates/${id}/thumbnail`,
      { method: 'POST', body: form },
    )
  },

  getDraft: (id: string) => request<TemplateDraft>(`/api/v1/templates/${id}/draft`),
  saveDraft: (id: string, content: unknown, revision = 0, baseVersion = 0) =>
    request<TemplateDraft>(`/api/v1/templates/${id}/draft`, {
      method: 'PUT',
      body: JSON.stringify({ content, revision, baseVersion }),
    }),
  deleteDraft: (id: string) =>
    request<void>(`/api/v1/templates/${id}/draft`, { method: 'DELETE' }),
  validateTemplate: (id: string, content: unknown, data: Record<string, unknown> | null = null, index = 0) =>
    request<{ issues: ValidationIssue[] }>(`/api/v1/templates/${id}/validate`, {
      method: 'POST',
      body: JSON.stringify({ content, data: data ?? {}, index }),
    }),
  exportMedia: (
    id: string,
    content: unknown,
    data: Record<string, unknown> | null,
    format: string,
    index = 0,
    dpi = 0,
    options: {
      rows?: Record<string, unknown>[]
      pages?: number[]
      order?: 'record' | 'page'
      baseName?: string
      filenameSuffix?: string
      page?: number
    } = {},
  ) =>
    requestBlob(`/api/v1/templates/${id}/export-media`, {
      method: 'POST',
      body: JSON.stringify({
        content,
        data: data ?? {},
        index,
        dpi,
        format,
        ...(options.rows ? { rows: options.rows } : {}),
        ...(options.pages ? { pages: options.pages } : {}),
        ...(options.order ? { order: options.order } : {}),
        ...(options.baseName ? { baseName: options.baseName } : {}),
        ...(options.filenameSuffix ? { filenameSuffix: options.filenameSuffix } : {}),
        ...(options.page !== undefined ? { page: options.page } : {}),
      }),
    }),
  formatData: (rows: Record<string, unknown>[], formats: Record<string, unknown>) =>
    request<{ rows: Record<string, unknown>[] }>('/api/v1/format-data', {
      method: 'POST',
      body: JSON.stringify({ rows, formats }),
    }),
  publishDraft: (id: string, changelog = '') =>
    request<TemplateVersion>(`/api/v1/templates/${id}/publish`, {
      method: 'POST',
      body: JSON.stringify({ changelog }),
    }),
  listVersions: (id: string) =>
    request<{ items: TemplateVersion[] }>(`/api/v1/templates/${id}/versions`),
  getVersion: (id: string, version: number) =>
    request<TemplateVersion>(`/api/v1/templates/${id}/versions/${version}`),
  restoreVersion: (id: string, version: number) =>
    request<TemplateDraft>(`/api/v1/templates/${id}/versions/${version}/restore`, {
      method: 'POST',
    }),
  exportURL: (id: string, opts: { version?: number; draft?: boolean } = {}) => {
    const params = new URLSearchParams()
    if (opts.version) params.set('version', String(opts.version))
    if (opts.draft) params.set('draft', '1')
    const query = params.toString()
    return `/api/v1/templates/${id}/export${query ? `?${query}` : ''}`
  },

  getNotificationSettings: () => request<NotificationSettings>('/api/v1/notifications/settings'),
  updateNotificationSettings: (body: Record<string, unknown>) =>
    request<NotificationSettings>('/api/v1/notifications/settings', {
      method: 'PATCH', body: JSON.stringify(body),
    }),
  testNotification: () =>
    request<{ ok: boolean }>('/api/v1/notifications/test', { method: 'POST' }),
  listAudit: (params: { q?: string; action?: string; outcome?: string; severity?: string; actorId?: string; from?: string; to?: string; limit?: number; offset?: number }) =>
    request<{ items: AuditEvent[]; total: number; limit: number; offset: number }>(`/api/v1/audit${query(params)}`),
  auditExportURL: (params: { q?: string; action?: string; outcome?: string; severity?: string; actorId?: string; from?: string; to?: string }) =>
    `/api/v1/audit/export${query(params)}`,
  listNotifications: (limit = 50) =>
    request<{ items: NotificationOutboxItem[] }>(`/api/v1/notifications/outbox?limit=${limit}`),
  retryNotification: (id: string) =>
    request<{ ok: boolean }>(`/api/v1/notifications/outbox/${id}/retry`, { method: 'POST' }),
  getFeatures: () => request<FeatureFlags>('/api/v1/features'),
  getSystemSettings: () => request<SystemSettings>('/api/v1/settings'),
  listBackups: () => request<{ items: BackupRun[] }>('/api/v1/backups'),
  getPendingRestore: () => request<PendingRestoreInfo>('/api/v1/backups/restore/pending'),
  discardPendingRestore: () => request<{ pending: boolean }>('/api/v1/backups/restore/pending', { method: 'DELETE' }),
  runBackup: () => request<BackupRun>('/api/v1/backups/run', { method: 'POST' }),
  getResticStatus: () => request<ResticStatus>('/api/v1/backups/restic/status'),
  listResticSnapshots: () => request<{ items: ResticSnapshot[] }>('/api/v1/backups/restic/snapshots'),
  checkRestic: () => request<{ ok: boolean; output: string }>('/api/v1/backups/restic/check', { method: 'POST' }),
  initRestic: () => request<ResticStatus>('/api/v1/backups/restic/init', { method: 'POST' }),
  prepareResticMount: () => request<{ ok: boolean; message?: string; mountPoint?: string; repoPath?: string }>('/api/v1/backups/restic/prepare', { method: 'POST' }),
  restoreRestic: (snapshotId: string) =>
    request<{ staged: boolean; restartRequired: boolean; message: string }>('/api/v1/backups/restic/restore', {
      method: 'POST', body: JSON.stringify({ snapshotId }),
    }),
  runRetention: () => request<{ deleted: number; retentionDays: number }>('/api/v1/settings/retention/run', { method: 'POST' }),
  updateSystemSettings: (body: { sidecarPrintEnabled: boolean; sessionTimeoutMinutes: number; retentionEnabled: boolean; retentionDays: number; retentionCron: string; backupEnabled: boolean; backupCron: string; backupRepoPath: string; backupMountPoint: string; backupRepoPassword?: string; backupProtocol: string; backupServer: string; backupShare: string; backupSmbUsername: string; backupSmbPassword?: string; backupSecurity: string; backupKerberosPrincipal: string; backupKerberosKeytab: string; backupKerberosPassword?: string; backupRetentionDaily: number; backupRetentionWeekly: number; backupRetentionMonthly: number }) =>
    request<SystemSettings>('/api/v1/settings', { method: 'PATCH', body: JSON.stringify(body) }),
  listNotificationProfiles: () =>
    request<{ items: NotificationProfile[] }>('/api/v1/notifications/profiles'),
  createNotificationProfile: (body: Record<string, unknown>) =>
    request<NotificationProfile>('/api/v1/notifications/profiles', { method: 'POST', body: JSON.stringify(body) }),
  updateNotificationProfile: (id: string, body: Record<string, unknown>) =>
    request<NotificationProfile>(`/api/v1/notifications/profiles/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteNotificationProfile: (id: string) =>
    request<void>(`/api/v1/notifications/profiles/${id}`, { method: 'DELETE' }),
  testNotificationProfile: (id: string) =>
    request<{ ok: boolean; queued: boolean }>(`/api/v1/notifications/profiles/${id}/test`, { method: 'POST' }),

  listConnectors: () => request<{ items: Connector[] }>('/api/v1/connectors'),
  uploadConnectorFile: (file: File) => {
    const form = new FormData()
    form.set('file', file, file.name)
    return request<{ assetId: string; name: string; path: string; mime: string; bytes: number }>(
      '/api/v1/connectors/files', { method: 'POST', body: form },
    )
  },
  downloadConnectorFile: async (assetId: string) => {
    const id = assetId.replace(/^asset:/, '')
    const result = await requestBlob(`/api/v1/connectors/files/${encodeURIComponent(id)}`)
    return result.blob
  },
  getConnector: (id: string) => request<Connector>(`/api/v1/connectors/${id}`),
  createConnector: (body: Record<string, unknown>) =>
    request<Connector>('/api/v1/connectors', { method: 'POST', body: JSON.stringify(body) }),
  updateConnector: (id: string, body: Record<string, unknown>) =>
    request<Connector>(`/api/v1/connectors/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteConnector: (id: string) =>
    request<void>(`/api/v1/connectors/${id}`, { method: 'DELETE' }),
  testConnector: (body: Record<string, unknown>) =>
    request<{ ok: boolean; elapsedMs: number }>('/api/v1/connectors/test', {
      method: 'POST', body: JSON.stringify(body),
    }),
  previewConnector: (body: Record<string, unknown>) =>
    request<ConnectorPreview>('/api/v1/connectors/preview', {
      method: 'POST', body: JSON.stringify(body),
    }),
  browseConnector: (body: Record<string, unknown>) =>
    request<{ items: ConnectorTable[] }>('/api/v1/connectors/browse', {
      method: 'POST', body: JSON.stringify(body),
    }),
  browseSavedConnector: (id: string) =>
    request<{ items: ConnectorTable[] }>(`/api/v1/connectors/${id}/browse`, { method: 'POST' }),
  checkConnectorHealth: (id: string) =>
    request<Connector>(`/api/v1/connectors/${id}/health`, { method: 'POST' }),
  acceptConnectorSchema: (id: string, fingerprint: string) =>
    request<void>(`/api/v1/connectors/${id}/schema/accept`, {
      method: 'POST', body: JSON.stringify({ fingerprint }),
    }),
  testSavedConnector: (id: string) =>
    request<{ ok: boolean; elapsedMs: number }>(`/api/v1/connectors/${id}/test`, { method: 'POST' }),
  previewSavedConnector: (id: string, body: Record<string, unknown>) =>
    request<ConnectorPreview>(`/api/v1/connectors/${id}/preview`, {
      method: 'POST', body: JSON.stringify(body),
    }),
  printConnector: (id: string, body: Record<string, unknown>) =>
    request<PrintBatch>(`/api/v1/connectors/${id}/print`, {
      method: 'POST', body: JSON.stringify(body),
    }),

  listAgents: () => request<{ items: Agent[] }>('/api/v1/agents'),
  createAgent: (body: { name: string; siteId?: string; platform?: string; folderId?: string; operatingStart?: string; operatingEnd?: string; operatingDays?: number[]; offlineAlerts?: boolean }) =>
    request<{ agent: Agent; token: string; config: AgentConfig }>('/api/v1/agents', { method: 'POST', body: JSON.stringify(body) }),
  updateAgent: (id: string, body: { name: string; siteId?: string; platform?: string; folderId?: string; operatingStart?: string; operatingEnd?: string; operatingDays?: number[]; offlineAlerts?: boolean }) =>
    request<Agent>(`/api/v1/agents/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  revokeAgent: (id: string) =>
    request<void>(`/api/v1/agents/${id}/revoke`, { method: 'POST' }),
  listPrinters: () => request<{ items: Printer[] }>('/api/v1/printers'),
  createPrinter: (body: Partial<Printer>) =>
    request<Printer>('/api/v1/printers', { method: 'POST', body: JSON.stringify(body) }),
  updatePrinter: (id: string, body: Partial<Printer>) =>
    request<Printer>(`/api/v1/printers/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deletePrinterPermanent: (id: string) =>
    request<void>(`/api/v1/printers/${id}/permanent`, { method: 'DELETE' }),
  disablePrinter: (id: string) =>
    request<void>(`/api/v1/printers/${id}`, { method: 'DELETE' }),
  listPrintJobs: (status = '', limit = 100) => {
    const params = new URLSearchParams({ limit: String(limit) })
    if (status) params.set('status', status)
    return request<{ items: PrintJob[] }>(`/api/v1/print-jobs?${params.toString()}`)
  },
  createPrintJob: (body: { templateId: string; version?: number; printerId: string; copies: number }) =>
    request<PrintJob>('/api/v1/print-jobs', { method: 'POST', body: JSON.stringify(body) }),
  getPrintJob: (id: string) =>
    request<{ job: PrintJob; events: PrintJobEvent[] }>(`/api/v1/print-jobs/${id}`),
  cancelPrintJob: (id: string) =>
    request<PrintJob>(`/api/v1/print-jobs/${id}/cancel`, { method: 'POST' }),
  reprintPrintJob: (id: string) =>
    request<PrintJob>(`/api/v1/print-jobs/${id}/reprint`, { method: 'POST' }),
  printJobPayload: (id: string) =>
    request<string>(`/api/v1/print-jobs/${id}/payload`, { headers: { Accept: 'text/plain' } }),
  listPrintBatches: (limit = 50) =>
    request<{ items: PrintBatch[] }>(`/api/v1/print-batches?limit=${limit}`),
  createPrintBatch: (form: FormData) =>
    request<PrintBatch>('/api/v1/print-batches', { method: 'POST', body: form }),
  getPrintBatch: (id: string) =>
    request<{ batch: PrintBatch; jobs: PrintJob[] }>(`/api/v1/print-batches/${id}`),
  cancelPrintBatch: (id: string) =>
    request<PrintBatch>(`/api/v1/print-batches/${id}/cancel`, { method: 'POST' }),
  listPrintProfiles: () => request<{ items: PrintProfile[] }>('/api/v1/print-profiles'),
  createPrintProfile: (body: Record<string, unknown>) =>
    request<PrintProfile>('/api/v1/print-profiles', { method: 'POST', body: JSON.stringify(body) }),
  updatePrintProfile: (id: string, body: Record<string, unknown>) =>
    request<PrintProfile>(`/api/v1/print-profiles/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deletePrintProfile: (id: string) =>
    request<void>(`/api/v1/print-profiles/${id}`, { method: 'DELETE' }),
  printPrintProfile: (id: string, body: { params?: Record<string, string>; copies?: number } = {}) =>
    request<PrintBatch>(`/api/v1/print-profiles/${id}/print`, { method: 'POST', body: JSON.stringify(body) }),
  previewPrintProfile: (id: string, body: { params?: Record<string, string> } = {}) =>
    request<ConnectorPreview>(`/api/v1/print-profiles/${id}/preview`, { method: 'POST', body: JSON.stringify(body) }),
  listPrintSchedules: () => request<{ items: PrintSchedule[] }>('/api/v1/print-schedules'),
  createPrintSchedule: (body: Record<string, unknown>) =>
    request<PrintSchedule>('/api/v1/print-schedules', { method: 'POST', body: JSON.stringify(body) }),
  updatePrintSchedule: (id: string, body: Record<string, unknown>) =>
    request<PrintSchedule>(`/api/v1/print-schedules/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deletePrintSchedule: (id: string) =>
    request<void>(`/api/v1/print-schedules/${id}`, { method: 'DELETE' }),
  setPrintScheduleEnabled: (id: string, enabled: boolean) =>
    request<PrintSchedule>(`/api/v1/print-schedules/${id}/enabled`, {
      method: 'POST', body: JSON.stringify({ enabled }),
    }),
  runPrintSchedule: (id: string) =>
    request<PrintJob>(`/api/v1/print-schedules/${id}/run`, { method: 'POST' }),

  listUsers: () => request<{ items: User[] }>('/api/v1/users'),
  createUser: (body: {
    username: string
    displayName?: string
    email?: string
    password: string
    roles: string[]
    primaryRole: string
  }) => request<User>('/api/v1/users', { method: 'POST', body: JSON.stringify(body) }),
  deleteUser: (id: string) => request<void>(`/api/v1/users/${id}`, { method: 'DELETE' }),
  updateUser: (id: string, body: { displayName?: string; email?: string; active?: boolean; roles?: string[]; primaryRole?: string }) =>
    request<User>(`/api/v1/users/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  setPassword: (id: string, password: string) =>
    request<void>(`/api/v1/users/${id}/password`, { method: 'POST', body: JSON.stringify({ password }) }),
  listRoles: () => request<{ items: Role[] }>('/api/v1/roles'),
  getRolePermissions: () => request<RolePermissionMatrix>('/api/v1/role-permissions'),
  updateRolePermissions: (roleId: string, permissions: string[]) =>
    request<RolePermissionMatrix>(`/api/v1/roles/${roleId}/permissions`, {
      method: 'PUT', body: JSON.stringify({ permissions }),
    }),
  listPermissions: () => request<{ items: Permission[] }>('/api/v1/permissions'),
}
