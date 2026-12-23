<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import Icon from './Icon.svelte'
  import { Button, PageHeader } from 'carbon-components-svelte'
  import { dismissable } from '../lib/dismissable'
  import TablePager from './TablePager.svelte'
  import { namedQueryParams } from '../lib/query-params'
  import * as XLSX from 'xlsx'
  import { AccessPasswordRequiredError, readAccessTables } from '../lib/access'
  import { joinTableLabel, joinTableRows, tableColumns, validateTableJoin, type TableJoinConfig, type TableJoinSpec } from '../lib/tableJoin'
  import type { Connector, ConnectorPreview, ConnectorTable, Printer, TemplateSummary } from '../lib/types'
  import { pushToast } from '../lib/toast'

  interface StaticTable {
    name: string
    rows: Record<string, unknown>[]
  }

  let { permissions }: { permissions: string[] } = $props()
  const canManage = $derived(permissions.includes('connector.manage'))
  const canTest = $derived(permissions.includes('connector.test'))
  const canPreview = $derived(permissions.includes('dataset.preview'))
  const canPrint = $derived(permissions.includes('print.submit') && canPreview)

  function defaultOptions(kind: string): Record<string, unknown> {
    switch (kind) {
      case 'csv':
        return { delimiter: ',', hasHeader: true }
      case 'json':
        return { jsonPath: '', hasHeader: true }
      case 'xlsx':
        return { sheet: '', hasHeader: true }
      case 'access':
        return { hasHeader: true }
      case 'http':
        return { method: 'GET', auth: 'none', headers: {}, jsonPath: '', body: '', apiKeyHeader: 'X-API-Key' }
      case 'sidecar':
        return { healthPath: '/health', previewPath: '/preview', pack: '', auth: 'bearer', apiKeyHeader: 'X-API-Key' }
      default:
        return {}
    }
  }

  const emptyForm = () => ({
    name: '', kind: 'postgres', host: '', port: 5432, database: '', username: '',
    password: '', path: '', sslMode: 'prefer', query: '',
    queryLimit: 100, timeoutSeconds: 15, status: 'draft',
    options: {} as Record<string, unknown>, fieldMap: {} as Record<string, string>,
  })

  let connectors = $state<Connector[]>([])
  let selectedId = $state('')
  const selectedConnector = $derived(connectors.find((c) => c.id === selectedId))
  let form = $state(emptyForm())
  let loading = $state(true)
  let error = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Connector error', error) })
  $effect(() => { if (notice) pushToast('success', 'Connector', notice) })

  let saving = $state(false)
  let testing = $state(false)
  let previewing = $state(false)
  let deleting = $state(false)
  let preview = $state<ConnectorPreview | null>(null)
  let previewPage = $state(1)
  let wizardPreviewPage = $state(1)
  const previewPageSize = 50
  const pagedPreviewRows = $derived((preview?.rows || []).slice((previewPage - 1) * previewPageSize, previewPage * previewPageSize))
  let previewError = $state('')
  let placeholders = $state<string[]>([])
  let tables = $state<ConnectorTable[]>([])
  let browsing = $state(false)
  let browseOpen = $state(false)
  let browseError = $state('')
  let browseSearch = $state('')
  let wizardOpen = $state(false)
  let wizardStep = $state<'type' | 'config' | 'preview'>('type')
  let wizardEditing = $state(false)
  let wizardReturnId = $state('')
  let wizardError = $state('')
  let wizardPreview = $state<ConnectorPreview | null>(null)
  const pagedWizardRows = $derived((wizardPreview?.rows || []).slice((wizardPreviewPage - 1) * previewPageSize, wizardPreviewPage * previewPageSize))
  let wizardPreviewError = $state('')
  let wizardTesting = $state(false)
  let wizardPreviewing = $state(false)
  let wizardSaving = $state(false)
  let wizardTables = $state<ConnectorTable[]>([])
  let wizardBrowseOpen = $state(false)
  let wizardBrowseError = $state('')
  let wizardBrowseSearch = $state('')
  let uploadingFile = $state(false)
  let headersText = $state('{}')
  let fileInput = $state<HTMLInputElement>()

  // Static file sources (CSV/TSV, JSON, Excel, Access) are parsed in the browser
  // for table selection and left joins, then stored as a normalized JSON snapshot
  // so previews, schedules and print jobs read the same rows on the server.
  let staticTables = $state<StaticTable[]>([])
  let staticSelection = $state('0')
  let staticJoinDraft = $state<TableJoinConfig>({ baseTable: '', joins: [] })
  let staticJoinError = $state('')
  let staticError = $state('')
  let staticLoading = $state(false)
  let staticFileName = $state('')
  let staticSourcePath = $state('')
  let staticSnapshotPath = $state('')
  let staticSnapshotSignature = $state('')
  let staticPassword = $state('')
  let staticSourceFile: File | Blob | null = null

  let templates = $state<TemplateSummary[]>([])
  let printers = $state<Printer[]>([])
  let printForm = $state({ templateId: '', printerId: '', copies: 1, limit: 100, name: '' })
  let printParams = $state<Record<string, string>>({})
  const printParamNames = $derived(
    ['postgres', 'postgresql', 'mysql', 'mariadb', 'sqlserver', 'mssql', 'sqlite', 'sqlite3'].includes(form.kind)
      ? namedQueryParams(form.query)
      : [],
  )
  let printing = $state(false)
  let healthChecking = $state(false)

  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  function formatDate(value?: string) {
    if (!value) return '—'
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  async function loadConnectors(selectFirst = false) {
    connectors = (await api.listConnectors()).items
    if (selectFirst && !selectedId && connectors.length) selectConnector(connectors[0])
  }

  async function loadPrintOptions() {
    templates = (await api.listTemplates({ status: 'published', limit: 200 })).items
    printers = (await api.listPrinters()).items.filter((p) => p.enabled)
    if (!printForm.templateId && templates.length) printForm.templateId = templates[0].id
    if (!printForm.printerId && printers.length) printForm.printerId = printers[0].id
  }

  async function load() {
    loading = true
    error = ''
    try {
      await Promise.all([loadConnectors(true), loadPrintOptions()])
      await loadPlaceholders()
    } catch (err) {
      error = message(err)
    } finally {
      loading = false
    }
  }

  function resetStaticState() {
    staticTables = []
    staticSelection = '0'
    staticJoinDraft = { baseTable: '', joins: [] }
    staticJoinError = ''
    staticError = ''
    staticLoading = false
    staticFileName = ''
    staticSourcePath = ''
    staticSnapshotPath = ''
    staticSnapshotSignature = ''
    staticPassword = ''
    staticSourceFile = null
  }

  function selectConnector(item: Connector) {
    resetStaticState()
    selectedId = item.id
    form = {
      name: item.name, kind: item.kind, host: item.host || '', port: item.port || defaultPort(item.kind),
      database: item.database || '', username: item.username || '', password: '', path: item.path || '',
      sslMode: item.sslMode || '', query: item.query || '', queryLimit: item.queryLimit || 100,
      timeoutSeconds: item.timeoutSeconds || 15, status: item.status || 'draft',
      options: { ...defaultOptions(item.kind), ...(item.options || {}) },
      fieldMap: { ...(item.fieldMap || {}) },
    }
    headersText = JSON.stringify((item.options?.headers as Record<string, string>) || {}, null, 2)
    printParams = {}
    preview = null
    previewError = ''
    notice = ''
    error = ''
  }

  function newConnector() {
    wizardReturnId = selectedId
    selectedId = ''
    resetStaticState()
    form = emptyForm()
    preview = null
    previewError = ''
    notice = ''
    error = ''
    tables = []
    browseOpen = false
    wizardEditing = false
    wizardStep = 'type'
    wizardOpen = true
    wizardError = ''
    wizardPreview = null
    wizardPreviewError = ''
    wizardTables = []
    wizardBrowseOpen = false
    headersText = '{}'
    loadPlaceholders()
  }

  function openEditWizard(item: Connector) {
    selectConnector(item)
    wizardReturnId = item.id
    wizardEditing = true
    wizardStep = 'config'
    wizardOpen = true
    wizardError = ''
    wizardPreview = null
    wizardPreviewError = ''
    wizardTables = []
    wizardBrowseOpen = false
    if (isStaticKind(item.kind)) void hydrateStaticSource(item)
  }

  function discardWizard() {
    resetStaticState()
    wizardOpen = false
    wizardStep = 'type'
    wizardError = ''
    wizardPreview = null
    wizardPreviewError = ''
    wizardTables = []
    wizardBrowseOpen = false
    const returnTo = connectors.find((item) => item.id === wizardReturnId)
    if (returnTo) selectConnector(returnTo)
    else {
      selectedId = ''
      form = emptyForm()
    }
    wizardReturnId = ''
  }

  function chooseKind(kind: string) {
    resetStaticState()
    form = { ...emptyForm(), kind, options: defaultOptions(kind), port: defaultPort(kind) }
    headersText = '{}'
    wizardStep = 'config'
    wizardError = ''
    wizardPreview = null
    wizardPreviewError = ''
    wizardTables = []
    wizardBrowseOpen = false
  }

  function kindLabel(kind: string) {
    const map: Record<string, string> = {
      postgres: 'PostgreSQL', mysql: 'MySQL / MariaDB', sqlserver: 'SQL Server', sqlite: 'SQLite file',
      csv: 'CSV / TSV file', json: 'JSON file', xlsx: 'Excel workbook', access: 'Microsoft Access', http: 'HTTP / REST API', sidecar: 'Sidecar pack',
    }
    return map[kind] || kind
  }

  function kindCategory(kind: string) {
    if (['postgres', 'mysql', 'sqlserver', 'sqlite'].includes(kind)) return 'Database'
    if (['csv', 'json', 'xlsx', 'access'].includes(kind)) return 'File'
    if (kind === 'http') return 'Service'
    if (kind === 'sidecar') return 'Service'
    return 'Other'
  }

  function optString(key: string, fallback = '') {
    const value = form.options[key]
    return value === undefined || value === null ? fallback : String(value)
  }

  function optBool(key: string, fallback = false) {
    return typeof form.options[key] === 'boolean' ? form.options[key] as boolean : fallback
  }

  function setOption(key: string, value: unknown) {
    form = { ...form, options: { ...form.options, [key]: value } }
  }

  function isDatabaseKind(kind: string) {
    return ['postgres', 'mysql', 'sqlserver', 'sqlite'].includes(kind)
  }

  function isFileKind(kind: string) {
    return ['csv', 'json', 'xlsx', 'access'].includes(kind)
  }

  function isStaticKind(kind: string) {
    return ['csv', 'json', 'xlsx', 'access'].includes(kind)
  }

  function namePlaceholder(kind: string) {
    switch (kind) {
      case 'postgres': return 'Odoo production'
      case 'mysql': return 'ERPNext database'
      case 'sqlserver': return 'Epicor read-only replica'
      case 'sqlite': return 'Local reference database'
      case 'csv': return 'Warehouse CSV'
      case 'json': return 'API export JSON'
      case 'xlsx': return 'Production schedule workbook'
      case 'access': return 'Legacy Access database'
      case 'http': return 'ERP REST API'
      case 'sidecar': return 'ERP sidecar pack'
      default: return 'Connector name'
    }
  }

  function sourcePathPlaceholder(kind: string) {
    switch (kind) {
      case 'json': return 'asset:… or /data/readonly/source.json'
      case 'xlsx': return 'asset:… or /data/readonly/source.xlsx'
      case 'access': return 'asset:… (.mdb or .accdb)'
      case 'sqlite': return 'asset:… or /data/readonly/source.db'
      default: return 'asset:… or /data/readonly/source.csv'
    }
  }

  function hostPlaceholder(kind: string) {
    switch (kind) {
      case 'mysql': return '192.168.1.21'
      case 'sqlserver': return '192.168.1.22'
      case 'http': return 'https://api.example.com'
      case 'sidecar': return 'http://127.0.0.1:8790'
      default: return '192.168.1.20'
    }
  }

  function databasePlaceholder(kind: string) {
    switch (kind) {
      case 'mysql': return 'erpnext'
      case 'sqlserver': return 'Epicor'
      default: return 'erp'
    }
  }

  function queryPlaceholder(kind: string) {
    if (kind === 'sqlserver') return 'SELECT TOP 100 name, asset_tag FROM assets'
    if (kind === 'sqlite') return 'SELECT name, value FROM settings'
    return 'SELECT name, asset_tag FROM assets WHERE active = 1'
  }

  function connectorSource(item: Connector) {
    if (item.kind === 'sqlite') return item.path || ''
    if (item.kind === 'postgres' || item.kind === 'mysql' || item.kind === 'sqlserver') {
      return `${item.host || ''}:${item.port || ''}${item.database ? `/${item.database}` : ''}`
    }
    if (isFileKind(item.kind)) return String(item.options?.fileName || item.path || '')
    return `${item.host || ''}${item.path || ''}`
  }

  function staticBaseName(name: string) {
    return name.replace(/\.[^.]+$/, '') || 'source'
  }

  function normalizeStaticValue(value: unknown): unknown {
    if (value instanceof Date && !Number.isNaN(value.getTime())) {
      const year = value.getFullYear()
      const month = String(value.getMonth() + 1).padStart(2, '0')
      const day = String(value.getDate()).padStart(2, '0')
      return `${year}-${month}-${day}`
    }
    if (typeof value === 'bigint') return value.toString()
    if (value instanceof Uint8Array || value instanceof ArrayBuffer || ArrayBuffer.isView(value)) {
      return `[binary ${value.byteLength} bytes]`
    }
    return value
  }

  function normalizeStaticRows(rows: Record<string, unknown>[]): Record<string, unknown>[] {
    return rows.map((row) => {
      const next: Record<string, unknown> = {}
      for (const [key, value] of Object.entries(row)) next[key] = normalizeStaticValue(value)
      return next
    })
  }

  function jsonPathValue(root: unknown, path: string): unknown {
    let current: unknown = root
    const normalized = path.trim().replace(/^\$/, '').replace(/^\./, '')
    if (!normalized) return current
    for (const token of normalized.replace(/\[/g, '.').replace(/\]/g, '').replace(/['"]/g, '').split('.')) {
      if (!token) continue
      if (Array.isArray(current)) {
        const index = Number(token)
        if (!Number.isInteger(index) || index < 0 || index >= current.length) return undefined
        current = current[index]
      } else if (current && typeof current === 'object') {
        if (!(token in (current as Record<string, unknown>))) return undefined
        current = (current as Record<string, unknown>)[token]
      } else {
        return undefined
      }
    }
    return current
  }

  function staticTablesFromJson(value: unknown, fileName: string, jsonPath = ''): StaticTable[] {
    let target = value
    if (jsonPath.trim()) {
      target = jsonPathValue(value, jsonPath)
      if (target === undefined) throw new Error(`JSON path “${jsonPath}” was not found`)
    }
    if (Array.isArray(target)) {
      const rows = normalizeStaticRows(target.filter((item): item is Record<string, unknown> => !!item && typeof item === 'object' && !Array.isArray(item)))
      if (!rows.length) throw new Error('no records found')
      return [{ name: staticBaseName(fileName), rows }]
    }
    if (target && typeof target === 'object') {
      const tables = Object.entries(target as Record<string, unknown>)
        .filter(([, item]) => Array.isArray(item))
        .map(([name, item]) => ({
          name,
          rows: normalizeStaticRows((item as unknown[]).filter((row): row is Record<string, unknown> => !!row && typeof row === 'object' && !Array.isArray(row))),
        }))
        .filter((table) => table.rows.length > 0)
      if (tables.length) return tables
      const rows = normalizeStaticRows([target as Record<string, unknown>])
      if (rows.length) return [{ name: staticBaseName(fileName), rows }]
    }
    throw new Error('no records found')
  }

  async function parseStaticSource(file: File | Blob, kind: string, password: string, options: Record<string, unknown>): Promise<StaticTable[]> {
    const buffer = await file.arrayBuffer()
    if (kind === 'access') {
      const tables = await readAccessTables(buffer, password || undefined)
      const out = tables
        .map((table) => ({ name: table.name, rows: normalizeStaticRows(table.rows as Record<string, unknown>[]) }))
        .filter((table) => table.rows.length > 0)
      if (!out.length) throw new Error('no records found')
      return out
    }
    if (kind === 'json') {
      const text = new TextDecoder().decode(buffer)
      return staticTablesFromJson(JSON.parse(text) as unknown, staticFileName || 'source.json', String(options.jsonPath || ''))
    }
    if (kind === 'csv') {
      const text = new TextDecoder().decode(buffer)
      const delimiter = String(options.delimiter || ',') || ','
      const workbook = XLSX.read(text, { type: 'string', raw: true, cellDates: true, FS: delimiter } as XLSX.ParsingOptions)
      const sheet = workbook.Sheets[workbook.SheetNames[0]]
      if (!sheet) throw new Error('no records found')
      const rows = normalizeStaticRows(XLSX.utils.sheet_to_json(sheet, { defval: '', raw: true }) as Record<string, unknown>[])
      if (!rows.length) throw new Error('no records found')
      return [{ name: staticBaseName(staticFileName || 'source.csv'), rows }]
    }
    if (kind === 'xlsx') {
      const workbook = XLSX.read(buffer, { type: 'array', cellDates: true })
      const out = workbook.SheetNames.map((name) => {
        const rows = normalizeStaticRows(XLSX.utils.sheet_to_json(workbook.Sheets[name], { defval: '', raw: true }) as Record<string, unknown>[])
        return { name, rows }
      }).filter((table) => table.rows.length > 0)
      if (!out.length) throw new Error('no records found')
      return out
    }
    throw new Error(`Unsupported static file kind ${kind}`)
  }

  function staticTableColumnsFor(name: string): string[] {
    const table = staticTables.find((item) => item.name === name)
    return table ? tableColumns(table.rows) : []
  }

  function autoStaticJoinRow(baseTable: string, table: string): TableJoinSpec {
    const baseCols = staticTableColumnsFor(baseTable)
    const rightCols = staticTableColumnsFor(table)
    const shared = baseCols.find((column) => rightCols.some((right) => right.toLowerCase() === column.toLowerCase())) || ''
    const rightMatch = shared ? (rightCols.find((right) => right.toLowerCase() === shared.toLowerCase()) || '') : ''
    return { table, leftColumn: shared, rightColumn: rightMatch }
  }

  function initialStaticJoinDraft(tables: StaticTable[]): TableJoinConfig {
    if (tables.length < 2) return { baseTable: tables[0]?.name || '', joins: [] }
    const baseTable = tables[0].name
    return { baseTable, joins: [autoStaticJoinRow(baseTable, tables[1].name)] }
  }

  function invalidateStaticSnapshot() {
    staticSnapshotPath = ''
    staticSnapshotSignature = ''
  }

  function staticSelectionSignature(): string {
    return JSON.stringify({
      asset: staticSourcePath,
      kind: form.kind,
      selection: staticSelection,
      join: staticSelection === 'join' ? staticJoinDraft : null,
      delimiter: form.options.delimiter,
      jsonPath: form.options.jsonPath,
      fileName: staticFileName,
    })
  }

  function resolveStaticRows(): Record<string, unknown>[] {
    if (!staticTables.length) return []
    if (staticSelection === 'join') {
      const issue = validateTableJoin(staticTables, staticJoinDraft)
      if (issue) throw new Error(issue)
      return joinTableRows(staticTables, staticJoinDraft).rows
    }
    if (staticSelection === 'all') return staticTables.flatMap((table) => table.rows)
    const table = staticTables[Number(staticSelection)] || staticTables[0]
    return table?.rows || []
  }

  function staticSelectionLabel(): string {
    if (staticSelection === 'join') return `joined ${joinTableLabel(staticJoinDraft)}`
    if (staticSelection === 'all') return `all ${staticTables.length} tables`
    const table = staticTables[Number(staticSelection)] || staticTables[0]
    return table?.name || 'table'
  }

  function staticRowCount(): number {
    try { return resolveStaticRows().length } catch { return 0 }
  }

  function staticJoinValidationMessage(): string {
    if (staticSelection !== 'join') return ''
    return validateTableJoin(staticTables, staticJoinDraft)
  }

  function selectStaticSelection(value: string) {
    staticSelection = value
    staticJoinError = ''
    if (value === 'join' && (!staticJoinDraft.baseTable || !staticTables.some((table) => table.name === staticJoinDraft.baseTable))) {
      staticJoinDraft = initialStaticJoinDraft(staticTables)
    }
    invalidateStaticSnapshot()
  }

  function setStaticJoinBase(table: string) {
    const previous = staticJoinDraft.baseTable
    let joins = staticJoinDraft.joins
      .filter((join) => join.table !== table)
      .map((join) => {
        const baseCols = staticTableColumnsFor(table)
        const rightCols = staticTableColumnsFor(join.table)
        const leftValid = baseCols.includes(join.leftColumn)
        const rightValid = rightCols.includes(join.rightColumn)
        if (leftValid && rightValid) return join
        if (table !== previous && (!leftValid || !rightValid)) {
          const auto = autoStaticJoinRow(table, join.table)
          return {
            table: join.table,
            leftColumn: leftValid ? join.leftColumn : auto.leftColumn,
            rightColumn: rightValid ? join.rightColumn : auto.rightColumn,
          }
        }
        return join
      })
    if (!joins.length) {
      const other = staticTables.find((tableItem) => tableItem.name !== table)
      if (other) joins = [autoStaticJoinRow(table, other.name)]
    }
    staticJoinDraft = { baseTable: table, joins }
    staticJoinError = ''
    invalidateStaticSnapshot()
  }

  function addStaticJoinRow() {
    const used = new Set([staticJoinDraft.baseTable, ...staticJoinDraft.joins.map((join) => join.table)])
    const other = staticTables.find((table) => !used.has(table.name))
    if (!other) return
    staticJoinDraft = { ...staticJoinDraft, joins: [...staticJoinDraft.joins, autoStaticJoinRow(staticJoinDraft.baseTable, other.name)] }
    staticJoinError = ''
    invalidateStaticSnapshot()
  }

  function updateStaticJoinRow(index: number, patch: Partial<TableJoinSpec>) {
    const next = staticJoinDraft.joins.map((join, i) => i === index ? { ...join, ...patch } : join)
    const previous = staticJoinDraft.joins[index]
    if (previous && patch.table && patch.table !== previous.table) {
      const auto = autoStaticJoinRow(staticJoinDraft.baseTable, patch.table)
      next[index] = { ...next[index], leftColumn: auto.leftColumn, rightColumn: auto.rightColumn }
    }
    staticJoinDraft = { ...staticJoinDraft, joins: next }
    staticJoinError = ''
    invalidateStaticSnapshot()
  }

  function removeStaticJoinRow(index: number) {
    staticJoinDraft = { ...staticJoinDraft, joins: staticJoinDraft.joins.filter((_, i) => i !== index) }
    staticJoinError = ''
    invalidateStaticSnapshot()
  }

  function useSingleStaticTable() {
    staticSelection = '0'
    staticJoinError = ''
    invalidateStaticSnapshot()
  }

  async function parseLoadedStaticFile(fileArg?: File | Blob, nameArg?: string): Promise<boolean> {
    const file = fileArg || staticSourceFile
    const name = nameArg || staticFileName || 'source'
    if (!file || !isStaticKind(form.kind)) return false
    staticLoading = true
    staticError = ''
    staticJoinError = ''
    try {
      let password = staticPassword
      let tables: StaticTable[] | null = null
      for (let attempt = 0; ; attempt += 1) {
        try {
          tables = await parseStaticSource(file, form.kind, password, form.options)
          break
        } catch (err) {
          if (!(err instanceof AccessPasswordRequiredError)) throw err
          if (attempt >= 3) throw new Error('Access database password was not accepted')
          const entered = window.prompt(attempt === 0 ? `Password for ${name}:` : 'Wrong password. Enter the Access database password again:')
          if (entered === null) throw new Error('Access database password is required')
          password = entered
          staticPassword = entered
        }
      }
      staticTables = tables || []
      if (!staticTables.length) throw new Error('no records found')
      staticSelection = '0'
      staticJoinDraft = initialStaticJoinDraft(staticTables)
      invalidateStaticSnapshot()
      return true
    } catch (err) {
      staticTables = []
      staticError = message(err)
      return false
    } finally {
      staticLoading = false
    }
  }

  async function reparseStaticSource() {
    if (!staticSourceFile && staticSourcePath) {
      try {
        staticSourceFile = await api.downloadConnectorFile(staticSourcePath)
      } catch (err) {
        staticError = message(err)
        return
      }
    }
    if (!staticSourceFile) {
      staticError = 'Upload a source file first.'
      return
    }
    const ok = await parseLoadedStaticFile(staticSourceFile, staticFileName || 'source')
    if (!ok) wizardError = staticError
    else wizardError = ''
  }

  async function onStaticOptionChange(key: string, value: unknown) {
    setOption(key, value)
    invalidateStaticSnapshot()
    if (isStaticKind(form.kind) && staticSourceFile) {
      const ok = await parseLoadedStaticFile(staticSourceFile, staticFileName || 'source')
      if (!ok) wizardError = staticError
    }
  }

  async function hydrateStaticSource(item: Connector) {
    const opts = item.options || {}
    staticFileName = String(opts.fileName || staticFileName || '')
    staticSourcePath = String(opts.sourcePath || (item.path?.startsWith('asset:') ? item.path : ''))
    staticSnapshotPath = item.path && opts.materialized ? item.path : ''
    staticLoading = true
    staticError = ''
    try {
      let blob: Blob | null = null
      if (staticSourcePath) blob = await api.downloadConnectorFile(staticSourcePath)
      else if (item.path?.startsWith('asset:')) blob = await api.downloadConnectorFile(item.path)
      if (!blob) {
        staticError = 'Source file is on a server path. Upload the file again to configure tables or joins.'
        return
      }
      staticSourceFile = blob
      const ok = await parseLoadedStaticFile(blob, staticFileName || 'source')
      if (!ok) return
      const mode = String(opts.tableMode || '0')
      const join = opts.join as TableJoinConfig | null | undefined
      if (join && join.baseTable && Array.isArray(join.joins)) staticJoinDraft = JSON.parse(JSON.stringify(join)) as TableJoinConfig
      if (mode === 'join' && staticJoinDraft.baseTable) staticSelection = 'join'
      else if (mode === 'all') staticSelection = 'all'
      else if (/^\d+$/.test(mode) && staticTables[Number(mode)]) staticSelection = mode
      else staticSelection = '0'
    } catch (err) {
      staticError = message(err)
    } finally {
      staticLoading = false
    }
  }

  async function prepareStaticSnapshot(): Promise<boolean> {
    if (!isStaticKind(form.kind) || !staticTables.length) return true
    const signature = staticSelectionSignature()
    if (staticSnapshotPath && staticSnapshotSignature === signature) return true
    let rows: Record<string, unknown>[]
    try {
      rows = resolveStaticRows()
    } catch (err) {
      const text = message(err)
      staticJoinError = text
      wizardError = text
      return false
    }
    if (!rows.length) {
      wizardError = 'The selected table or join returned no rows.'
      return false
    }
    const payload = JSON.stringify(rows)
    const payloadBytes = new TextEncoder().encode(payload).length
    if (payloadBytes > 16 * 1024 * 1024) {
      wizardError = 'Selected static snapshot is larger than 16 MB. Reduce the rows or choose a single table.'
      return false
    }
    try {
      const upload = new File([payload], `${staticBaseName(staticFileName || form.name || 'connector')}.snapshot.json`, { type: 'application/json' })
      const uploaded = await api.uploadConnectorFile(upload)
      staticSnapshotPath = uploaded.path
      staticSnapshotSignature = signature
      form = {
        ...form,
        path: uploaded.path,
        query: '',
        options: {
          ...form.options,
          materialized: true,
          sourcePath: staticSourcePath || String(form.options.sourcePath || ''),
          sourceAssetId: staticSourcePath ? staticSourcePath.replace(/^asset:/, '') : String(form.options.sourceAssetId || ''),
          fileName: staticFileName || String(form.options.fileName || ''),
          tableMode: staticSelection,
          tableLabel: staticSelectionLabel(),
          join: staticSelection === 'join' ? JSON.parse(JSON.stringify(staticJoinDraft)) : null,
          materializedRows: rows.length,
          snapshotAssetId: uploaded.assetId,
        },
      }
      return true
    } catch (err) {
      wizardError = `Could not store data snapshot: ${message(err)}`
      return false
    }
  }

  async function uploadConnectorSource(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    uploadingFile = true
    wizardError = ''
    staticError = ''
    try {
      const uploaded = await api.uploadConnectorFile(file)
      const ext = (file.name.split('.').pop() || '').toLowerCase()
      const kind = ext === 'csv' || ext === 'tsv' ? 'csv'
        : ext === 'json' ? 'json'
        : ext === 'xlsx' || ext === 'xls' ? 'xlsx'
        : ext === 'mdb' || ext === 'accdb' ? 'access'
        : ext === 'db' || ext === 'sqlite' || ext === 'sqlite3' ? 'sqlite'
        : form.kind
      const options: Record<string, unknown> = {
        ...defaultOptions(kind),
        ...(form.kind === kind ? form.options : {}),
        fileName: uploaded.name,
        sourcePath: uploaded.path,
        sourceAssetId: uploaded.assetId,
      }
      if (ext === 'tsv') options.delimiter = '\t'
      form = {
        ...form,
        kind,
        path: uploaded.path,
        port: kind === 'sqlite' ? 0 : defaultPort(kind),
        query: kind === 'sqlite' || kind === 'http' || kind === 'sidecar' ? form.query : '',
        options,
      }
      if (isStaticKind(kind)) {
        const previousPassword = staticPassword
        resetStaticState()
        if (kind === 'access') staticPassword = previousPassword
        staticFileName = uploaded.name
        staticSourcePath = uploaded.path
        staticSourceFile = file
        const ok = await parseLoadedStaticFile(file, uploaded.name)
        if (!ok) wizardError = staticError
      } else {
        resetStaticState()
      }
    } catch (err) {
      wizardError = message(err)
    } finally {
      uploadingFile = false
    }
  }

  function staticSourceLabel(): string {
    return staticFileName || String(form.options.fileName || form.path || 'source')
  }

  function tableSelectionText(item: Connector): string {
    const opts = item.options || {}
    if (opts.tableLabel) return String(opts.tableLabel)
    return item.query || '—'
  }

  function parseHeaders(): Record<string, string> | null {
    const value = headersText.trim()
    if (!value) return {}
    try {
      const parsed = JSON.parse(value)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
      const out: Record<string, string> = {}
      for (const [key, item] of Object.entries(parsed)) out[key] = String(item)
      return out
    } catch {
      return null
    }
  }

  function wizardRequestBody() {
    const headers = parseHeaders()
    return {
      ...requestBody(),
      options: {
        ...form.options,
        ...(headers ? { headers } : {}),
      },
    }
  }

  async function wizardNext() {
    if (wizardStep === 'type') {
      wizardStep = 'config'
      return
    }
    if (!form.name.trim()) {
      wizardError = 'Connector name is required.'
      return
    }
    if (!parseHeaders()) {
      wizardError = 'Headers must be a valid JSON object.'
      return
    }
    if (isFileKind(form.kind) && !form.path) {
      wizardError = 'Upload a source file first.'
      return
    }
    if (isStaticKind(form.kind) && staticTables.length) {
      wizardError = ''
      if (!(await prepareStaticSnapshot())) return
    }
    wizardError = ''
    wizardStep = 'preview'
    await previewInWizard()
  }

  function wizardBack() {
    if (wizardStep === 'preview') {
      wizardStep = 'config'
      return
    }
    if (wizardStep === 'config' && !wizardEditing) {
      wizardStep = 'type'
    }
  }

  function defaultPort(kind: string) {
    if (kind === 'postgres') return 5432
    if (kind === 'mysql') return 3306
    if (kind === 'sqlserver') return 1433
    return 0
  }

  function onKindChange() {
    form.port = defaultPort(form.kind)
    if (form.kind === 'sqlite') {
      form.host = ''
      form.database = ''
      form.username = ''
      form.password = ''
    } else if (!form.sslMode) {
      form.sslMode = form.kind === 'postgres' ? 'prefer' : 'require'
    }
    preview = null
  }

  function requestBody() {
    return {
      name: form.name, kind: form.kind, host: form.host, port: form.port,
      database: form.database, username: form.username, password: form.password,
      path: form.path, sslMode: form.sslMode, query: form.query,
      queryLimit: form.queryLimit, timeoutSeconds: form.timeoutSeconds, status: form.status,
      options: form.options, fieldMap: form.fieldMap,
    }
  }

  async function loadPlaceholders() {
    placeholders = []
    const tpl = templates.find((item) => item.id === printForm.templateId)
    if (!tpl || !tpl.latestVersion) return
    try {
      const version = await api.getVersion(tpl.id, tpl.latestVersion)
      const raw = JSON.stringify(version.content)
      const found = new Set<string>()
      for (const match of raw.matchAll(/\{\{\s*([^{}]+?)\s*\}\}/g)) {
        const token = match[1].trim()
        if (token) found.add(token)
      }
      placeholders = [...found].sort()
      autoMap(preview?.columns.map((c) => c.name) || [])
    } catch {
      placeholders = []
    }
  }

  function setMapping(token: string, column: string) {
    const next = { ...form.fieldMap }
    if (column) next[token] = column
    else delete next[token]
    form = { ...form, fieldMap: next }
  }

  function autoMap(columns: string[]) {
    if (!columns.length) return
    const next = { ...form.fieldMap }
    for (const token of placeholders) {
      if (next[token]) continue
      const match = columns.find((name) => name.toLowerCase() === token.toLowerCase())
      if (match) next[token] = match
    }
    form = { ...form, fieldMap: next }
  }

  async function browseSchema() {
    browsing = true
    browseError = ''
    error = ''
    try {
      const result = selectedId && !form.password
        ? await api.browseSavedConnector(selectedId)
        : await api.browseConnector(requestBody())
      tables = result.items
      browseOpen = true
      if (!tables.length) browseError = 'No tables or views found.'
    } catch (err) {
      browseError = message(err)
    } finally {
      browsing = false
    }
  }

  function quoteIdent(name: string) {
    if (form.kind === 'mysql') return '`' + name.replace(/`/g, '``') + '`'
    if (form.kind === 'sqlserver') return '[' + name.replace(/]/g, ']]') + ']'
    return '"' + name.replace(/"/g, '""') + '"'
  }

  function useTable(table: ConnectorTable) {
    const target = table.schema && table.schema !== 'main'
      ? `${quoteIdent(table.schema)}.${quoteIdent(table.name)}`
      : quoteIdent(table.name)
    form.query = form.kind === 'sqlserver'
      ? `SELECT TOP 100 * FROM ${target}`
      : `SELECT * FROM ${target} LIMIT 100`
    browseOpen = false
    preview = null
    previewError = ''
  }

  async function checkHealth() {
    if (!selectedId) return
    healthChecking = true
    error = ''
    notice = ''
    try {
      const item = await api.checkConnectorHealth(selectedId)
      await loadConnectors()
      notice = `Health: ${item.healthStatus}${item.healthError ? ` · ${item.healthError}` : ''}`
    } catch (err) {
      error = message(err)
    } finally {
      healthChecking = false
    }
  }

  async function acceptSchema() {
    if (!selectedId || !preview) return
    try {
      await api.acceptConnectorSchema(selectedId, preview.fingerprint)
      preview = { ...preview, schemaDrift: false }
      const item = await api.checkConnectorHealth(selectedId)
      await loadConnectors()
      notice = `New schema fingerprint accepted. Health: ${item.healthStatus}.`
    } catch (err) {
      error = message(err)
    }
  }

  async function saveConnector(event: SubmitEvent) {
    event.preventDefault()
    saving = true
    error = ''
    notice = ''
    try {
      const saved = selectedId
        ? await api.updateConnector(selectedId, requestBody())
        : await api.createConnector(requestBody())
      selectedId = saved.id
      form.password = ''
      await loadConnectors()
      notice = `Connector “${saved.name}” saved.`
    } catch (err) {
      error = message(err)
    } finally {
      saving = false
    }
  }

  async function testConnection() {
    testing = true
    error = ''
    notice = ''
    try {
      const result = selectedId && !form.password
        ? await api.testSavedConnector(selectedId)
        : await api.testConnector(requestBody())
      notice = `Connection OK in ${result.elapsedMs} ms.`
    } catch (err) {
      error = message(err)
    } finally {
      testing = false
    }
  }

  function currentParams() {
    const out: Record<string, string> = {}
    for (const name of printParamNames) out[name] = printParams[name] || ''
    return out
  }

  async function runPreview() {
    previewing = true
    previewError = ''
    error = ''
    notice = ''
    try {
      const body = { query: form.query, limit: form.queryLimit, params: currentParams() }
      preview = selectedId && !form.password
        ? await api.previewSavedConnector(selectedId, body)
        : await api.previewConnector({ ...requestBody(), ...body })
      autoMap(preview.columns.map((c) => c.name))
      printForm.limit = Math.min(preview.rowCount, printForm.limit || preview.rowCount)
      if (!printForm.name) printForm.name = `${form.name} ${new Date().toLocaleDateString()}`
    } catch (err) {
      preview = null
      previewError = message(err)
    } finally {
      previewing = false
    }
  }

  async function testInWizard() {
    wizardTesting = true
    wizardError = ''
    try {
      if (isStaticKind(form.kind) && staticTables.length && !(await prepareStaticSnapshot())) return
      const useSaved = selectedId && !form.password && !isStaticKind(form.kind)
      const result = useSaved
        ? await api.testSavedConnector(selectedId)
        : await api.testConnector(wizardRequestBody())
      notice = `Connection OK in ${result.elapsedMs} ms.`
    } catch (err) {
      wizardError = message(err)
    } finally {
      wizardTesting = false
    }
  }

  async function previewInWizard() {
    wizardPreviewing = true
    wizardPreviewError = ''
    wizardError = ''
    try {
      if (isStaticKind(form.kind) && staticTables.length && !(await prepareStaticSnapshot())) {
        wizardPreview = null
        return
      }
      const body = { query: form.query, limit: form.queryLimit, params: currentParams() }
      const useSaved = selectedId && !form.password && !isStaticKind(form.kind)
      wizardPreview = useSaved
        ? await api.previewSavedConnector(selectedId, body)
        : await api.previewConnector({ ...wizardRequestBody(), ...body })
      autoMap(wizardPreview.columns.map((c) => c.name))
      printForm.limit = Math.min(wizardPreview.rowCount, printForm.limit || wizardPreview.rowCount)
      if (!printForm.name) printForm.name = `${form.name} ${new Date().toLocaleDateString()}`
    } catch (err) {
      wizardPreview = null
      wizardPreviewError = message(err)
    } finally {
      wizardPreviewing = false
    }
  }

  async function saveWizard() {
    if (!form.name.trim()) {
      wizardError = 'Connector name is required.'
      return
    }
    if (!parseHeaders()) {
      wizardError = 'Headers must be a valid JSON object.'
      return
    }
    wizardSaving = true
    wizardError = ''
    try {
      if (isFileKind(form.kind) && !form.path) {
        wizardError = 'Upload a source file first.'
        return
      }
      if (isStaticKind(form.kind) && staticTables.length && !(await prepareStaticSnapshot())) return
      const saved = selectedId
        ? await api.updateConnector(selectedId, wizardRequestBody())
        : await api.createConnector(wizardRequestBody())
      selectedId = saved.id
      wizardReturnId = saved.id
      form.password = ''
      resetStaticState()
      wizardOpen = false
      wizardStep = 'type'
      await loadConnectors()
      notice = `Connector “${saved.name}” saved.`
    } catch (err) {
      wizardError = message(err)
    } finally {
      wizardSaving = false
    }
  }

  async function deleteConnector() {
    if (!selectedId) return
    if (!window.confirm(`Delete connector “${form.name}”?`)) return
    deleting = true
    error = ''
    try {
      await api.deleteConnector(selectedId)
      selectedId = ''
      form = emptyForm()
      preview = null
      previewError = ''
      await loadConnectors(true)
    } catch (err) {
      error = message(err)
    } finally {
      deleting = false
    }
  }

  async function printFromConnector() {
    if (!selectedId || !preview || !printForm.templateId || !printForm.printerId) return
    printing = true
    error = ''
    notice = ''
    try {
      // Persist the latest mapping/query before the server builds the batch.
      const saved = await api.updateConnector(selectedId, requestBody())
      form.password = ''
      selectedId = saved.id
      const batch = await api.printConnector(selectedId, {
        templateId: printForm.templateId, printerId: printForm.printerId,
        copies: printForm.copies, limit: printForm.limit, name: printForm.name,
        query: form.query, params: currentParams(),
      })
      notice = `Batch “${batch.name}” queued with ${batch.total} labels.`
    } catch (err) {
      error = message(err)
    } finally {
      printing = false
    }
  }

  function cell(value: unknown) {
    if (value === null || value === undefined) return ''
    return String(value)
  }

  onMount(load)
</script>

<PageHeader title="Connectors" subtitle="Read-only data sources for label batches: databases, files (including Access, worksheets and joins), HTTP/REST APIs and sidecar packs.">
  <svelte:fragment slot="actions">
    {#if canManage}<Button onclick={newConnector}>New connector</Button>{/if}
  </svelte:fragment>
</PageHeader>


{#if loading}
  <div class="empty">Loading connectors…</div>
{:else}
  <div class="connector-layout">
    <aside class="panel connector-list">
      <div class="filter-title">Saved connectors</div>
      {#if connectors.length === 0}
        <p class="small muted" style="padding:8px">No connectors yet.</p>
      {:else}
        {#each connectors as item}
          <button class="filter-item" class:active={selectedId === item.id} onclick={() => selectConnector(item)}>
            <span>
              <strong>{item.name}</strong>
              <span class="small muted" style="display:block">
                {kindLabel(item.kind)} · {item.status} · health {item.healthStatus || 'unknown'}{item.schemaDrift ? ' · schema drift' : ''}
              </span>
            </span>
          </button>
        {/each}
      {/if}
    </aside>

    <section class="stack">
      {#if !selectedConnector}
        <div class="empty">
          <h3>No connector selected</h3>
          <p class="small">Choose a saved connector on the left, or create a new one.</p>
          {#if canManage}<Button onclick={newConnector}>New connector</Button>{/if}
        </div>
      {:else}
        <div class="panel panel-pad connector-summary">
          <div class="spread" style="align-items:flex-start">
            <div>
              <div class="row" style="margin-bottom:6px">
                <span class="badge {selectedConnector.status}">{selectedConnector.status}</span>
                <span class="badge {selectedConnector.healthStatus}">health: {selectedConnector.healthStatus || 'unknown'}</span>
                {#if selectedConnector.schemaDrift}<span class="badge archived">schema drift</span>{/if}
              </div>
              <h2 style="margin:0">{selectedConnector.name}</h2>
              <p class="small muted" style="margin:4px 0 0">{kindLabel(selectedConnector.kind)} · {kindCategory(selectedConnector.kind)}</p>
            </div>
            <div class="row">
              <button class="btn primary" onclick={() => openEditWizard(selectedConnector)}>Edit connector</button>
              {#if canTest}
                <button class="btn" onclick={testConnection} disabled={testing}>{testing ? 'Testing…' : 'Test'}</button>
                <button class="btn" onclick={checkHealth} disabled={healthChecking}>{healthChecking ? 'Checking…' : 'Check health'}</button>
              {/if}
              {#if canManage}
                <button class="btn danger" onclick={deleteConnector} disabled={deleting}>{deleting ? 'Deleting…' : 'Delete'}</button>
              {/if}
            </div>
          </div>

          <div class="connector-summary-grid">
            <div><span class="muted small">Source</span><strong class="mono">{connectorSource(selectedConnector)}</strong></div>
            <div><span class="muted small">{isFileKind(selectedConnector.kind) ? 'Query / table selection' : 'Query / JSON path'}</span><strong class="mono">{isFileKind(selectedConnector.kind) ? tableSelectionText(selectedConnector) : (selectedConnector.query || '—')}</strong></div>
            <div><span class="muted small">Preview limit</span><strong>{selectedConnector.queryLimit}</strong></div>
            <div><span class="muted small">Timeout</span><strong>{selectedConnector.timeoutSeconds}s</strong></div>
            <div><span class="muted small">Last test</span><strong>{formatDate(selectedConnector.lastTestAt)}</strong></div>
            <div><span class="muted small">Last health</span><strong>{formatDate(selectedConnector.lastHealthAt)}</strong></div>
          </div>
          {#if selectedConnector.healthError || selectedConnector.lastTestError}
            <div class="error-box" style="margin-top:10px">{selectedConnector.healthError || selectedConnector.lastTestError}</div>
          {/if}

          <div class="row" style="margin-top:12px">
            {#if canPreview}
              <button class="btn" onclick={runPreview} disabled={previewing}>{previewing ? 'Previewing…' : 'Preview data'}</button>
            {/if}
          </div>
        </div>

        {#if previewError}<div class="error-box">{previewError}</div>{/if}
        {#if preview}
          <div class="panel connector-preview">
            <div class="spread" style="padding:12px 14px;border-bottom:1px solid var(--line)">
              <div>
                <strong>Preview</strong>
                <span class="small muted"> · {preview.rowCount} rows · {preview.elapsedMs} ms{preview.truncated ? ' · truncated' : ''}</span>
              </div>
              <span class="small muted mono">{preview.fingerprint.slice(0, 12)}</span>
            </div>
            {#if preview.schemaDrift}
              <div class="warning-box" style="margin:10px 14px">
                Schema changed since the accepted fingerprint.
                {#if selectedId}
                  <button class="btn" style="margin-left:8px" onclick={acceptSchema}>Accept schema</button>
                {/if}
              </div>
            {/if}
            <div class="table-wrap">
              <table class="data-table">
                <thead>
                  <tr>{#each preview.columns as column}<th>{column.name}<div class="small muted">{column.type}</div></th>{/each}</tr>
                </thead>
                <tbody>
                  {#each pagedPreviewRows as row}
                    <tr>{#each preview.columns as column}<td>{cell(row[column.name])}</td>{/each}</tr>
                  {/each}
                </tbody>
              </table>
            </div>
            <TablePager bind:page={previewPage} total={preview.rows.length} pageSize={previewPageSize} />
            {#if placeholders.length > 0}
              <div class="mapping-editor">
                <div class="spread" style="margin-bottom:10px">
                  <strong>Field mapping</strong>
                  <span class="small muted">Template token → dataset column</span>
                </div>
                <div class="mapping-grid">
                  {#each placeholders as token}
                    <div class="mapping-card" class:unmapped={!form.fieldMap[token]}>
                      <div class="spread">
                        <span class="mono mapping-token">{'{'}{'{'}{token}{'}'}{'}'}</span>
                        {#if !form.fieldMap[token]}<span class="badge archived">unmapped</span>{/if}
                      </div>
                      <select class="select" value={form.fieldMap[token] || ''} onchange={(e) => setMapping(token, e.currentTarget.value)}>
                        <option value="">— unmapped —</option>
                        {#each preview.columns as column}<option value={column.name}>{column.name}</option>{/each}
                      </select>
                    </div>
                  {/each}
                </div>
              </div>
            {:else}
              <div class="mapping-note">
                <span>Columns become template tokens:</span>
                {#each preview.columns as column}
                  <span class="tag mono">{'{'}{'{'}{column.name}{'}'}{'}'}</span>
                {/each}
              </div>
            {/if}
          </div>

          {#if canPrint}
            <div class="panel panel-pad">
              <h3 style="margin-top:0">Print batch from this query</h3>
              <div class="connector-print-grid">
                <label class="field"><span>Template (published)</span>
                  <select class="select" bind:value={printForm.templateId} onchange={loadPlaceholders}>
                    {#each templates as tpl}<option value={tpl.id}>{tpl.name} · v{tpl.latestVersion}</option>{/each}
                  </select>
                </label>
                <label class="field"><span>Printer</span>
                  <select class="select" bind:value={printForm.printerId}>
                    {#each printers as printer}<option value={printer.id}>{printer.name}</option>{/each}
                  </select>
                </label>
                <label class="field"><span>Copies</span><input class="input" type="number" min="1" max="99" bind:value={printForm.copies} /></label>
                <label class="field"><span>Rows</span><input class="input" type="number" min="1" max="5000" bind:value={printForm.limit} /></label>
              </div>
              {#if printParamNames.length > 0}
                <div class="filter-grid">
                  {#each printParamNames as name}
                    <label class="field"><span class="mono">:{name}</span><input class="input" bind:value={printParams[name]} placeholder="Filter value" /></label>
                  {/each}
                </div>
                <p class="small muted" style="margin:8px 0 0">Named SQL parameters are bound by the server. A blank value is sent as an empty string.</p>
              {/if}
              <div class="row" style="margin-top:10px">
                <input class="input grow" bind:value={printForm.name} placeholder="Batch name" />
                <button class="btn primary" onclick={printFromConnector} disabled={printing || !selectedId || !printForm.templateId || !printForm.printerId}>
                  {printing ? 'Queueing…' : 'Queue batch'}
                </button>
              </div>
              {#if !selectedId}<p class="small muted">Save the connector before printing.</p>{/if}
            </div>
          {/if}
        {/if}
      {/if}
    </section>
  </div>
{/if}

{#if wizardOpen}
  <div class="modal-backdrop" use:dismissable={() => (wizardOpen = false)}>
    <div class="modal connector-wizard" role="dialog" tabindex="-1" aria-modal="true" aria-label="Connector wizard">
      <header class="modal-head">
        <div>
          <h2>{wizardEditing ? 'Edit connector' : 'New connector'}</h2>
          <p class="small muted" style="margin:4px 0 0">
            {wizardStep === 'type' ? 'Choose the data source type.' : wizardStep === 'config' ? 'Configure the source and query.' : 'Test and preview the data before saving.'}
          </p>
        </div>
        <button type="button" class="icon-btn" title="Discard wizard" onclick={discardWizard}>×</button>
      </header>
      <div class="wizard-steps">
        <span class:active={wizardStep === 'type'} class:done={wizardStep !== 'type'}>1 · Type</span>
        <span class:active={wizardStep === 'config'} class:done={wizardStep === 'preview'}>2 · Configure</span>
        <span class:active={wizardStep === 'preview'}>3 · Preview & save</span>
      </div>
      <div class="modal-body">
        {#if wizardError}<div class="error-box">{wizardError}</div>{/if}

        {#if wizardStep === 'type'}
          <div class="wizard-type-section">
            <h3>Database</h3>
            <div class="wizard-type-grid">
              <button type="button" class="wizard-type" onclick={() => chooseKind('postgres')}>
                <Icon name="connectors" size={18} />
                <span><strong>PostgreSQL</strong><span class="small muted">Read-only SQL, optionally with TLS</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('mysql')}>
                <Icon name="connectors" size={18} />
                <span><strong>MySQL / MariaDB</strong><span class="small muted">Read-only SQL connection</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('sqlserver')}>
                <Icon name="connectors" size={18} />
                <span><strong>SQL Server</strong><span class="small muted">Read-only SQL connection</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('sqlite')}>
                <Icon name="templates" size={18} />
                <span><strong>SQLite file</strong><span class="small muted">Local read-only database file</span></span>
              </button>
            </div>
          </div>
          <div class="wizard-type-section">
            <h3>Static files</h3>
            <div class="wizard-type-grid">
              <button type="button" class="wizard-type" onclick={() => chooseKind('csv')}>
                <Icon name="download" size={18} />
                <span><strong>CSV file</strong><span class="small muted">Comma or custom delimiter</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('json')}>
                <Icon name="download" size={18} />
                <span><strong>JSON file</strong><span class="small muted">Array or JSON path to rows</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('xlsx')}>
                <Icon name="download" size={18} />
                <span><strong>Excel workbook</strong><span class="small muted">Worksheet selection and table joins</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('access')}>
                <Icon name="connectors" size={18} />
                <span><strong>Microsoft Access</strong><span class="small muted">.mdb / .accdb tables, password-protected files</span></span>
              </button>
            </div>
          </div>
          <div class="wizard-type-section">
            <h3>Services</h3>
            <div class="wizard-type-grid">
              <button type="button" class="wizard-type" onclick={() => chooseKind('http')}>
                <Icon name="connectors" size={18} />
                <span><strong>HTTP / REST API</strong><span class="small muted">GET/POST, auth, headers, JSON path</span></span>
              </button>
              <button type="button" class="wizard-type" onclick={() => chooseKind('sidecar')}>
                <Icon name="audit" size={18} />
                <span><strong>Sidecar pack</strong><span class="small muted">HTTP contract for native/vendor connectors</span></span>
              </button>
            </div>
          </div>
        {:else if wizardStep === 'config'}
          <div class="grid-2">
            <label class="field"><span>Name</span><input class="input" bind:value={form.name} required placeholder={namePlaceholder(form.kind)} /></label>
            <label class="field"><span>Status</span>
              <select class="select" bind:value={form.status}>
                <option value="draft">Draft</option>
                <option value="active">Active</option>
                <option value="disabled">Disabled</option>
              </select>
            </label>
          </div>
          <div class="wizard-kind-line"><span class="badge">{kindCategory(form.kind)}</span><strong>{kindLabel(form.kind)}</strong></div>

          {#if isDatabaseKind(form.kind)}
            {#if form.kind === 'sqlite'}
              <div class="field">
                <span>SQLite file</span>
                <div class="row">
                  <input class="input mono" bind:value={form.path} placeholder={sourcePathPlaceholder(form.kind)} />
                  <button class="btn" type="button" onclick={() => fileInput?.click()} disabled={uploadingFile}>{uploadingFile ? 'Uploading…' : 'Upload file'}</button>
                </div>
                {#if form.options.fileName}<p class="small muted">Uploaded: {String(form.options.fileName)}</p>{/if}
              </div>
            {:else}
              <div class="connector-conn-grid">
                <label class="field"><span>Host</span><input class="input mono" bind:value={form.host} placeholder={hostPlaceholder(form.kind)} /></label>
                <label class="field"><span>Port</span><input class="input" type="number" bind:value={form.port} /></label>
                <label class="field"><span>Database</span><input class="input" bind:value={form.database} placeholder={databasePlaceholder(form.kind)} /></label>
                <label class="field"><span>Username</span><input class="input" bind:value={form.username} placeholder="sld_readonly" /></label>
                <label class="field"><span>Password</span><input class="input" type="password" bind:value={form.password} placeholder={selectedId ? 'leave blank to keep saved secret' : ''} /></label>
                <label class="field"><span>TLS / SSL mode</span>
                  <select class="select" bind:value={form.sslMode}>
                    <option value="disable">Disable</option>
                    <option value="prefer">Prefer</option>
                    <option value="require">Require (no verify)</option>
                    <option value="verify-full">Verify full</option>
                  </select>
                </label>
                {#if form.sslMode === 'verify-full'}
                  <label class="field"><span>CA certificate path</span>
                    <input class="input mono" value={String(form.options.sslRootCert || '')} oninput={(e) => (form.options.sslRootCert = e.currentTarget.value)} placeholder="/etc/sld/ca.pem" />
                  </label>
                {/if}
              </div>
            {/if}
            <label class="field">
              <span>Read-only query</span>
              <textarea class="textarea mono" rows="6" bind:value={form.query} placeholder={queryPlaceholder(form.kind)}></textarea>
            </label>
            <div class="spread" style="margin:-6px 0 10px">
              <span class="small muted">Only SELECT/WITH queries are accepted. Use Browse schema to generate a safe SELECT.</span>
              <button class="btn" type="button" onclick={browseSchema} disabled={browsing}>{browsing ? 'Browsing…' : 'Browse schema'}</button>
            </div>
            {#if browseOpen}
              <div class="panel browse-panel" style="margin-bottom:12px">
                <div class="spread" style="margin-bottom:8px">
                  <input class="input" placeholder="Filter tables…" bind:value={browseSearch} />
                  <button class="icon-btn" type="button" onclick={() => (browseOpen = false)}>×</button>
                </div>
                {#if browseError}<div class="error-box" style="margin-bottom:8px">{browseError}</div>{/if}
                {#each tables.filter((t) => `${t.schema}.${t.name}`.toLowerCase().includes(browseSearch.toLowerCase())).slice(0, 80) as table}
                  <button class="browse-row" type="button" onclick={() => useTable(table)}>
                    <span>
                      <strong>{table.schema}.{table.name}</strong>
                      <span class="small muted" style="display:block">{table.type} · {table.columns.length} columns</span>
                    </span>
                    <span class="small muted mono">{table.columns.slice(0, 6).map((c) => c.name).join(', ')}</span>
                  </button>
                {/each}
              </div>
            {/if}
            <div class="grid-2">
              <label class="field"><span>Preview limit</span><input class="input" type="number" min="1" max="500" bind:value={form.queryLimit} /></label>
              <label class="field"><span>Timeout (seconds)</span><input class="input" type="number" min="1" max="60" bind:value={form.timeoutSeconds} /></label>
            </div>
          {:else if isFileKind(form.kind)}
            <div class="field">
              <span>Source file · {kindLabel(form.kind)}</span>
              <div class="row">
                <input class="input mono" bind:value={form.path} placeholder={sourcePathPlaceholder(form.kind)} />
                <button class="btn" type="button" onclick={() => fileInput?.click()} disabled={uploadingFile}>{uploadingFile ? 'Uploading…' : 'Upload file'}</button>
                {#if staticSourceFile || staticSourcePath}
                  <button class="btn" type="button" onclick={reparseStaticSource} disabled={staticLoading}>Read tables</button>
                {/if}
              </div>
              {#if form.options.fileName}<p class="small muted">Uploaded: {String(form.options.fileName)}</p>{/if}
            </div>
            {#if form.kind === 'access'}
              <div class="grid-2">
                <label class="field"><span>Access database password (optional)</span>
                  <input class="input" type="password" bind:value={staticPassword} placeholder="Only used in this browser to read tables" />
                </label>
                <p class="small muted" style="align-self:end;margin:0 0 9px">The selected table or join is stored as a normalized snapshot so previews, schedules and print jobs need no Access driver on the server.</p>
              </div>
            {:else if form.kind === 'csv'}
              <div class="grid-2">
                <label class="field"><span>Delimiter</span><input class="input" value={optString('delimiter', ',')} onchange={(e) => onStaticOptionChange('delimiter', e.currentTarget.value)} /></label>
                <label class="checkbox" style="margin-top:22px"><input type="checkbox" checked={optBool('hasHeader', true)} onchange={(e) => onStaticOptionChange('hasHeader', e.currentTarget.checked)} /> First row is header</label>
              </div>
            {:else if form.kind === 'json'}
              <label class="field"><span>JSON path to rows (optional)</span>
                <input class="input mono" value={optString('jsonPath')} placeholder="data.items" onchange={(e) => onStaticOptionChange('jsonPath', e.currentTarget.value)} />
              </label>
            {/if}
            {#if staticLoading}
              <p class="small muted">Reading source tables…</p>
            {/if}
            {#if staticError}
              <div class="error-box">{staticError}</div>
            {/if}
            {#if staticTables.length > 0}
              <div class="static-source-summary">
                <strong>{staticSourceLabel()}</strong>
                <span class="small muted">{staticTables.length} table{staticTables.length === 1 ? '' : 's'} · {staticSelectionLabel()} · {staticRowCount()} row{staticRowCount() === 1 ? '' : 's'}</span>
              </div>
              {#if staticTables.length > 1}
                <label class="field"><span>{form.kind === 'xlsx' ? 'Worksheet / table' : form.kind === 'access' ? 'Access table' : 'Table'}</span>
                  <select class="select" value={staticSelection} onchange={(e) => selectStaticSelection(e.currentTarget.value)}>
                    {#each staticTables as table, index (table.name)}
                      <option value={String(index)}>{table.name} ({table.rows.length})</option>
                    {/each}
                    <option value="all">All tables ({staticTables.reduce((sum, table) => sum + table.rows.length, 0)})</option>
                    <option value="join">Join tables…</option>
                  </select>
                </label>
                {#if staticSelection === 'join'}
                  <div class="static-join-panel">
                    <label class="field"><span>Base table</span>
                      <select class="select" value={staticJoinDraft.baseTable} onchange={(e) => setStaticJoinBase(e.currentTarget.value)}>
                        {#each staticTables as table (table.name)}
                          <option value={table.name}>{table.name} ({table.rows.length})</option>
                        {/each}
                      </select>
                    </label>
                    {#each staticJoinDraft.joins as join, index (`join-${index}-${staticJoinDraft.baseTable}-${join.table}`)}
                      <div class="static-join-row">
                        <label class="field"><span>Join table</span>
                          <select class="select" value={join.table} onchange={(e) => updateStaticJoinRow(index, { table: e.currentTarget.value })}>
                            {#each staticTables as table (table.name)}
                              {#if table.name !== staticJoinDraft.baseTable && (table.name === join.table || !staticJoinDraft.joins.some((other, otherIndex) => otherIndex !== index && other.table === table.name))}
                                <option value={table.name}>{table.name}</option>
                              {/if}
                            {/each}
                          </select>
                        </label>
                        <label class="field"><span>Base column</span>
                          <select class="select" value={join.leftColumn} onchange={(e) => updateStaticJoinRow(index, { leftColumn: e.currentTarget.value })}>
                            <option value="">Choose…</option>
                            {#each staticTableColumnsFor(staticJoinDraft.baseTable) as column}<option value={column}>{column}</option>{/each}
                          </select>
                        </label>
                        <span class="static-join-equals">=</span>
                        <label class="field"><span>Joined column</span>
                          <select class="select" value={join.rightColumn} onchange={(e) => updateStaticJoinRow(index, { rightColumn: e.currentTarget.value })}>
                            <option value="">Choose…</option>
                            {#each staticTableColumnsFor(join.table) as column}<option value={column}>{column}</option>{/each}
                          </select>
                        </label>
                        <button class="mini-action" type="button" title="Remove join" onclick={() => removeStaticJoinRow(index)}>×</button>
                      </div>
                    {/each}
                    <div class="row" style="flex-wrap:wrap;align-items:center">
                      <button class="btn small" type="button" onclick={addStaticJoinRow} disabled={staticJoinDraft.joins.length + 1 >= staticTables.length}>+ Add join</button>
                      <button class="btn small" type="button" onclick={useSingleStaticTable}>Use single table</button>
                      <span class="small muted">Left join keeps every base row; duplicate column names get the joined table prefix.</span>
                    </div>
                    {#if staticJoinValidationMessage()}
                      <div class="error-box">{staticJoinValidationMessage()}</div>
                    {/if}
                  </div>
                {/if}
              {/if}
            {:else if !staticLoading && !staticError}
              <p class="small muted">Upload a {kindLabel(form.kind)} file to choose tables/worksheets or join tables. Legacy server paths can still be saved unchanged.</p>
            {/if}
            <div class="grid-2">
              <label class="field"><span>Preview limit</span><input class="input" type="number" min="1" max="500" bind:value={form.queryLimit} /></label>
              <label class="field"><span>Timeout (seconds)</span><input class="input" type="number" min="1" max="60" bind:value={form.timeoutSeconds} /></label>
            </div>
          {:else if form.kind === 'http'}
            <div class="connector-conn-grid">
              <label class="field"><span>Base URL</span><input class="input mono" bind:value={form.host} placeholder={hostPlaceholder(form.kind)} /></label>
              <label class="field"><span>Endpoint path</span><input class="input mono" bind:value={form.path} placeholder="/api/v1/items" /></label>
              <label class="field"><span>Method</span>
                <select class="select" value={optString('method', 'GET')} onchange={(e) => setOption('method', e.currentTarget.value)}>
                  <option value="GET">GET</option>
                  <option value="POST">POST</option>
                </select>
              </label>
              <label class="field"><span>Authentication</span>
                <select class="select" value={optString('auth', 'none')} onchange={(e) => setOption('auth', e.currentTarget.value)}>
                  <option value="none">None</option>
                  <option value="bearer">Bearer token</option>
                  <option value="basic">Basic auth</option>
                  <option value="apikey">API key header</option>
                </select>
              </label>
              {#if optString('auth', 'none') === 'basic'}
                <label class="field"><span>Username</span><input class="input" bind:value={form.username} /></label>
              {/if}
              {#if optString('auth', 'none') !== 'none'}
                <label class="field"><span>{optString('auth', 'none') === 'basic' ? 'Password' : 'Token / key'}</span><input class="input" type="password" bind:value={form.password} placeholder={selectedId ? 'leave blank to keep saved secret' : ''} /></label>
              {/if}
              {#if optString('auth', 'none') === 'apikey'}
                <label class="field"><span>API key header</span><input class="input" value={optString('apiKeyHeader', 'X-API-Key')} oninput={(e) => setOption('apiKeyHeader', e.currentTarget.value)} /></label>
              {/if}
            </div>
            <label class="field"><span>Headers (JSON object)</span><textarea class="textarea mono" rows="3" bind:value={headersText} placeholder={'{\n  "Accept": "application/json"\n}'}></textarea></label>
            <label class="field"><span>JSON path to rows (optional)</span><input class="input mono" bind:value={form.query} placeholder="data.items" /></label>
            {#if optString('method', 'GET') !== 'GET'}
              <label class="field"><span>Request body (JSON)</span><textarea class="textarea mono" rows="3" value={optString('body')} oninput={(e) => setOption('body', e.currentTarget.value)}></textarea></label>
            {/if}
            <div class="grid-2">
              <label class="field"><span>Preview limit</span><input class="input" type="number" min="1" max="500" bind:value={form.queryLimit} /></label>
              <label class="field"><span>Timeout (seconds)</span><input class="input" type="number" min="1" max="60" bind:value={form.timeoutSeconds} /></label>
            </div>
          {:else if form.kind === 'sidecar'}
            <div class="connector-conn-grid">
              <label class="field"><span>Sidecar base URL</span><input class="input mono" bind:value={form.host} placeholder={hostPlaceholder(form.kind)} /></label>
              <label class="field"><span>Pack name</span><input class="input" value={optString('pack')} oninput={(e) => setOption('pack', e.currentTarget.value)} placeholder="erp-pack" /></label>
              <label class="field"><span>Health path</span><input class="input mono" value={optString('healthPath', '/health')} oninput={(e) => setOption('healthPath', e.currentTarget.value)} /></label>
              <label class="field"><span>Preview path</span><input class="input mono" value={optString('previewPath', '/preview')} oninput={(e) => setOption('previewPath', e.currentTarget.value)} /></label>
              <label class="field"><span>Authentication</span>
                <select class="select" value={optString('auth', 'bearer')} onchange={(e) => setOption('auth', e.currentTarget.value)}>
                  <option value="none">None</option>
                  <option value="bearer">Bearer token</option>
                  <option value="basic">Basic auth</option>
                  <option value="apikey">API key header</option>
                </select>
              </label>
              {#if optString('auth', 'bearer') === 'basic'}
                <label class="field"><span>Username</span><input class="input" bind:value={form.username} /></label>
              {/if}
              {#if optString('auth', 'bearer') !== 'none'}
                <label class="field"><span>{optString('auth', 'bearer') === 'basic' ? 'Password' : 'Token / key'}</span><input class="input" type="password" bind:value={form.password} placeholder={selectedId ? 'leave blank to keep saved secret' : ''} /></label>
              {/if}
              {#if optString('auth', 'bearer') === 'apikey'}
                <label class="field"><span>API key header</span><input class="input" value={optString('apiKeyHeader', 'X-API-Key')} oninput={(e) => setOption('apiKeyHeader', e.currentTarget.value)} /></label>
              {/if}
            </div>
            <label class="field"><span>Headers (JSON object)</span><textarea class="textarea mono" rows="3" bind:value={headersText} placeholder={'{\n  "Accept": "application/json"\n}'}></textarea></label>
            <div class="grid-2">
              <label class="field"><span>CA certificate path (HTTPS)</span><input class="input mono" value={optString('caCert')} oninput={(e) => setOption('caCert', e.currentTarget.value)} placeholder="/etc/sld/sidecar-ca.pem" /></label>
              <label class="field"><span>Client certificate path (mTLS)</span><input class="input mono" value={optString('clientCert')} oninput={(e) => setOption('clientCert', e.currentTarget.value)} placeholder="/etc/sld/sidecar-client.crt" /></label>
            </div>
            <label class="field"><span>Client key path (mTLS)</span><input class="input mono" value={optString('clientKey')} oninput={(e) => setOption('clientKey', e.currentTarget.value)} placeholder="/etc/sld/sidecar-client.key" /></label>
            <p class="small muted" style="margin:-2px 0 10px">Paths are read by the SLD server. Use HTTPS + client certificates for production sidecars.</p>
            <label class="field"><span>Query / JSON path (optional)</span><input class="input mono" bind:value={form.query} placeholder="rows" /></label>
            <div class="grid-2">
              <label class="field"><span>Preview limit</span><input class="input" type="number" min="1" max="500" bind:value={form.queryLimit} /></label>
              <label class="field"><span>Timeout (seconds)</span><input class="input" type="number" min="1" max="60" bind:value={form.timeoutSeconds} /></label>
            </div>
          {/if}
          <input bind:this={fileInput} type="file" accept=".csv,.tsv,.json,.xlsx,.xls,.mdb,.accdb,.db,.sqlite,.sqlite3" hidden onchange={uploadConnectorSource} />
        {:else}
          <div class="row" style="margin-bottom:10px">
            {#if canTest}
              <button class="btn" type="button" onclick={testInWizard} disabled={wizardTesting}>{wizardTesting ? 'Testing…' : 'Test connection'}</button>
            {/if}
            {#if canPreview}
              <button class="btn" type="button" onclick={previewInWizard} disabled={wizardPreviewing}>{wizardPreviewing ? 'Previewing…' : 'Refresh preview'}</button>
            {/if}
          </div>
          {#if wizardPreviewError}<div class="error-box">{wizardPreviewError}</div>{/if}
          {#if wizardPreview}
            <div class="panel connector-preview">
              <div class="spread" style="padding:10px 12px;border-bottom:1px solid var(--line)">
                <strong>{kindLabel(form.kind)} · {wizardPreview.rowCount} rows</strong>
                <span class="small muted">{wizardPreview.elapsedMs} ms{wizardPreview.truncated ? ' · truncated' : ''}</span>
              </div>
              <div class="table-wrap">
                <table class="data-table">
                  <thead><tr>{#each wizardPreview.columns as column}<th>{column.name}<div class="small muted">{column.type}</div></th>{/each}</tr></thead>
                  <tbody>
                    {#each pagedWizardRows as row}
                      <tr>{#each wizardPreview.columns as column}<td>{cell(row[column.name])}</td>{/each}</tr>
                    {/each}
                  </tbody>
                </table>
              </div>
              <TablePager bind:page={wizardPreviewPage} total={wizardPreview.rows.length} pageSize={previewPageSize} />
            </div>
            <div class="mapping-note">
              <span>Columns become template tokens:</span>
              {#each wizardPreview.columns as column}<span class="tag mono">{'{'}{'{'}{column.name}{'}'}{'}'}</span>{/each}
            </div>
          {:else if !wizardPreviewing}
            <div class="empty">Preview the source to verify rows and columns before saving.</div>
          {/if}
        {/if}
      </div>
      <footer class="modal-foot wizard-foot">
        <button class="btn danger" type="button" onclick={discardWizard}>Discard</button>
        <div class="row" style="margin-left:auto">
          {#if wizardStep !== 'type'}<button class="btn" type="button" onclick={wizardBack}>Back</button>{/if}
          {#if wizardStep === 'config'}
            {#if wizardEditing}
              <button class="btn" type="button" onclick={saveWizard} disabled={wizardSaving}>{wizardSaving ? 'Saving…' : 'Save connector'}</button>
            {/if}
            <button class="btn primary" type="button" onclick={wizardNext}>Preview data</button>
          {:else if wizardStep === 'preview'}
            <button class="btn primary" type="button" onclick={saveWizard} disabled={wizardSaving || !canManage}>{wizardSaving ? 'Saving…' : 'Save connector'}</button>
          {/if}
        </div>
      </footer>
    </div>
  </div>
{/if}

<style>
  .connector-layout { display: grid; grid-template-columns: 270px minmax(0, 1fr); gap: 12px; align-items: start; }
  .connector-list { padding: 10px; position: sticky; top: 12px; }
  .connector-conn-grid {
    display: grid; grid-template-columns: 2fr 100px 1.4fr 1.4fr 1.4fr 1.2fr; gap: 10px;
  }
  .connector-print-grid { display: grid; grid-template-columns: 2fr 2fr 100px 100px; gap: 10px; align-items: end; }
  .filter-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 10px; margin-top: 10px; padding-top: 10px; border-top: 1px dashed var(--line); }
  .connector-preview { overflow: hidden; }
  .connector-preview .data-table { width: 100%; border-collapse: collapse; font-size: 0.8125rem; table-layout: auto; }
  .connector-preview .data-table th {
    text-align: left; padding: 0.75rem 1rem; border-bottom: 1px solid #e0e0e0;
    background: #e0e0e0; color: #161616; font-size: 0.75rem; font-weight: 600;
    text-transform: none; letter-spacing: 0; white-space: nowrap;
  }
  .connector-preview .data-table td {
    text-align: left; padding: 0.75rem 1rem; border-bottom: 1px solid #e0e0e0;
    vertical-align: top; white-space: nowrap; max-width: 280px; overflow: hidden; text-overflow: ellipsis;
  }
  .connector-preview .data-table tr:last-child td { border-bottom: 0; }
  .connector-preview .data-table th .small { font-size: 9.5px; text-transform: none; letter-spacing: 0; }
  .connector-preview .table-wrap { overflow-x: auto; }
  .connector-preview .data-table { min-width: 600px; }
  .mapping-note { padding: 10px 14px; display: flex; gap: 6px; flex-wrap: wrap; align-items: center; font-size: 12px; }
  .mapping-editor { padding: 12px 14px; border-top: 1px solid var(--line); }
  .mapping-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: 10px; }
  .mapping-card { display: flex; flex-direction: column; gap: 6px; padding: 9px 10px; border: 1px solid #e0e0e0; border-radius: 0; background: #fff; min-width: 0; }
  .mapping-card.unmapped { border-color: #fda4af; background: #fff7f6; }
  .mapping-token { font-size: 11.5px; font-weight: 700; color: var(--brand); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .browse-panel { padding: 10px; max-height: 320px; overflow: auto; }
  .browse-row {
    width: 100%; text-align: left; display: flex; justify-content: space-between; gap: 12px;
    border: 1px solid transparent; border-bottom-color: var(--line); background: #fff;
    padding: 8px; cursor: pointer; border-radius: 6px;
  }
  .browse-row:hover { background: #f8fafc; border-color: var(--line); }
  .warning-box {
    background: #fffaeb; border: 1px solid #fedf89; color: var(--warn);
    border-radius: 8px; padding: 10px; font-size: 13px;
  }
  .danger-text { color: var(--danger); }
  .static-source-summary { display: flex; flex-direction: column; gap: 2px; padding: 8px 10px; border: 1px solid #dbe3ec; border-radius: 6px; background: #f7f9fc; font-size: 12px; }
  .static-join-panel { display: flex; flex-direction: column; gap: 8px; padding: 10px; border: 1px solid #dbe3ec; border-radius: 8px; background: #f7f9fc; }
  .static-join-row { display: grid; grid-template-columns: minmax(140px,1fr) minmax(130px,1fr) auto minmax(130px,1fr) auto; gap: 8px; align-items: end; }
  .static-join-equals { padding-bottom: 9px; color: #64748b; font-weight: 700; }
  @media (max-width: 1200px) {
    .connector-conn-grid { grid-template-columns: 1fr 1fr 1fr; }
  }
  @media (max-width: 950px) {
    .connector-layout { grid-template-columns: 1fr; }
    .connector-list { position: static; }
    .connector-print-grid { grid-template-columns: 1fr 1fr; }
  }
  @media (max-width: 650px) {
    .connector-conn-grid { grid-template-columns: 1fr; }
    .connector-print-grid { grid-template-columns: 1fr; }
  }
  .connector-wizard { width: min(920px, calc(100vw - 32px)); }
  .wizard-steps { display: flex; gap: 18px; padding: 9px 18px; border-bottom: 1px solid var(--line); background: #f8fafc; }
  .wizard-steps span { font-size: 11px; color: var(--muted); font-weight: 700; }
  .wizard-steps span.active { color: var(--brand); }
  .wizard-steps span.done { color: var(--ok); }
  .wizard-type-section { margin-bottom: 14px; }
  .wizard-type-section h3 { margin: 0 0 7px; font-size: 12px; color: #475467; }
  .wizard-type-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .wizard-type {
    display: flex; gap: 10px; align-items: flex-start; text-align: left; padding: 11px 12px;
    border: 1px solid var(--line); border-radius: 10px; background: #fff; cursor: pointer; color: inherit;
  }
  .wizard-type:hover { border-color: color-mix(in srgb, var(--brand) 40%, #fff); background: color-mix(in srgb, var(--brand) 6%, #fff); }
  .wizard-type span { display: flex; flex-direction: column; gap: 2px; }
  .wizard-kind-line { display: flex; gap: 8px; align-items: center; padding: 2px 0 4px; }
  .connector-summary-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin-top: 12px; }
  .connector-summary-grid div { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .connector-summary-grid strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; }
  .wizard-foot { align-items: center; }
  @media (max-width: 760px) {
    .wizard-type-grid, .connector-summary-grid, .static-join-row { grid-template-columns: 1fr; }
    .static-join-equals { padding-bottom: 0; }
  }
</style>
