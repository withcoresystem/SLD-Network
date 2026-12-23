<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import PrintProfilesPanel from './PrintProfilesPanel.svelte'
  import { Button, DataTable, PageHeader, Select, SelectItem, Tab, Tabs, Tag } from 'carbon-components-svelte'
  import { dismissable } from '../lib/dismissable'
  import TablePager from './TablePager.svelte'
  import { namedQueryParams } from '../lib/query-params'
  import type { Agent, AgentConfig, Connector, Printer, PrintBatch, PrintJob, PrintJobEvent, PrintProfile, PrintSchedule, TemplateFolder, TemplateSummary } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { permissions, currentUserId }: { permissions: string[]; currentUserId: string } = $props()
  const canSubmit = $derived(permissions.includes('print.submit'))
  const canCancel = $derived(permissions.includes('print.cancel'))
  const canManageJobs = $derived(permissions.includes('print.manage'))
  const canReprint = $derived(permissions.includes('print.reprint'))
  const canManagePrinters = $derived(permissions.includes('printer.manage'))
  const canManageSchedules = $derived(permissions.includes('print.manage'))
  const canReadConnectors = $derived(permissions.includes('connector.read'))
  const canReadSettings = $derived(permissions.includes('settings.read'))
  const canReadAgents = $derived(permissions.includes('agent.read'))
  const canManageAgents = $derived(permissions.includes('agent.manage'))
  const canRevokeAgents = $derived(permissions.includes('agent.revoke'))

  let tab = $state<'queue' | 'printers' | 'profiles' | 'schedules' | 'batches' | 'agents'>('queue')
  const printTabs = [
    { id: 'queue', label: 'Queue' },
    { id: 'printers', label: 'Printers' },
    { id: 'profiles', label: 'Profiles' },
    { id: 'schedules', label: 'Schedules' },
    { id: 'batches', label: 'Batches' },
    { id: 'agents', label: 'Agents' },
  ] as const
  const visiblePrintTabs = $derived(printTabs.filter((item) => item.id !== 'agents' || canReadAgents))
  const printTabIndex = $derived(Math.max(0, visiblePrintTabs.findIndex((item) => item.id === tab)))
  function onPrintTabChange(event: CustomEvent<number>) {
    const next = visiblePrintTabs[event.detail]
    if (!next) return
    if (next.id === 'batches') openBatchTab()
    else tab = next.id
  }
  let jobs = $state<PrintJob[]>([])
  let jobPage = $state(1)
  let batchPage = $state(1)
  let schedulePage = $state(1)
  let agentPage = $state(1)
  const tablePageSize = 50
  const jobHeaders = [
    { key: 'status' as const, value: 'Status', sort: false as const },
    { key: 'template' as const, value: 'Template', sort: false as const },
    { key: 'printer' as const, value: 'Printer', sort: false as const },
    { key: 'copies' as const, value: 'Copies' },
    { key: 'created' as const, value: 'Created' },
    { key: 'bytes' as const, value: 'Bytes' },
    { key: 'actions' as const, value: '', sort: false as const },
  ]
  const allJobRows = $derived(jobs.map((job) => ({
    id: job.id,
    status: job.status,
    template: job.templateName || job.templateId,
    templateMeta: `v${job.templateVersion} · ${job.source === 'schedule' ? 'scheduled' : 'manual'} · ${job.id}`,
    printer: job.printerName || job.printerId,
    printerAddress: job.printerAddress || '',
    agent: jobAgent(job) || '',
    copies: job.copies,
    created: formatDate(job.createdAt),
    bytes: job.bytes || '—',
    error: job.error || '',
    canCancel: canCancelJob(job),
    raw: job,
  })))
  const jobRows = $derived(allJobRows.slice((jobPage - 1) * tablePageSize, jobPage * tablePageSize))
  function jobStatusType(value: string) {
    if (value === 'sent' || value === 'completed') return 'green'
    if (value === 'failed' || value === 'uncertain') return 'red'
    if (value === 'sending' || value === 'queued') return 'blue'
    return 'gray'
  }
  let loading = $state(true)
  let error = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Print error', error) })
  $effect(() => { if (notice) pushToast('success', 'Print', notice) })

  let printers = $state<Printer[]>([])
  let folders = $state<TemplateFolder[]>([])
  let schedules = $state<PrintSchedule[]>([])
  let batches = $state<PrintBatch[]>([])
  let agents = $state<Agent[]>([])
  const pagedBatches = $derived(batches.slice((batchPage - 1) * tablePageSize, batchPage * tablePageSize))
  const pagedSchedules = $derived(schedules.slice((schedulePage - 1) * tablePageSize, schedulePage * tablePageSize))
  const pagedAgents = $derived(agents.slice((agentPage - 1) * tablePageSize, agentPage * tablePageSize))
  let templates = $state<TemplateSummary[]>([])
  let connectors = $state<Connector[]>([])
  let profiles = $state<PrintProfile[]>([])
  let statusFilter = $state('')

  let templateId = $state('')
  let printerId = $state('')
  let copies = $state(1)
  let submitting = $state(false)

  let editorOpen = $state(false)
  let editing = $state<Printer | null>(null)
  let savingPrinter = $state(false)
  let printerError = $state('')
  let protocolConfigText = $state('{}')
  let sidecarPrintEnabled = $state(false)
  let printerClass = $state('label')
  let paperPreset = $state('A4')
  let paperWidthMm = $state(210)
  let paperHeightMm = $state(297)
  let paperOrientation = $state('auto')
  let marginTop = $state(10)
  let marginRight = $state(10)
  let marginBottom = $state(10)
  let marginLeft = $state(10)
  let posPaperWidth = $state(80)
  let posCut = $state(true)
  let showCustomPrinterDpi = $state(false)
  let form = $state({
    name: '', siteId: '', protocol: 'zpl', mode: 'native', address: '192.168.1.50:9100',
    dpi: 203, darkness: 15, speed: 4, gapMm: 2, offsetXMm: 0, offsetYMm: 0,
    mediaType: 'gap', enabled: true, retryLimit: 2, retryDelaySeconds: 30, agentId: '', folderId: '',
    operatingStart: '08:00', operatingEnd: '17:00', operatingDays: [1, 2, 3, 4, 5] as number[], failureAlerts: true,
  })

  let detailOpen = $state(false)
  let detailJob = $state<PrintJob | null>(null)
  let detailEvents = $state<PrintJobEvent[]>([])
  let detailPayload = $state('')
  let detailBusy = $state(false)
  let detailError = $state('')

  let agentModalOpen = $state(false)
  let agentEditing = $state<Agent | null>(null)
  let agentForm = $state({
    name: '', siteId: '', platform: 'windows', folderId: '',
    operatingStart: '08:00', operatingEnd: '17:00', operatingDays: [1, 2, 3, 4, 5] as number[],
    offlineAlerts: true, heartbeatSeconds: 15,
  })
  let agentToken = $state('')
  let agentConfig = $state<AgentConfig | null>(null)
  let agentError = $state('')
  let savingAgent = $state(false)

  let batchFile = $state<File | null>(null)
  let submittingBatch = $state(false)
  let batchForm = $state({ name: '', templateId: '', printerId: '', copies: 1 })

  let scheduleEditorOpen = $state(false)
  let editingSchedule = $state<PrintSchedule | null>(null)
  let savingSchedule = $state(false)
  let scheduleError = $state('')
  let scheduleForm = $state({
    name: '', templateId: '', printerId: '', copies: 1, scheduleType: 'daily',
    timeOfDay: '08:00', weekdays: [1, 2, 3, 4, 5] as number[], intervalMinutes: 30,
    timezone: '', enabled: true,
    connectorId: '', query: '', params: {} as Record<string, string>, rowLimit: 100,
    profileId: '',
  })
  const scheduleProfile = $derived(profiles.find((item) => item.id === scheduleForm.profileId))
  const scheduleConnector = $derived(connectors.find((item) => item.id === scheduleForm.connectorId))
  const scheduleParamNames = $derived(
    scheduleConnector && ['postgres', 'postgresql', 'mysql', 'mariadb', 'sqlserver', 'mssql', 'sqlite', 'sqlite3'].includes(scheduleConnector.kind)
      ? namedQueryParams(scheduleForm.query)
      : [],
  )

  const enabledPrinters = $derived(printers.filter((p) => p.enabled && (p.protocol !== 'sidecar' || sidecarPrintEnabled)))
  const labelSettingsVisible = $derived(form.protocol !== 'sidecar' || printerClass === 'label')
  const statuses = ['', 'queued', 'sending', 'sent', 'failed', 'cancelled']
  const weekdayOptions = [
    { value: 0, label: 'Sun' }, { value: 1, label: 'Mon' }, { value: 2, label: 'Tue' },
    { value: 3, label: 'Wed' }, { value: 4, label: 'Thu' }, { value: 5, label: 'Fri' },
    { value: 6, label: 'Sat' },
  ]

  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  function formatDate(value?: string) {
    if (!value) return '—'
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  async function loadPrinters() {
    printers = (await api.listPrinters()).items
    if (!printerId && enabledPrinters.length) printerId = enabledPrinters[0].id
  }

  async function loadJobs() {
    jobs = (await api.listPrintJobs(statusFilter, 100)).items
  }

  async function loadTemplates() {
    templates = (await api.listTemplates({ status: 'published', limit: 200 })).items
    if (!templateId && templates.length) templateId = templates[0].id
  }

  async function loadSystemSettings() {
    if (!canReadSettings) return
    try {
      sidecarPrintEnabled = (await api.getSystemSettings()).sidecarPrintEnabled
    } catch {
      sidecarPrintEnabled = false
    }
  }

  async function loadConnectors() {
    if (!canReadConnectors) return
    connectors = (await api.listConnectors()).items.filter((item) => item.status !== 'disabled')
  }

  async function loadProfiles() {
    profiles = (await api.listPrintProfiles()).items
  }

  async function loadSchedules() {
    schedules = (await api.listPrintSchedules()).items
  }

  async function loadBatches() {
    batches = (await api.listPrintBatches(100)).items
  }

  async function loadAgents() {
    if (!canReadAgents) return
    agents = (await api.listAgents()).items
  }

  async function loadFolders() {
    if (!canManagePrinters && !canManageAgents) return
    folders = (await api.listFolders()).items
  }

  async function loadAll() {
    loading = true
    error = ''
    try {
      await Promise.all([loadPrinters(), loadJobs(), loadTemplates(), loadConnectors(), loadProfiles(), loadSchedules(), loadBatches(), loadAgents(), loadFolders(), loadSystemSettings()])
    } catch (err) {
      error = message(err)
    } finally {
      loading = false
    }
  }

  async function refreshJobs() {
    try {
      await loadJobs()
    } catch (err) {
      error = message(err)
    }
  }

  async function submitJob(event: SubmitEvent) {
    event.preventDefault()
    if (!templateId || !printerId) return
    submitting = true
    error = ''
    notice = ''
    try {
      const job = await api.createPrintJob({ templateId, printerId, copies })
      notice = `Job ${job.id} queued for ${job.printerName || 'printer'}.`
      await refreshJobs()
    } catch (err) {
      error = message(err)
    } finally {
      submitting = false
    }
  }

  async function cancelJob(job: PrintJob) {
    if (!window.confirm(`Cancel job ${job.id}?`)) return
    error = ''
    try {
      await api.cancelPrintJob(job.id)
      await refreshJobs()
    } catch (err) {
      error = message(err)
    }
  }

  function canCancelJob(job: PrintJob) {
    if (!canCancel || job.status !== 'queued') return false
    return canManageJobs || job.requestedBy === currentUserId
  }

  async function openJob(job: PrintJob) {
    detailOpen = true
    detailJob = job
    detailEvents = []
    detailPayload = ''
    detailError = ''
    detailBusy = true
    try {
      const [detail, payload] = await Promise.all([
        api.getPrintJob(job.id),
        api.printJobPayload(job.id).catch((err) => `Could not render payload: ${message(err)}`),
      ])
      detailJob = detail.job
      detailEvents = detail.events
      detailPayload = payload
    } catch (err) {
      detailError = message(err)
    } finally {
      detailBusy = false
    }
  }

  async function reprintJob() {
    if (!detailJob) return
    error = ''
    notice = ''
    try {
      const job = await api.reprintPrintJob(detailJob.id)
      notice = `Reprint job ${job.id} queued.`
      closeJob()
      await refreshJobs()
    } catch (err) {
      detailError = message(err)
    }
  }

  function closeJob() {
    detailOpen = false
    detailJob = null
    detailEvents = []
    detailPayload = ''
    detailError = ''
  }

  function downloadPayload() {
    if (!detailJob || !detailPayload) return
    const blob = new Blob([detailPayload], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${detailJob.id}.${detailJob.printerName ? detailJob.printerName.replace(/\s+/g, '-') : 'job'}.txt`
    link.click()
    URL.revokeObjectURL(url)
  }

  function describeSchedule(item: PrintSchedule) {
    if (item.scheduleType === 'interval') return `Every ${item.intervalMinutes} minutes`
    const time = item.timeOfDay || '00:00'
    if (item.scheduleType === 'weekly') {
      const days = item.weekdays.map((d) => weekdayOptions.find((o) => o.value === d)?.label || d).join(', ')
      return `${days || 'No days'} at ${time}`
    }
    return `Daily at ${time}`
  }

  function toggleWeekday(day: number, checked: boolean) {
    const current = new Set(scheduleForm.weekdays)
    if (checked) current.add(day)
    else current.delete(day)
    scheduleForm.weekdays = [...current].sort((a, b) => a - b)
  }

  function openBatchTab() {
    tab = 'batches'
    if (!batchForm.templateId) batchForm.templateId = templateId
    if (!batchForm.printerId) batchForm.printerId = printerId
  }

  function openNewSchedule() {
    loadProfiles().catch(() => {})
    editingSchedule = null
    scheduleError = ''
    scheduleForm = {
      name: '', templateId, printerId, copies: 1, scheduleType: 'daily',
      timeOfDay: '08:00', weekdays: [1, 2, 3, 4, 5], intervalMinutes: 30,
      timezone: '', enabled: true,
      connectorId: '', query: '', params: {}, rowLimit: 100, profileId: '',
    }
    scheduleEditorOpen = true
  }

  function changeScheduleProfile(id: string) {
    scheduleForm.profileId = id
    const profile = profiles.find((item) => item.id === id)
    if (!profile) return
    scheduleForm.templateId = profile.templateId
    scheduleForm.printerId = profile.printerId
    scheduleForm.copies = profile.copies
    scheduleForm.connectorId = profile.connectorId
    scheduleForm.query = profile.query || ''
    scheduleForm.params = { ...(profile.params || {}) }
    scheduleForm.rowLimit = profile.rowLimit
  }

  function changeScheduleConnector(id: string) {
    scheduleForm.connectorId = id
    const connector = connectors.find((item) => item.id === id)
    scheduleForm.query = connector?.query || ''
    scheduleForm.params = {}
    if (connector?.queryLimit) scheduleForm.rowLimit = Math.min(connector.queryLimit, 5000)
  }

  function openEditSchedule(item: PrintSchedule) {
    loadProfiles().catch(() => {})
    editingSchedule = item
    scheduleError = ''
    scheduleForm = {
      name: item.name, templateId: item.templateId, printerId: item.printerId,
      copies: item.copies, scheduleType: item.scheduleType, timeOfDay: item.timeOfDay || '08:00',
      weekdays: item.weekdays?.length ? [...item.weekdays] : [1, 2, 3, 4, 5],
      intervalMinutes: item.intervalMinutes || 30, timezone: item.timezone || '',
      enabled: item.enabled,
      connectorId: item.connectorId || '', query: item.query || '',
      params: { ...(item.params || {}) }, rowLimit: item.rowLimit || 100,
      profileId: item.profileId || '',
    }
    scheduleEditorOpen = true
  }

  async function saveSchedule(event: SubmitEvent) {
    event.preventDefault()
    savingSchedule = true
    scheduleError = ''
    notice = ''
    try {
      const body = {
        ...scheduleForm,
        templateVersion: 0,
        weekdays: scheduleForm.scheduleType === 'weekly' ? scheduleForm.weekdays : [],
      }
      const saved = editingSchedule
        ? await api.updatePrintSchedule(editingSchedule.id, body)
        : await api.createPrintSchedule(body)
      scheduleEditorOpen = false
      await loadSchedules()
      notice = `Schedule “${saved.name}” saved. Next run: ${formatDate(saved.nextRunAt)}.`
    } catch (err) {
      scheduleError = message(err)
    } finally {
      savingSchedule = false
    }
  }

  async function toggleSchedule(item: PrintSchedule) {
    error = ''
    try {
      await api.setPrintScheduleEnabled(item.id, !item.enabled)
      await loadSchedules()
    } catch (err) {
      error = message(err)
    }
  }

  async function runScheduleNow(item: PrintSchedule) {
    error = ''
    notice = ''
    try {
      const job = await api.runPrintSchedule(item.id)
      notice = `Schedule “${item.name}” queued job ${job.id}.`
      await Promise.all([loadSchedules(), refreshJobs()])
    } catch (err) {
      error = message(err)
    }
  }

  function batchProgress(item: PrintBatch) {
    const done = item.completed + item.failed + item.cancelled
    return item.total > 0 ? Math.round((done / item.total) * 100) : 0
  }

  function onBatchFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    batchFile = input.files?.[0] || null
    if (!batchForm.name && batchFile) {
      batchForm.name = batchFile.name.replace(/\.(csv|json)$/i, '')
    }
  }

  async function submitBatch(event: SubmitEvent) {
    event.preventDefault()
    if (!batchFile || !batchForm.templateId || !batchForm.printerId) return
    submittingBatch = true
    error = ''
    notice = ''
    try {
      const form = new FormData()
      form.set('name', batchForm.name)
      form.set('templateId', batchForm.templateId)
      form.set('printerId', batchForm.printerId)
      form.set('copies', String(batchForm.copies))
      form.set('file', batchFile, batchFile.name)
      const batch = await api.createPrintBatch(form)
      notice = `Batch “${batch.name}” queued with ${batch.total} labels.`
      batchFile = null
      batchForm.name = ''
      await loadBatches()
    } catch (err) {
      error = message(err)
    } finally {
      submittingBatch = false
    }
  }

  async function cancelBatch(item: PrintBatch) {
    if (!window.confirm(`Cancel remaining labels in “${item.name}”? Already sent labels stay printed.`)) return
    error = ''
    try {
      await api.cancelPrintBatch(item.id)
      await loadBatches()
    } catch (err) {
      error = message(err)
    }
  }

  function openAgentModal() {
    agentEditing = null
    agentForm = {
      name: '', siteId: '', platform: 'windows', folderId: '',
      operatingStart: '08:00', operatingEnd: '17:00', operatingDays: [1, 2, 3, 4, 5],
      offlineAlerts: true, heartbeatSeconds: 15,
    }
    agentToken = ''; agentConfig = null
    agentError = ''
    agentModalOpen = true
  }

  function openEditAgent(agent: Agent) {
    agentEditing = agent
    agentForm = {
      name: agent.name, siteId: agent.siteId || '', platform: agent.platform || 'windows',
      folderId: agent.folderId || '', operatingStart: agent.operatingStart || '',
      operatingEnd: agent.operatingEnd || '', operatingDays: [...(agent.operatingDays || [])],
      offlineAlerts: agent.offlineAlerts !== false, heartbeatSeconds: agent.heartbeatSeconds || 15,
    }
    agentToken = ''; agentConfig = null
    agentError = ''
    agentModalOpen = true
  }

  function jobAgent(job: PrintJob) {
    const printer = printers.find((item) => item.id === job.printerId)
    return printer?.agentId ? (printer.agentName || 'Agent') : ''
  }

  function togglePrinterDay(day: number) {
    form.operatingDays = form.operatingDays.includes(day)
      ? form.operatingDays.filter((item) => item !== day)
      : [...form.operatingDays, day]
  }

  function toggleAgentDay(day: number) {
    agentForm.operatingDays = agentForm.operatingDays.includes(day)
      ? agentForm.operatingDays.filter((item) => item !== day)
      : [...agentForm.operatingDays, day]
  }

  async function saveAgent(event: SubmitEvent) {
    event.preventDefault()
    savingAgent = true
    agentError = ''
    try {
      if (agentEditing) {
        await api.updateAgent(agentEditing.id, agentForm)
        agentModalOpen = false
        agentEditing = null
      } else {
        const created = await api.createAgent(agentForm)
        agentToken = created.token
        agentConfig = created.config
      }
      await loadAgents()
    } catch (err) {
      agentError = message(err)
    } finally {
      savingAgent = false
    }
  }

  async function revokeAgent(agent: Agent) {
    if (!window.confirm(`Revoke agent “${agent.name}”? Assigned printers are disabled and queued jobs fail.`)) return
    error = ''
    try {
      await api.revokeAgent(agent.id)
      await Promise.all([loadAgents(), loadPrinters()])
    } catch (err) {
      error = message(err)
    }
  }

  async function copyAgentToken() {
    try {
      await navigator.clipboard.writeText(agentToken)
      notice = 'Agent token copied.'
    } catch {
      notice = 'Select and copy the token manually.'
    }
  }

  function downloadAgentConfig() {
    if (!agentConfig) return
    const blob = new Blob([JSON.stringify(agentConfig, null, 2) + '\n'], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'agent-config.json'
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  }

  function agentConfigPreview() {
    if (!agentConfig) return ''
    return JSON.stringify({
      ...agentConfig,
      caPem: agentConfig.caPem ? '<included in downloaded config>' : '',
    }, null, 2)
  }

  async function deleteSchedule(item: PrintSchedule) {
    if (!window.confirm(`Delete schedule “${item.name}”? Queued jobs stay in history.`)) return
    error = ''
    try {
      await api.deletePrintSchedule(item.id)
      await loadSchedules()
    } catch (err) {
      error = message(err)
    }
  }

  function changePrinterProtocol(value: string) {
    form.protocol = value
    if (value === 'sidecar') {
      form.mode = 'sidecar'
      if (!showCustomPrinterDpi && ![203, 300, 600].includes(form.dpi)) showCustomPrinterDpi = true
    } else if (value === 'sbpl' || value === 'dpl' || value === 'ipl') {
      form.mode = 'raster'
    } else if (form.mode === 'sidecar' || form.mode === 'raster' && !['zpl', 'tspl'].includes(value)) {
      form.mode = 'native'
    } else if (form.mode === 'sidecar') {
      form.mode = 'native'
    }
  }

  function changePaperPreset(value: string) {
    paperPreset = value
    if (value === 'A4') { paperWidthMm = 210; paperHeightMm = 297 }
    else if (value === 'A5') { paperWidthMm = 148; paperHeightMm = 210 }
    else if (value === 'Letter') { paperWidthMm = 215.9; paperHeightMm = 279.4 }
  }

  function openNewPrinter() {
    editing = null
    printerError = ''
    protocolConfigText = '{}'
    printerClass = 'label'
    paperPreset = 'A4'; paperWidthMm = 210; paperHeightMm = 297; paperOrientation = 'auto'
    marginTop = 10; marginRight = 10; marginBottom = 10; marginLeft = 10
    posPaperWidth = 80; posCut = true
    showCustomPrinterDpi = false
    form = {
      name: '', siteId: '', protocol: 'zpl', mode: 'native', address: '192.168.1.50:9100',
      dpi: 203, darkness: 15, speed: 4, gapMm: 2, offsetXMm: 0, offsetYMm: 0,
      mediaType: 'gap', enabled: true, retryLimit: 2, retryDelaySeconds: 30, agentId: '', folderId: '',
      operatingStart: '08:00', operatingEnd: '17:00', operatingDays: [1, 2, 3, 4, 5], failureAlerts: true,
    }
    editorOpen = true
  }

  function openEditPrinter(printer: Printer) {
    editing = printer
    printerError = ''
    protocolConfigText = JSON.stringify(printer.protocolConfig || {}, null, 2)
    const config = (printer.protocolConfig || {}) as Record<string, unknown>
    printerClass = String(config.class || (config.paperSize ? 'document' : config.paperWidthMm ? 'pos' : 'label'))
    paperPreset = String(config.paperSize || 'A4')
    paperWidthMm = Number(config.paperWidthMm || 210); paperHeightMm = Number(config.paperHeightMm || 297)
    paperOrientation = String(config.orientation || 'auto')
    const margin = (config.margin || {}) as Record<string, unknown>
    marginTop = Number(margin.top ?? 10); marginRight = Number(margin.right ?? 10)
    marginBottom = Number(margin.bottom ?? 10); marginLeft = Number(margin.left ?? 10)
    posPaperWidth = Number(config.paperWidthMm || 80); posCut = config.cut !== false
    showCustomPrinterDpi = printer.protocol === 'sidecar' && ![203, 300, 600].includes(printer.dpi)
    form = {
      name: printer.name, siteId: printer.siteId || '', protocol: printer.protocol,
      mode: printer.mode, address: printer.address, dpi: printer.dpi,
      darkness: printer.darkness, speed: printer.speed, gapMm: printer.gapMm,
      offsetXMm: printer.offsetXMm, offsetYMm: printer.offsetYMm,
      mediaType: printer.mediaType, enabled: printer.enabled,
      retryLimit: printer.retryLimit, retryDelaySeconds: printer.retryDelaySeconds,
      agentId: printer.agentId || '', folderId: printer.folderId || '',
      operatingStart: printer.operatingStart || '', operatingEnd: printer.operatingEnd || '',
      operatingDays: [...(printer.operatingDays || [])], failureAlerts: printer.failureAlerts !== false,
    }
    editorOpen = true
  }

  async function savePrinter(event: SubmitEvent) {
    event.preventDefault()
    savingPrinter = true
    printerError = ''
    try {
      let protocolConfig: Record<string, unknown> = {}
      if (form.protocol === 'sidecar') {
        const parsed = JSON.parse(protocolConfigText || '{}')
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          throw new Error('Protocol config must be a JSON object')
        }
        protocolConfig = parsed as Record<string, unknown>
        protocolConfig.class = printerClass
        if (printerClass === 'document') {
          protocolConfig.paperSize = paperPreset
          protocolConfig.paperWidthMm = paperWidthMm
          protocolConfig.paperHeightMm = paperHeightMm
          protocolConfig.orientation = paperOrientation
          protocolConfig.margin = { top: marginTop, right: marginRight, bottom: marginBottom, left: marginLeft }
        } else if (printerClass === 'pos') {
          protocolConfig.paperWidthMm = posPaperWidth
          protocolConfig.cut = posCut
        }
      }
      const body = { ...form, protocolConfig }
      if (editing) await api.updatePrinter(editing.id, body)
      else await api.createPrinter(body)
      editorOpen = false
      await loadPrinters()
      notice = editing ? 'Printer updated.' : 'Printer created.'
    } catch (err) {
      printerError = message(err)
    } finally {
      savingPrinter = false
    }
  }

  async function disablePrinter(printer: Printer) {
    if (!window.confirm(`Disable printer “${printer.name}”? Historical jobs stay available.`)) return
    try {
      await api.disablePrinter(printer.id)
      await loadPrinters()
    } catch (err) {
      error = message(err)
    }
  }

  async function deletePrinter(printer: Printer) {
    if (!window.confirm(`Delete printer “${printer.name}” from the application? Historical jobs and printer name stay in audit/history.`)) return
    try {
      await api.deletePrinterPermanent(printer.id)
      await loadPrinters()
      notice = `Printer ${printer.name} deleted.`
    } catch (err) {
      error = message(err)
    }
  }

  onMount(() => {
    loadAll()
    const timer = setInterval(() => {
      if (editorOpen || scheduleEditorOpen) return
      if (tab === 'queue') refreshJobs()
      else if (tab === 'schedules') loadSchedules()
      else if (tab === 'batches') loadBatches()
      else if (tab === 'agents') loadAgents()
    }, 2500)
    return () => clearInterval(timer)
  })
</script>

<PageHeader title="Print" subtitle="Submit jobs to network printers and watch the server-side queue." />
<Tabs selected={printTabIndex} on:change={onPrintTabChange}>
  {#each visiblePrintTabs as item}<Tab label={item.label} />{/each}
</Tabs>


{#if loading}
  <div class="empty">Loading print queue…</div>
{:else if tab === 'queue'}
  {#if canSubmit}
    <form class="panel panel-pad print-form" onsubmit={submitJob}>
      <div class="print-form-fields">
        <label class="field">
          <span>Template (published)</span>
          <select class="select" bind:value={templateId}>
            {#each templates as tpl}
              <option value={tpl.id}>{tpl.name} · v{tpl.latestVersion}</option>
            {/each}
          </select>
        </label>
        <label class="field">
          <span>Printer</span>
          <select class="select" bind:value={printerId}>
            {#each enabledPrinters as printer}
              <option value={printer.id}>{printer.name}{printer.agentId ? ' · Agent' : ' · Network'} · {printer.protocol.toUpperCase()} · {printer.address}</option>
            {/each}
          </select>
        </label>
        <label class="field copies-field">
          <span>Copies</span>
          <input class="input" type="number" min="1" max="99" bind:value={copies} />
        </label>
        <button class="btn primary" type="submit" disabled={submitting || !templateId || !printerId}>
          {submitting ? 'Queueing…' : 'Queue print'}
        </button>
      </div>
      {#if templates.length === 0}
        <p class="small muted">No published templates yet. Publish a template before printing.</p>
      {:else if enabledPrinters.length === 0}
        <p class="small muted">No enabled printers. Add one in the Printers tab.</p>
      {/if}
    </form>
  {:else}
    <div class="panel panel-pad"><p class="muted">Your role can view the queue but cannot submit print jobs.</p></div>
  {/if}

  <div class="panel queue-panel">
    <div class="spread queue-head">
      <div>
        <strong>Recent jobs</strong>
        <span class="small muted"> · auto-refresh every 2.5s</span>
      </div>
      <Select labelText="Status filter" hideLabel size="sm" bind:selected={statusFilter} on:change={refreshJobs}>
        {#each statuses as status}<SelectItem value={status} text={status || 'All statuses'} />{/each}
      </Select>
    </div>
    {#if jobs.length === 0}
      <div class="empty" style="padding:34px">No print jobs yet.</div>
    {:else}
      <DataTable headers={jobHeaders} rows={jobRows} size="short">
        <svelte:fragment slot="cell" let:cell let:row>
          {#if cell.key === 'status'}
            <Tag type={jobStatusType(row.status)} size="sm">{row.status}</Tag>
          {:else if cell.key === 'template'}
            <div class="cell-stack"><strong>{row.template}</strong><span class="mono">{row.templateMeta}</span></div>
          {:else if cell.key === 'printer'}
            <div class="cell-stack">
              <span>{row.printer}{#if row.agent} <Tag type="blue" size="sm">Agent</Tag>{/if}</span>
              {#if row.printerAddress}<span class="mono">{row.printerAddress}</span>{/if}
              {#if row.agent}<span>via {row.agent}</span>{/if}
            </div>
          {:else if cell.key === 'actions'}
            <div class="job-actions">
              <Button kind="ghost" size="sm" onclick={() => openJob(row.raw)}>Details</Button>
              {#if row.canCancel}
                <Button kind="danger-tertiary" size="sm" onclick={() => cancelJob(row.raw)}>Cancel</Button>
              {:else if row.error}
                <span class="danger-text" title={row.error}>{row.error.slice(0, 30)}{row.error.length > 30 ? '…' : ''}</span>
              {/if}
            </div>
          {:else}
            {cell.value}
          {/if}
        </svelte:fragment>
      </DataTable>
      <TablePager bind:page={jobPage} total={allJobRows.length} pageSize={tablePageSize} />
    {/if}
  </div>
{:else if tab === 'batches'}
  {#if canSubmit}
    <form class="panel panel-pad print-form" onsubmit={submitBatch}>
      <div class="batch-form-grid">
        <label class="field">
          <span>Template (published)</span>
          <select class="select" bind:value={batchForm.templateId}>
            {#each templates as tpl}<option value={tpl.id}>{tpl.name} · v{tpl.latestVersion}</option>{/each}
          </select>
        </label>
        <label class="field">
          <span>Printer</span>
          <select class="select" bind:value={batchForm.printerId}>
            {#each enabledPrinters as printer}<option value={printer.id}>{printer.name}</option>{/each}
          </select>
        </label>
        <label class="field">
          <span>Copies per row</span>
          <input class="input" type="number" min="1" max="99" bind:value={batchForm.copies} />
        </label>
        <label class="field">
          <span>CSV / JSON dataset</span>
          <input class="input" type="file" accept=".csv,.json,text/csv,application/json" onchange={onBatchFile} />
        </label>
        <label class="field">
          <span>Batch name</span>
          <input class="input" bind:value={batchForm.name} placeholder="Assets from CSV" />
        </label>
        <button class="btn primary" type="submit" disabled={submittingBatch || !batchFile || !batchForm.templateId || !batchForm.printerId}>
          {submittingBatch ? 'Uploading…' : 'Queue batch'}
        </button>
      </div>
      <p class="small muted" style="margin:8px 0 0">
        CSV headers become tokens such as <span class="mono">{'{'}{'{'}name{'}'}{'}'}</span> or <span class="mono">{'{'}{'{'}asset_tag{'}'}{'}'}</span>. Limit 5.000 rows / 16 MB.
      </p>
    </form>
  {/if}
  {#if batches.length === 0}
    <div class="empty">
      <h3>No batches yet</h3>
      <p class="small">Upload a CSV or JSON dataset to print one label per row.</p>
    </div>
  {:else}
    <div class="panel queue-panel">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Status</th><th>Batch</th><th>Template</th><th>Printer</th>
              <th>Progress</th><th>Created</th><th></th>
            </tr>
          </thead>
          <tbody>
            {#each pagedBatches as item}
              <tr>
                <td><span class="status-pill {item.status}">{item.status}</span></td>
                <td>
                  <strong>{item.name}</strong>
                  <div class="small muted">{item.datasetName} · {item.copies} cop{item.copies === 1 ? 'y' : 'ies'}/row</div>
                  {#if item.error}
                    <div class="small danger-text" title={item.error}>{item.error.slice(0, 44)}{item.error.length > 44 ? '…' : ''}</div>
                  {/if}
                </td>
                <td class="small">{item.templateName || item.templateId}<div class="small muted">v{item.templateVersion}</div></td>
                <td class="small">{item.printerName || item.printerId}</td>
                <td style="min-width:170px">
                  <div class="progress-line">
                    <div class="progress-track"><div class="progress-fill" style={`width:${batchProgress(item)}%`}></div></div>
                    <span class="small">{item.completed}/{item.total}</span>
                  </div>
                  <div class="small muted">
                    {item.completed} sent · {item.failed} failed · {item.cancelled} cancelled
                  </div>
                </td>
                <td class="small">{formatDate(item.createdAt)}</td>
                <td>
                  {#if (canCancel || canManageJobs) && (item.status === 'queued' || item.status === 'running')}
                    <button class="btn danger" onclick={() => cancelBatch(item)}>Cancel</button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <TablePager bind:page={batchPage} total={batches.length} pageSize={tablePageSize} />
    </div>
  {/if}
{:else if tab === 'profiles'}
  <PrintProfilesPanel {permissions} {templates} printers={enabledPrinters} {connectors} {folders} />
{:else if tab === 'schedules'}
  <div class="spread" style="margin-bottom:12px">
    <p class="muted" style="margin:0">Recurring server-side print jobs. Schedules use server time unless a timezone is set.</p>
    {#if canManageSchedules}
      <Button onclick={openNewSchedule}>New schedule</Button>
    {/if}
  </div>
  {#if schedules.length === 0}
    <div class="empty">
      <h3>No schedules yet</h3>
      <p class="small">Create a daily, weekly or interval schedule to print without opening the web UI.</p>
    </div>
  {:else}
    <div class="panel queue-panel">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Status</th><th>Schedule</th><th>Rule</th><th>Template</th>
              <th>Printer</th><th>Next run</th><th>Last run</th><th></th>
            </tr>
          </thead>
          <tbody>
            {#each pagedSchedules as item}
              <tr>
                <td><span class="status-pill {item.enabled ? 'active' : 'paused'}">{item.enabled ? 'active' : 'paused'}</span></td>
                <td>
                  <strong>{item.name}</strong>
                  <div class="small muted">{item.copies} cop{item.copies === 1 ? 'y' : 'ies'}</div>
                </td>
                <td>
                  <span class="small">{describeSchedule(item)}</span>
                  <div class="small muted">{item.timezone || 'Server time'}</div>
                </td>
                <td class="small">
                  {item.templateName || item.templateId}
                  <div class="small muted">{item.templateVersion ? `v${item.templateVersion}` : 'latest published'}</div>
                  {#if item.profileId}<div class="small muted">profile: {item.profileName || item.profileId}</div>{/if}
                  {#if item.connectorId}<div class="small muted">data: {item.connectorName || item.connectorId}</div>{/if}
                </td>
                <td class="small">{item.printerName || item.printerId}</td>
                <td class="small">{formatDate(item.nextRunAt)}</td>
                <td class="small">
                  {formatDate(item.lastRunAt)}
                  {#if item.lastStatus}
                    <div><span class="status-pill {item.lastStatus}">{item.lastStatus}</span></div>
                  {/if}
                  {#if item.lastError}
                    <div class="small danger-text" title={item.lastError}>{item.lastError.slice(0, 32)}{item.lastError.length > 32 ? '…' : ''}</div>
                  {/if}
                </td>
                <td>
                  {#if canManageSchedules}
                    <div class="row schedule-actions">
                      <button class="btn primary" onclick={() => runScheduleNow(item)}>Run now</button>
                      <button class="btn" onclick={() => toggleSchedule(item)}>{item.enabled ? 'Pause' : 'Resume'}</button>
                      <button class="btn" onclick={() => openEditSchedule(item)}>Edit</button>
                      <button class="btn danger" onclick={() => deleteSchedule(item)}>Delete</button>
                    </div>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <TablePager bind:page={schedulePage} total={schedules.length} pageSize={tablePageSize} />
    </div>
  {/if}
{:else if tab === 'agents'}
  <div class="spread" style="margin-bottom:12px">
    <p class="muted" style="margin:0">Agents run beside local printers and keep printing accepted jobs when the server is offline.</p>
    {#if canManageAgents}
      <Button onclick={openAgentModal}>New agent</Button>
    {/if}
  </div>
  {#if agents.length === 0}
    <div class="empty">
      <h3>No agents enrolled</h3>
      <p class="small">Create an agent token, then install sld-agent on the Windows or Linux print host.</p>
    </div>
  {:else}
    <div class="panel queue-panel">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Status</th><th>Agent</th><th>Host</th><th>Version</th><th>Last seen</th><th>Printers</th><th></th></tr>
          </thead>
          <tbody>
            {#each pagedAgents as agent}
              <tr>
                <td><span class="status-pill {agent.status}">{agent.status}</span></td>
                <td>
                  <strong>{agent.name}</strong>
                  <div class="small muted">{agent.siteId || 'Default site'}{agent.folderName ? ` · ${agent.folderName}` : ' · Unassigned'} · token {agent.tokenPrefix}…</div>
                  <div class="small muted">{agent.operatingStart && agent.operatingEnd ? `${agent.operatingStart}–${agent.operatingEnd} · ${agent.operatingDays?.length ? agent.operatingDays.map((d) => weekdayOptions.find((o) => o.value === d)?.label || d).join(', ') : 'all days'}` : 'Operating hours: all day'}{agent.offlineAlerts ? '' : ' · offline alerts off'} · heartbeat {agent.heartbeatSeconds || 15}s</div>
                </td>
                <td class="small">
                  {agent.hostname || '—'}
                  <div class="small muted">{agent.platform || 'unknown'}</div>
                </td>
                <td class="small">{agent.version || '—'}</td>
                <td class="small">{formatDate(agent.lastSeenAt)}</td>
                <td>{agent.printerCount || 0}</td>
                <td>
                  <div class="row agent-actions">
                    {#if canManageAgents}
                      <button class="btn" onclick={() => openEditAgent(agent)}>Edit</button>
                    {/if}
                    {#if canRevokeAgents && agent.status !== 'revoked'}
                      <button class="btn danger" onclick={() => revokeAgent(agent)}>Revoke</button>
                    {/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <TablePager bind:page={agentPage} total={agents.length} pageSize={tablePageSize} />
    </div>
  {/if}
{:else}
  <div class="spread" style="margin-bottom:12px">
    <p class="muted" style="margin:0">Network printers accept raw TCP (usually port 9100) or a local device path.</p>
    {#if canManagePrinters}
      <Button onclick={openNewPrinter}>New printer</Button>
    {/if}
  </div>
  {#if printers.length === 0}
    <div class="empty"><h3>No printers</h3><p class="small">Add a network printer to start printing.</p></div>
  {:else}
    <div class="printer-grid">
      {#each printers as printer}
        <article class="panel printer-card">
          <div class="spread">
            <div>
              <h3 style="margin:0">{printer.name}</h3>
              <div class="row" style="flex-wrap:wrap;gap:5px">
                {#if printer.agentId}<span class="badge role">Agent</span>{:else}<span class="badge">Network</span>{/if}
                {#if printer.protocol === 'sidecar'}<span class="badge">Sidecar</span>{/if}
                {#if printer.protocol === 'sidecar' && !sidecarPrintEnabled}<span class="badge">Feature off</span>{/if}
                {#if printer.agentName}<span class="small muted">via {printer.agentName}</span>{/if}
                <span class="small muted">{printer.siteId || 'Default site'}</span>
              </div>
            </div>
            <div class="row">
              <span class="status-pill {printer.lastCheckStatus === 'online' ? 'sent' : printer.lastCheckStatus === 'offline' ? 'failed' : 'cancelled'}">{printer.lastCheckStatus || 'unknown'}</span>
              {#if printer.protocol === 'sidecar' && !sidecarPrintEnabled}
                <span class="status-pill cancelled">feature off</span>
              {:else}
                <span class="status-pill {printer.enabled ? 'sent' : 'cancelled'}">{printer.enabled ? 'enabled' : 'disabled'}</span>
              {/if}
            </div>
          </div>
          <div class="printer-meta">
            <div><span class="muted small">Protocol</span><strong>{printer.protocol.toUpperCase()} · {printer.mode}</strong></div>
            <div><span class="muted small">Address</span><strong class="mono">{printer.address}</strong></div>
            {#if printer.agentId}
              <div><span class="muted small">Route</span><strong>via {printer.agentName || printer.agentId}</strong></div>
            {/if}
            <div><span class="muted small">Department</span><strong>{printer.folderName || 'Unassigned'}</strong></div>
            <div><span class="muted small">Operating</span><strong>{printer.operatingStart && printer.operatingEnd ? `${printer.operatingStart}–${printer.operatingEnd}` : 'All day'}</strong></div>
            <div><span class="muted small">Resolution</span><strong>{printer.dpi} dpi</strong></div>
            <div><span class="muted small">Last check</span><strong>{formatDate(printer.lastCheckAt)}</strong></div>
            <div><span class="muted small">Active jobs</span><strong>{printer.activeJobs || 0}</strong></div>
          </div>
          {#if canManagePrinters}
            <div class="row">
              <button class="btn" onclick={() => openEditPrinter(printer)}>Edit</button>
              {#if printer.enabled}
                <button class="btn danger" onclick={() => disablePrinter(printer)}>Disable</button>
              {/if}
              <button class="btn danger" onclick={() => deletePrinter(printer)}>Delete</button>
            </div>
          {/if}
        </article>
      {/each}
    </div>
  {/if}
{/if}

{#if editorOpen}
  <div class="modal-backdrop" use:dismissable={() => (editorOpen = false)}>
    <form class="modal" onsubmit={savePrinter}>
      <header class="modal-head">
        <div>
          <h2>{editing ? 'Edit printer' : 'New printer'}</h2>
          <p class="muted small" style="margin:4px 0 0">Server renders the label and sends raw protocol bytes over TCP or a device path.</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => (editorOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if printerError}<div class="error-box">{printerError}</div>{/if}
        <div class="grid-2">
          <label class="field"><span>Name</span><input class="input" bind:value={form.name} placeholder="Line 1 printer" /></label>
          <label class="field"><span>Site</span><input class="input" bind:value={form.siteId} placeholder="Factory A" /></label>
        </div>
        <div class="grid-2">
          <label class="field">
            <span>Protocol</span>
            <select class="select" value={form.protocol} onchange={(e) => changePrinterProtocol(e.currentTarget.value)}>
              <option value="zpl">ZPL</option>
              <option value="tspl">TSPL</option>
              <option value="sbpl">SBPL (SATO)</option>
              <option value="dpl">DPL (Datamax / Honeywell)</option>
              <option value="ipl">IPL (Intermec / Honeywell)</option>
              {#if sidecarPrintEnabled}<option value="sidecar">Sidecar protocol pack</option>{/if}
            </select>
          </label>
          <label class="field">
            <span>Mode</span>
            <select class="select" bind:value={form.mode}>
              <option value="native" disabled={['sbpl', 'dpl', 'ipl'].includes(form.protocol)}>Native commands</option>
              <option value="raster">Full raster</option>
              {#if sidecarPrintEnabled}<option value="sidecar">Sidecar pack</option>{/if}
            </select>
          </label>
        </div>
        {#if form.protocol === 'sidecar'}
          <label class="field"><span>Printer class</span>
            <select class="select" bind:value={printerClass}>
              <option value="label">Label printer — special stock</option>
              <option value="document">Document printer — inkjet / laser</option>
              <option value="pos">POS / receipt printer</option>
              <option value="custom">Custom / other</option>
            </select>
          </label>
          {#if printerClass === 'document'}
            <div class="grid-2">
              <label class="field"><span>Paper size</span>
                <select class="select" value={paperPreset} onchange={(e) => changePaperPreset(e.currentTarget.value)}>
                  <option value="A4">A4</option><option value="A5">A5</option><option value="Letter">Letter</option><option value="custom">Custom</option>
                </select>
              </label>
              <label class="field"><span>Orientation</span>
                <select class="select" bind:value={paperOrientation}><option value="auto">Auto</option><option value="portrait">Portrait</option><option value="landscape">Landscape</option></select>
              </label>
            </div>
            {#if paperPreset === 'custom'}
              <div class="grid-2">
                <label class="field"><span>Paper width (mm)</span><input class="input" type="number" min="10" step="0.1" bind:value={paperWidthMm} /></label>
                <label class="field"><span>Paper height (mm)</span><input class="input" type="number" min="10" step="0.1" bind:value={paperHeightMm} /></label>
              </div>
            {/if}
            <div class="grid-4">
              <label class="field"><span>Margin top</span><input class="input" type="number" min="0" step="0.1" bind:value={marginTop} /></label>
              <label class="field"><span>Margin right</span><input class="input" type="number" min="0" step="0.1" bind:value={marginRight} /></label>
              <label class="field"><span>Margin bottom</span><input class="input" type="number" min="0" step="0.1" bind:value={marginBottom} /></label>
              <label class="field"><span>Margin left</span><input class="input" type="number" min="0" step="0.1" bind:value={marginLeft} /></label>
            </div>
          {:else if printerClass === 'pos'}
            <div class="grid-2">
              <label class="field"><span>Paper width</span>
                <select class="select" bind:value={posPaperWidth}><option value={58}>58 mm</option><option value={80}>80 mm</option></select>
              </label>
              <label class="checkbox" style="margin-top:22px"><input type="checkbox" bind:checked={posCut} /> Cut after print</label>
            </div>
          {/if}
        {/if}
        <label class="field"><span>{form.protocol === 'sidecar' ? 'Target address (passed to sidecar)' : 'Address'}</span><input class="input mono" bind:value={form.address} placeholder="192.168.1.50:9100 or usb:/dev/usb/lp0" /></label>
        {#if form.protocol === 'sidecar'}
          <label class="field"><span>Protocol config (JSON)</span>
            <textarea class="textarea mono" rows="6" bind:value={protocolConfigText} placeholder={'{\n  "url": "http://127.0.0.1:18800/print",\n  "pack": "escpos-receipt",\n  "target": "usb:/dev/usb/lp0",\n  "timeoutSeconds": 20\n}'}></textarea>
          </label>
          <p class="small muted" style="margin:-4px 0 0">Sidecar protocol requires an agent. The sidecar receives a neutral PNG or SVG plus printer metadata; it owns device encoding and transport. A4/A5 client-side rendering follows this feature flag.</p>
        {/if}
        <label class="field">
          <span>Print route</span>
          <select class="select" bind:value={form.agentId}>
            {#if form.protocol !== 'sidecar'}<option value="">Direct from server</option>{/if}
            {#each agents.filter((a) => a.status !== 'revoked') as agent}
              <option value={agent.id}>Via agent: {agent.name}</option>
            {/each}
          </select>
        </label>
        {#if form.agentId}
          <p class="small muted" style="margin:-4px 0 0">Address is the local device on the agent, e.g. <span class="mono">usb:/dev/usb/lp0</span>, <span class="mono">spool:Printer</span> or <span class="mono">192.168.1.60:9100</span>.</p>
        {/if}
        <label class="field"><span>Department</span>
          <select class="select" bind:value={form.folderId}>
            <option value="">Unassigned / all departments</option>
            {#each folders as folder}<option value={folder.id}>{folder.name}</option>{/each}
          </select>
        </label>
        <div class="grid-2">
          <label class="field"><span>Operating start</span><input class="input" type="time" bind:value={form.operatingStart} /></label>
          <label class="field"><span>Operating end</span><input class="input" type="time" bind:value={form.operatingEnd} /></label>
        </div>
        <div class="field">
          <span>Operating days</span>
          <div class="weekday-row">
            {#each weekdayOptions as day}
              <label class="weekday-chip" class:active={form.operatingDays.includes(day.value)}>
                <input type="checkbox" checked={form.operatingDays.includes(day.value)} onchange={() => togglePrinterDay(day.value)} />
                {day.label}
              </label>
            {/each}
          </div>
        </div>
        <label class="checkbox"><input type="checkbox" bind:checked={form.failureAlerts} /> Send print failure alerts during operating hours</label>
        <div class="grid-2">
          <label class="field"><span>DPI</span>
            <select class="select" value={form.protocol === 'sidecar' && (showCustomPrinterDpi || ![203, 300, 600].includes(form.dpi)) ? 'custom' : String(form.dpi)} onchange={(e) => {
              const value = e.currentTarget.value
              if (value === 'custom') {
                showCustomPrinterDpi = true
              } else {
                showCustomPrinterDpi = false
                form.dpi = Number(value)
              }
            }}>
              {#if ![203, 300, 600].includes(form.dpi) && (form.protocol !== 'sidecar' || !showCustomPrinterDpi)}<option value={String(form.dpi)} disabled>{form.dpi} dpi (legacy)</option>{/if}
              <option value="203">203 dpi</option>
              <option value="300">300 dpi</option>
              <option value="600">600 dpi</option>
              {#if form.protocol === 'sidecar'}<option value="custom">Custom…</option>{/if}
            </select>
            {#if form.protocol === 'sidecar' && (showCustomPrinterDpi || ![203, 300, 600].includes(form.dpi))}
              <input class="input" style="margin-top:6px" type="number" min="72" max="1200" value={form.dpi} onchange={(e) => (form.dpi = Math.max(72, Math.min(1200, Number(e.currentTarget.value) || 203)))} placeholder="Custom DPI 72–1200" />
            {/if}
          </label>
          {#if labelSettingsVisible}
            <label class="field"><span>Media type</span>
              <select class="select" bind:value={form.mediaType}>
                <option value="gap">Gap</option><option value="blackmark">Black mark</option><option value="continuous">Continuous</option>
              </select>
            </label>
          {/if}
        </div>
        {#if labelSettingsVisible}
          <div class="grid-2">
            <label class="field"><span>Darkness</span><input class="input" type="number" bind:value={form.darkness} /></label>
            <label class="field"><span>Speed</span><input class="input" type="number" bind:value={form.speed} /></label>
          </div>
        {/if}
        <div class="grid-2">
          <label class="field"><span>Retry limit</span><input class="input" type="number" min="0" max="10" bind:value={form.retryLimit} /></label>
          <label class="field"><span>Retry delay (seconds)</span><input class="input" type="number" min="0" max="3600" bind:value={form.retryDelaySeconds} /></label>
        </div>
        {#if labelSettingsVisible}
          <div class="grid-2">
            <label class="field"><span>Gap (mm)</span><input class="input" type="number" step="0.1" bind:value={form.gapMm} /></label>
            <label class="field"><span>Offset X / Y (mm)</span>
              <div class="row">
                <input class="input" type="number" step="0.1" bind:value={form.offsetXMm} />
                <input class="input" type="number" step="0.1" bind:value={form.offsetYMm} />
              </div>
            </label>
          </div>
        {/if}
        <label class="checkbox"><input type="checkbox" bind:checked={form.enabled} /> Enabled</label>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (editorOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={savingPrinter}>{savingPrinter ? 'Saving…' : 'Save printer'}</button>
      </footer>
    </form>
  </div>
{/if}

{#if detailOpen && detailJob}
  <div class="modal-backdrop" use:dismissable={closeJob}>
    <div class="modal job-modal">
      <header class="modal-head">
        <div>
          <h2>Job {detailJob.id}</h2>
          <p class="muted small" style="margin:4px 0 0">
            {detailJob.templateName || detailJob.templateId} · v{detailJob.templateVersion}
          </p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={closeJob}>×</button>
      </header>
      <div class="modal-body">
        {#if detailError}<div class="error-box">{detailError}</div>{/if}
        <div class="grid-2">
          <div class="panel panel-pad">
            <div class="spread"><span class="muted small">Status</span><span class="status-pill {detailJob.status}">{detailJob.status}</span></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Printer</span><strong>{detailJob.printerName}</strong></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Address</span><span class="mono small">{detailJob.printerAddress}</span></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Copies</span><strong>{detailJob.copies}</strong></div>
            {#if detailJob.attempts}
              <div class="spread" style="margin-top:8px"><span class="muted small">Attempts</span><strong>{detailJob.attempts}</strong></div>
            {/if}
          </div>
          <div class="panel panel-pad">
            <div class="spread"><span class="muted small">Source</span><strong>{detailJob.source || 'manual'}</strong></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Bytes</span><strong>{detailJob.bytes || '—'}</strong></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Started</span><span class="small">{formatDate(detailJob.startedAt)}</span></div>
            <div class="spread" style="margin-top:8px"><span class="muted small">Completed</span><span class="small">{formatDate(detailJob.completedAt)}</span></div>
          </div>
        </div>
        {#if detailJob.payloadSha256}
          <p class="small muted mono" style="margin:10px 0 0;word-break:break-all">SHA-256 {detailJob.payloadSha256}</p>
        {/if}
        {#if detailJob.error}<div class="error-box" style="margin-top:10px">{detailJob.error}</div>{/if}

        <h3 style="margin:16px 0 8px">Events</h3>
        <div class="event-timeline">
          {#each detailEvents as event}
            <div class="event-row">
              <span class="status-pill {event.status}">{event.status}</span>
              <span class="grow">{event.message || event.status}</span>
              <span class="small muted">{formatDate(event.at)}</span>
            </div>
          {/each}
        </div>

        <div class="spread" style="margin:16px 0 8px">
          <h3 style="margin:0">Payload</h3>
          <button class="btn" onclick={downloadPayload} disabled={!detailPayload}>Download payload</button>
        </div>
        {#if detailBusy}
          <div class="empty" style="padding:18px">Rendering payload…</div>
        {:else if detailPayload}
          <pre class="payload-box">{detailPayload.slice(0, 2400)}{detailPayload.length > 2400 ? '\n…' : ''}</pre>
        {/if}
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={closeJob}>Close</button>
        {#if canReprint && !detailJob.batchId && ['sent','failed','cancelled'].includes(detailJob.status)}
          <button type="button" class="btn primary" onclick={reprintJob}>Reprint job</button>
        {/if}
      </footer>
    </div>
  </div>
{/if}

{#if agentModalOpen}
  <div class="modal-backdrop" use:dismissable={() => { agentModalOpen = false; agentToken = ''; agentConfig = null }}>
    <div class="modal">
      <header class="modal-head">
        <div>
          <h2>{agentEditing ? 'Edit agent' : 'New agent'}</h2>
          <p class="muted small" style="margin:4px 0 0">{agentEditing ? 'Update department and offline alert operating hours.' : 'Token is shown once. Store it in the agent config with 0600 permissions.'}</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => { agentModalOpen = false; agentToken = ''; agentConfig = null }}>×</button>
      </header>
      {#if agentToken}
        <div class="modal-body">
          <div class="notice-box">
            <strong>Agent token</strong>
            <pre class="token-box">{agentToken}</pre>
            <div style="display:flex;gap:8px;flex-wrap:wrap">
              <button type="button" class="btn" onclick={copyAgentToken}>Copy token</button>
              <button type="button" class="btn primary" onclick={downloadAgentConfig} disabled={!agentConfig}>Download config</button>
            </div>
          </div>
          <p class="small muted">Download <code>agent-config.json</code> and pass it to the Windows/RPM installer. The Caddy CA is included when configured.</p>
          <pre class="payload-box">{agentConfigPreview()}</pre>
        </div>
        <footer class="modal-foot">
          <button type="button" class="btn primary" onclick={() => { agentModalOpen = false; agentToken = ''; agentConfig = null }}>Done</button>
        </footer>
      {:else}
        <form onsubmit={saveAgent}>
          <div class="modal-body">
            {#if agentError}<div class="error-box">{agentError}</div>{/if}
            <label class="field"><span>Name</span><input class="input" bind:value={agentForm.name} placeholder="Line 1 print host" /></label>
            <div class="grid-2">
              <label class="field"><span>Site</span><input class="input" bind:value={agentForm.siteId} placeholder="Factory A" /></label>
              <label class="field"><span>Platform</span>
                <select class="select" bind:value={agentForm.platform}>
                  <option value="windows">Windows</option>
                  <option value="linux">Linux</option>
                </select>
              </label>
            </div>
            <label class="field"><span>Department</span>
              <select class="select" bind:value={agentForm.folderId}>
                <option value="">Unassigned / all departments</option>
                {#each folders as folder}<option value={folder.id}>{folder.name}</option>{/each}
              </select>
            </label>
            <div class="grid-2">
              <label class="field"><span>Operating start</span><input class="input" type="time" bind:value={agentForm.operatingStart} /></label>
              <label class="field"><span>Operating end</span><input class="input" type="time" bind:value={agentForm.operatingEnd} /></label>
            </div>
            <div class="field">
              <span>Operating days</span>
              <div class="weekday-row">
                {#each weekdayOptions as day}
                  <label class="weekday-chip" class:active={agentForm.operatingDays.includes(day.value)}>
                    <input type="checkbox" checked={agentForm.operatingDays.includes(day.value)} onchange={() => toggleAgentDay(day.value)} />
                    {day.label}
                  </label>
                {/each}
              </div>
            </div>
            <label class="field"><span>Heartbeat interval (seconds)</span><input class="input" type="number" min="5" max="300" bind:value={agentForm.heartbeatSeconds} /></label>
            <label class="checkbox"><input type="checkbox" bind:checked={agentForm.offlineAlerts} /> Send offline alerts during operating hours</label>
          </div>
          <footer class="modal-foot">
            <button type="button" class="btn" onclick={() => (agentModalOpen = false)}>Cancel</button>
            <button class="btn primary" type="submit" disabled={savingAgent}>{savingAgent ? 'Creating…' : 'Create agent'}</button>
          </footer>
        </form>
      {/if}
    </div>
  </div>
{/if}

{#if scheduleEditorOpen}
  <div class="modal-backdrop" use:dismissable={() => (scheduleEditorOpen = false)}>
    <form class="modal" onsubmit={saveSchedule}>
      <header class="modal-head">
        <div>
          <h2>{editingSchedule ? 'Edit schedule' : 'New schedule'}</h2>
          <p class="muted small" style="margin:4px 0 0">The server queues jobs even when nobody is signed in.</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => (scheduleEditorOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if scheduleError}<div class="error-box">{scheduleError}</div>{/if}
        <label class="field"><span>Name</span><input class="input" bind:value={scheduleForm.name} placeholder="Morning shift labels" /></label>
        <label class="field">
          <span>Print profile (optional)</span>
          <select class="select" value={scheduleForm.profileId} onchange={(e) => changeScheduleProfile(e.currentTarget.value)}>
            <option value="">Custom schedule — choose template, printer and data source below</option>
            {#each profiles.filter((item) => item.enabled) as profile}<option value={profile.id}>{profile.name} · {profile.connectorName} · {profile.printerName}</option>{/each}
          </select>
        </label>
        {#if scheduleProfile}
          <div class="schedule-profile-box">
            <div class="spread">
              <strong>{scheduleProfile.name}</strong>
              <span class="badge role">Profile</span>
            </div>
            <div class="schedule-profile-grid">
              <div><span class="small muted">Data source</span><strong>{scheduleProfile.connectorName}</strong></div>
              <div><span class="small muted">Template</span><strong>{scheduleProfile.templateName}</strong></div>
              <div><span class="small muted">Printer</span><strong>{scheduleProfile.printerName}</strong></div>
              <div><span class="small muted">Output</span><strong>{scheduleProfile.mode === 'first_row' ? 'First row only' : 'One label per row'} · {scheduleProfile.copies} cop{scheduleProfile.copies === 1 ? 'y' : 'ies'}</strong></div>
            </div>
            <p class="small muted" style="margin:8px 0 0">Profile changes apply to this schedule automatically. Edit the profile in Print → Profiles.</p>
          </div>
        {:else}
          <div class="grid-2">
            <label class="field">
              <span>Template (published)</span>
              <select class="select" bind:value={scheduleForm.templateId}>
                {#each templates as tpl}<option value={tpl.id}>{tpl.name} · v{tpl.latestVersion}</option>{/each}
              </select>
            </label>
            <label class="field">
              <span>Printer</span>
              <select class="select" bind:value={scheduleForm.printerId}>
                {#each enabledPrinters as printer}<option value={printer.id}>{printer.name}</option>{/each}
              </select>
            </label>
          </div>
          <label class="field">
            <span>Data source (optional)</span>
            <select class="select" value={scheduleForm.connectorId} onchange={(e) => changeScheduleConnector(e.currentTarget.value)}>
              <option value="">No data source — static template</option>
              {#each connectors as connector}<option value={connector.id}>{connector.name}</option>{/each}
            </select>
          </label>
          {#if scheduleForm.connectorId}
            <div class="schedule-data-box">
              <div class="grid-2">
                <label class="field"><span>Rows per run</span><input class="input" type="number" min="1" max="5000" bind:value={scheduleForm.rowLimit} /></label>
                <div class="field"><span>Behavior</span><p class="small muted" style="margin:6px 0 0">One label per query row; templates use the column names as tokens.</p></div>
              </div>
              <label class="field">
                <span>SQL query</span>
                <textarea class="textarea mono" rows="5" bind:value={scheduleForm.query} placeholder="SELECT ... WHERE sku = :sku"></textarea>
              </label>
              {#if scheduleParamNames.length > 0}
                <div class="filter-grid">
                  {#each scheduleParamNames as name}
                    <label class="field"><span class="mono">:{name}</span><input class="input" bind:value={scheduleForm.params[name]} placeholder="Filter value" /></label>
                  {/each}
                </div>
              {/if}
            </div>
          {:else}
            <p class="small muted" style="margin:-2px 0 10px">Without a data source the template prints as-is; tokens stay empty.</p>
          {/if}
        {/if}
        <div class="grid-2">
          <label class="field">
            <span>Repeat</span>
            <select class="select" bind:value={scheduleForm.scheduleType}>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="interval">Interval</option>
            </select>
          </label>
          {#if !scheduleProfile}
            <label class="field"><span>Copies</span><input class="input" type="number" min="1" max="99" bind:value={scheduleForm.copies} /></label>
          {/if}
        </div>
        {#if scheduleForm.scheduleType === 'daily' || scheduleForm.scheduleType === 'weekly'}
          <label class="field"><span>Time of day</span><input class="input" type="time" bind:value={scheduleForm.timeOfDay} /></label>
        {/if}
        {#if scheduleForm.scheduleType === 'weekly'}
          <div class="field">
            <span>Weekdays</span>
            <div class="weekday-row">
              {#each weekdayOptions as day}
                <label class="weekday-chip" class:active={scheduleForm.weekdays.includes(day.value)}>
                  <input
                    type="checkbox"
                    checked={scheduleForm.weekdays.includes(day.value)}
                    onchange={(e) => toggleWeekday(day.value, e.currentTarget.checked)}
                  />
                  {day.label}
                </label>
              {/each}
            </div>
          </div>
        {/if}
        {#if scheduleForm.scheduleType === 'interval'}
          <label class="field"><span>Every N minutes</span><input class="input" type="number" min="5" max="10080" bind:value={scheduleForm.intervalMinutes} /></label>
        {/if}
        <label class="field">
          <span>Timezone</span>
          <input class="input" bind:value={scheduleForm.timezone} placeholder="Server local, e.g. Asia/Ho_Chi_Minh" />
        </label>
        {#if templates.length === 0 || enabledPrinters.length === 0}
          <p class="small danger-text">Need at least one published template and one enabled printer.</p>
        {/if}
        <label class="checkbox"><input type="checkbox" bind:checked={scheduleForm.enabled} /> Enabled</label>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (scheduleEditorOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={savingSchedule}>{savingSchedule ? 'Saving…' : 'Save schedule'}</button>
      </footer>
    </form>
  </div>
{/if}

<style>
  .print-form { margin-bottom: 12px; }
  .print-form-fields {
    display: grid; grid-template-columns: minmax(180px, 2fr) minmax(180px, 2fr) 100px auto;
    gap: 12px; align-items: end;
  }
  .queue-panel { overflow: hidden; }
  .cell-stack { display: flex; flex-direction: column; gap: 0.125rem; }
  .cell-stack span { color: var(--cds-text-secondary, #525252); font-size: 0.75rem; }
  .job-actions { display: flex; align-items: center; gap: 0.25rem; flex-wrap: wrap; }
  .danger-text { color: var(--cds-text-error, #da1e28); font-size: 0.75rem; }
  .queue-head { padding: 12px 14px; border-bottom: 1px solid var(--line); }
  .table-wrap { overflow-x: auto; }
  .data-table { width: 100%; border-collapse: collapse; font-size: 0.875rem; }
  .data-table th {
    text-align: left; font-size: 0.75rem; font-weight: 600; letter-spacing: 0; text-transform: none;
    color: #161616; padding: 0.75rem 1rem; background: #e0e0e0; border-bottom: 1px solid #e0e0e0;
  }
  .data-table td { padding: 0.75rem 1rem; border-bottom: 1px solid #e0e0e0; vertical-align: middle; }
  .data-table tr:last-child td { border-bottom: 0; }
  .danger-text { color: #a2191f; font-size: 0.75rem; }
  .printer-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: 12px; }
  .printer-card { padding: 16px; display: flex; flex-direction: column; gap: 12px; height: 100%; }
  .printer-card > .row:last-child { margin-top: auto; justify-content: flex-end; }
  .printer-meta { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .printer-meta div { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .printer-meta strong { font-size: 13px; overflow: hidden; text-overflow: ellipsis; }
  .btn.active { border-color: #0f62fe; color: #0f62fe; background: #e8e8e8; }
  .schedule-profile-box { padding: 11px 12px; margin: 2px 0 10px; border: 1px solid #e0e0e0; border-radius: 0; background: #f4f4f4; }
  .schedule-profile-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 14px; margin-top: 8px; }
  .schedule-profile-grid div { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .schedule-profile-grid strong { font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .schedule-data-box { padding: 10px 12px; margin: 2px 0 10px; border: 1px solid #e0e0e0; border-radius: 0; background: #f4f4f4; }
  .schedule-data-box .field { margin-bottom: 8px; }
  .schedule-data-box .field:last-child { margin-bottom: 0; }
  .filter-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 8px; }
  .grid-4 { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
  @media (max-width: 900px) { .grid-4 { grid-template-columns: 1fr 1fr; } }
  .schedule-actions, .agent-actions { gap: 5px; flex-wrap: nowrap; justify-content: flex-end; }
  .schedule-actions .btn, .agent-actions .btn { padding: 5px 8px; font-size: 11px; white-space: nowrap; }
  .weekday-row { display: flex; gap: 6px; flex-wrap: wrap; }
  .weekday-chip {
    display: inline-flex; align-items: center; gap: 5px; border: 1px solid var(--line);
    border-radius: 999px; padding: 5px 9px; font-size: 12px; cursor: pointer; background: #fff;
  }
  .weekday-chip.active { border-color: #0f62fe; color: #0f62fe; background: #e8e8e8; }
  .weekday-chip input { margin: 0; }
  .batch-form-grid {
    display: grid; grid-template-columns: minmax(180px, 2fr) minmax(160px, 1.5fr) 120px minmax(200px, 2fr) minmax(160px, 1.5fr) auto;
    gap: 12px; align-items: end;
  }
  .progress-line { display: flex; align-items: center; gap: 8px; }
  .progress-track { flex: 1; height: 6px; background: #e0e0e0; border-radius: 0; overflow: hidden; }
  .progress-fill { height: 100%; background: var(--brand); transition: width 200ms ease; }
  .token-box {
    background: #161616; color: #f4f4f4; padding: 10px; border-radius: 0;
    overflow: auto; font-size: 11px; margin: 8px 0; white-space: pre-wrap; word-break: break-all;
  }
  .job-modal { width: min(780px, 100%); }
  .event-timeline { display: flex; flex-direction: column; gap: 6px; }
  .event-row {
    display: flex; align-items: center; gap: 9px; padding: 7px 9px;
    border: 1px solid var(--line); border-radius: 8px; font-size: 13px;
  }
  .payload-box {
    max-height: 220px; overflow: auto; background: #0f172a; color: #d1fae5;
    border-radius: 10px; padding: 12px; font-size: 11px; line-height: 1.45;
    white-space: pre-wrap; word-break: break-all; margin: 0;
  }
  @media (max-width: 1100px) {
    .batch-form-grid { grid-template-columns: 1fr 1fr; }
  }
  @media (max-width: 900px) {
    .print-form-fields { grid-template-columns: 1fr 1fr; }
  }
  @media (max-width: 600px) {
    .print-form-fields { grid-template-columns: 1fr; }
  }
</style>
