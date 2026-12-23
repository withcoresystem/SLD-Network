<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import type { Connector, EditorDoc, Printer, TemplateDoc, TemplateSummary, TemplateVersion, User } from '../lib/types'
  import KonvaEditor from './KonvaEditor.svelte'
  import Icon from './Icon.svelte'
  import { pushToast } from '../lib/toast'
  import { BARCODE_DEFS, DEFAULT_BARCODE_IDS } from '../lib/barcodes'
  import {
    MAX_PAGES,
    applyPageSettings,
    createBlankPage,
    duplicatePageData,
    editorDocForPage,
    effectivePageSettings,
    hasPageOverrides,
    mergePageEdit,
    normalizeTemplateDoc,
    pageLabel,
    pageOverrideLines,
    pageSettingsSnapshot,
  } from '../lib/pages'

  let { templateId, permissions = [], user, onlogout, onback }: {
    templateId: string
    permissions?: string[]
    user?: User
    onlogout?: () => void
    onback: () => void
  } = $props()

  interface PrinterProfileLocal {
    id: string
    name?: string
    protocol?: string
    mode?: string
    address?: string
    dpi?: number
    widthMm?: number
    heightMm?: number
    darkness?: number
    speed?: number
  }

  interface TablerIcon {
    id: string
    category?: string
    tags?: string[]
    body: string
  }
  interface TablerCatalog {
    version: string
    outline: TablerIcon[]
    filled: TablerIcon[]
  }
  interface OpenMonoIcon {
    id: string
    name: string
    category: string
    code: string
    char: string
  }
  interface OpenMonoCharacter {
    code: string
    name: string
    block: string
    char: string
  }
  interface OpenMonoCatalog {
    version: string
    nerdFontsVersion: string
    categories: string[]
    icons: OpenMonoIcon[]
    characters: OpenMonoCharacter[]
  }

  const MULTIPAGE_SETTING_KEY = 'sld.multiPage'
  const BARCODE_SETTINGS_KEY = 'sld.enabledBarcodes'

  let template = $state<TemplateSummary | null>(null)
  let doc = $state<TemplateDoc | null>(null)
  let activePageIndex = $state(0)
  let editorKey = $state(0)
  let pendingFocusElementId = $state('')
  let revision = $state(0)
  let baseVersion = $state(0)
  let loading = $state(true)
  let error = $state('')
  let status = $state('')
  let saveState = $state<'idle' | 'dirty' | 'saving' | 'saved'>('idle')
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let pendingThumbnail = $state('')
  let thumbnailUploading = $state(false)

  const editorDoc = $derived(doc ? editorDocForPage(doc, activePageIndex) : null)
  const pageSummaries = $derived(doc ? doc.pages.map((page, index) => ({ id: page.id, name: pageLabel(page, index), overridden: hasPageOverrides(page) })) : [])
  const pageEditorEntries = $derived.by(() => {
    if (!doc) return []
    const current = doc
    return current.pages.map((page, index) => ({ index, name: pageLabel(page, index), doc: editorDocForPage(current, index) }))
  })

  let multiPageEnabled = $state(loadMultiPageSetting())
  let enabledBarcodes = $state<string[]>(loadEnabledBarcodes())

  let settingsOpen = $state(false)
  let pageSettingsOpen = $state(false)
  let pageSettingsDraft = $state({ override: false, name: '', widthMm: 150, heightMm: 100, dpi: 203, orientation: 'landscape' })

  let editorApi = $state<Record<string, (...args: any[]) => any> | null>(null)
  let editorCaps = $state({ canUndo: false, canRedo: false, hasSelection: false, canPaste: false })
  let leftPanelOpen = $state(true)
  let rightPanelOpen = $state(true)

  // Export / print.
  let exportOpen = $state(false)
  let exportFormat = $state<'pdf' | 'png' | 'svg' | 'jpeg'>('pdf')
  let exportPageScope = $state<'all' | 'current'>('all')
  let exportOrder = $state<'record' | 'page'>('record')
  let exportBusy = $state(false)
  let printOpen = $state(false)
  let printLoading = $state(false)
  let printBusy = $state(false)
  let printError = $state('')
  let printMessage = $state('')
  let printers = $state<Printer[]>([])
  let printConnectors = $state<Connector[]>([])
  let printPrinterId = $state('')
  let printConnectorId = $state('')
  let printCopies = $state(1)
  let printLimit = $state(100)
  let printQuery = $state('')
  const canPrint = $derived(permissions.includes('print.submit'))

  // Icons / Character / Settings catalogs.
  let iconsOpen = $state(false)
  let characterOpen = $state(false)
  let iconCatalog = $state<TablerCatalog | null>(null)
  let iconCatalogLoading = $state(false)
  let iconCatalogError = $state('')
  let iconSearch = $state('')
  let iconVariant = $state<'outline' | 'filled'>('outline')
  let iconLimit = $state(120)
  const iconResults = $derived.by(() => {
    if (!iconCatalog) return [] as TablerIcon[]
    const source = iconVariant === 'filled' ? iconCatalog.filled : iconCatalog.outline
    const terms = iconSearch.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!terms.length) return source
    return source.filter((icon) => {
      const haystack = `${icon.id} ${icon.category || ''} ${(icon.tags || []).join(' ')}`.toLowerCase()
      return terms.every((term) => haystack.includes(term))
    })
  })
  const visibleIcons = $derived(iconResults.slice(0, iconLimit))
  let characterTab = $state<'characters' | 'icons'>('characters')
  let characterSearch = $state('')
  let characterCategory = $state('all')
  let characterBlock = $state('all')
  let characterLimit = $state(120)
  let characterCatalog = $state<OpenMonoCatalog | null>(null)
  let characterLoading = $state(false)
  let characterError = $state('')
  const characterBlocks = $derived.by(() => {
    if (!characterCatalog) return [] as string[]
    return [...new Set(characterCatalog.characters.map((item) => item.block))].sort((a, b) => a.localeCompare(b))
  })
  const characterResults = $derived.by(() => {
    if (!characterCatalog) return [] as Array<OpenMonoIcon | OpenMonoCharacter>
    const terms = characterSearch.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (characterTab === 'icons') {
      return characterCatalog.icons.filter((item) => {
        if (characterCategory !== 'all' && item.category !== characterCategory) return false
        if (!terms.length) return true
        const haystack = `${item.id} ${item.name} ${item.category} ${item.code}`.toLowerCase()
        return terms.every((term) => haystack.includes(term))
      })
    }
    return characterCatalog.characters.filter((item) => {
      if (characterBlock !== 'all' && item.block !== characterBlock) return false
      if (!terms.length) return true
      const haystack = `${item.name} ${item.block} ${item.code}`.toLowerCase()
      return terms.every((term) => haystack.includes(term))
    })
  })
  const visibleCharacterResults = $derived(characterResults.slice(0, characterLimit))

  const appModalOpen = $derived(exportOpen || printOpen || settingsOpen || pageSettingsOpen || iconsOpen || characterOpen)
  const exportPageWarnings = $derived.by(() => doc ? pageWarningLines(selectedPageIndexList(exportPageScope), null) : [])
  const printWarnings = $derived.by(() => doc ? pageWarningLines(selectedPageIndexList(printPageScope), printers.find((item) => item.id === printPrinterId) || null) : [])
  let printPageScope = $state<'all' | 'current'>('all')

  function loadMultiPageSetting(): boolean {
    try {
      return typeof localStorage !== 'undefined' && localStorage.getItem(MULTIPAGE_SETTING_KEY) === '1'
    } catch {
      return false
    }
  }

  function loadEnabledBarcodes(): string[] {
    try {
      const raw = typeof localStorage !== 'undefined' ? localStorage.getItem(BARCODE_SETTINGS_KEY) : null
      if (raw) {
        const parsed = JSON.parse(raw) as unknown
        if (Array.isArray(parsed)) {
          const valid = new Set<string>(BARCODE_DEFS.map((def) => def.id))
          const list = parsed.filter((id): id is string => typeof id === 'string' && valid.has(id))
          if (list.length > 0) return list
        }
      }
    } catch {
      // Storage may be unavailable.
    }
    return [...DEFAULT_BARCODE_IDS]
  }

  function persistEnabledBarcodes(list: string[], message = ''): void {
    const valid = new Set<string>(BARCODE_DEFS.map((def) => def.id))
    const next = [...new Set(list.filter((id) => valid.has(id)))]
    if (next.length === 0) {
      status = 'Keep at least one barcode symbology enabled'
      return
    }
    enabledBarcodes = next
    try {
      localStorage.setItem(BARCODE_SETTINGS_KEY, JSON.stringify(next))
    } catch {}
    if (message) status = message
  }

  function toggleBarcodeSymbology(id: string): void {
    if (enabledBarcodes.includes(id)) {
      if (enabledBarcodes.length <= 1) {
        status = 'Keep at least one barcode symbology enabled'
        return
      }
      persistEnabledBarcodes(enabledBarcodes.filter((value) => value !== id), 'Barcode symbology hidden')
    } else {
      persistEnabledBarcodes([...enabledBarcodes, id], 'Barcode symbology shown')
    }
  }

  function useCommonBarcodes(): void {
    persistEnabledBarcodes([...DEFAULT_BARCODE_IDS], 'Showing common barcode symbologies only')
  }

  function enableAllBarcodes(): void {
    persistEnabledBarcodes(BARCODE_DEFS.map((def) => def.id), `Enabled all ${BARCODE_DEFS.length} barcode symbologies`)
  }

  function defaultDoc(name: string): TemplateDoc {
    return normalizeTemplateDoc({
      schemaVersion: 3,
      name,
      version: 1,
      size: { widthMm: 100, heightMm: 150 },
      dpi: 203,
      layout: {
        media: 'label',
        orientation: 'portrait',
        mediaWidthMm: 100,
        mediaHeightMm: 150,
        margin: { top: 0, right: 0, bottom: 0, left: 0 },
        columns: 1,
        rows: 1,
      },
      pages: [{ id: 'pg_page_1', name: 'Page 1', elements: [] }],
    })
  }

  function describeError(err: unknown): string {
    if (err instanceof ApiError) return err.message
    if (err instanceof TypeError && /fetch/i.test(err.message)) return 'Server connection lost. Check the server and try again.'
    return err instanceof Error ? err.message : String(err)
  }
  $effect(() => { if (error) pushToast('error', 'Designer error', error) })

  async function load() {
    loading = true
    error = ''
    try {
      template = await api.getTemplate(templateId)
      baseVersion = template.latestVersion
      try {
        const draft = await api.getDraft(templateId)
        revision = draft.revision
        baseVersion = draft.baseVersion
        doc = normalizeTemplateDoc(draft.content)
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) {
          if (template.latestVersion > 0) {
            const version = await api.getVersion(templateId, template.latestVersion)
            doc = normalizeTemplateDoc(version.content)
            revision = 0
            baseVersion = template.latestVersion
          } else {
            doc = defaultDoc(template.name)
            const draft = await api.saveDraft(templateId, doc, 0, template.latestVersion)
            revision = draft.revision
            baseVersion = draft.baseVersion
          }
        } else {
          throw err
        }
      }
      activePageIndex = Math.min(activePageIndex, Math.max(0, (doc?.pages.length || 1) - 1))
    } catch (err) {
      error = describeError(err)
    } finally {
      loading = false
    }
  }

  function scheduleSave() {
    saveState = 'dirty'
    if (saveTimer) clearTimeout(saveTimer)
    saveTimer = setTimeout(() => saveNow(), 900)
  }

  function onDocumentChange(next: EditorDoc) {
    if (!doc) return
    doc = mergePageEdit(doc, activePageIndex, next)
    scheduleSave()
  }

  function onThumbnail(dataUrl: string) {
    pendingThumbnail = dataUrl
    if (template && !template.thumbnailAssetId && saveState !== 'dirty' && saveState !== 'saving' && !thumbnailUploading) {
      void persistPendingThumbnail()
    }
  }

  async function persistPendingThumbnail(errorPrefix = 'Thumbnail upload failed'): Promise<void> {
    if (!template || !pendingThumbnail || thumbnailUploading) return
    thumbnailUploading = true
    const dataUrl = pendingThumbnail
    pendingThumbnail = ''
    try {
      const result = await api.uploadTemplateThumbnail(templateId, dataURLToBlob(dataUrl))
      if (template) template = { ...template, thumbnailAssetId: result.assetId }
    } catch (err) {
      error = `${errorPrefix}: ${describeError(err)}`
    } finally {
      thumbnailUploading = false
    }
  }

  async function saveNow(): Promise<boolean> {
    if (!template || !doc || template.status === 'archived') return false
    if (saveTimer) {
      clearTimeout(saveTimer)
      saveTimer = undefined
    }
    saveState = 'saving'
    error = ''
    try {
      const draft = await api.saveDraft(templateId, doc, revision, baseVersion)
      revision = draft.revision
      baseVersion = draft.baseVersion
      saveState = 'saved'
      await persistPendingThumbnail('Draft saved, but thumbnail upload failed')
      return true
    } catch (err) {
      saveState = 'dirty'
      error = describeError(err)
      return false
    }
  }

  async function openVersions() {
    if (!template) return
    versionsOpen = true
    versionsBusy = true
    versionError = ''
    try {
      versions = (await api.listVersions(templateId)).items
    } catch (err) {
      versionError = describeError(err)
    } finally {
      versionsBusy = false
    }
  }
  let versionsOpen = $state(false)
  let versionsBusy = $state(false)
  let versionError = $state('')
  let versions = $state<TemplateVersion[]>([])
  let restoring = $state(0)

  function closeVersions() {
    versionsOpen = false
    versionError = ''
  }

  async function restoreVersion(version: TemplateVersion) {
    if (!template) return
    if (!window.confirm(`Replace the current draft with v${version.version}?`)) return
    restoring = version.version
    versionError = ''
    try {
      const draft = await api.restoreVersion(templateId, version.version)
      doc = normalizeTemplateDoc(draft.content)
      activePageIndex = 0
      revision = draft.revision
      baseVersion = draft.baseVersion
      editorKey++
      saveState = 'saved'
      versionsOpen = false
    } catch (err) {
      versionError = describeError(err)
    } finally {
      restoring = 0
    }
  }

  function formatDate(value: string) {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  async function downloadDraft() {
    if (!(await saveNow())) return
    window.location.assign(api.exportURL(templateId, { draft: true }))
  }

  async function publish() {
    if (!template || !doc) return
    publishing = true
    error = ''
    try {
      if (!(await saveNow())) return
      const version = await api.publishDraft(templateId, 'Published from designer')
      template = { ...template, latestVersion: version.version, status: 'published', draftRevision: 0 }
      revision = 0
      baseVersion = version.version
      saveState = 'saved'
    } catch (err) {
      error = describeError(err)
    } finally {
      publishing = false
    }
  }
  let publishing = $state(false)

  async function openPrint() {
    printOpen = true
    printError = ''
    printMessage = ''
    printLoading = true
    try {
      const [printerList, connectorList] = await Promise.all([
        permissions.includes('printer.read') ? api.listPrinters() : Promise.resolve({ items: [] }),
        permissions.includes('connector.read') ? api.listConnectors() : Promise.resolve({ items: [] }),
      ])
      printers = printerList.items
      printConnectors = connectorList.items.filter((item) => item.status !== 'disabled')
      if (!printPrinterId && printers.length) printPrinterId = printers[0].id
      if (!printConnectorId && printConnectors.length) {
        printConnectorId = printConnectors[0].id
        printQuery = printConnectors[0].query || ''
      }
    } catch (err) {
      printError = describeError(err)
    } finally {
      printLoading = false
    }
  }

  function closePrint() {
    printOpen = false
    printError = ''
    printMessage = ''
  }

  function onPrintConnectorChange() {
    const connector = printConnectors.find((item) => item.id === printConnectorId)
    printQuery = connector?.query || ''
  }

  async function submitPrint() {
    if (!template || !doc || !printPrinterId) {
      printError = 'Choose a printer first.'
      return
    }
    printBusy = true
    printError = ''
    printMessage = ''
    try {
      if (!(await saveNow())) return
      if (printConnectorId) {
        const batch = await api.printConnector(printConnectorId, {
          templateId,
          printerId: printPrinterId,
          copies: printCopies,
          limit: printLimit,
          query: printQuery,
        })
        printMessage = `Batch ${batch.name} queued: ${batch.total} label(s).`
      } else {
        if (!template.latestVersion) {
          printError = 'Publish the template before using a direct print job, or choose a connector.'
          return
        }
        const job = await api.createPrintJob({
          templateId,
          version: template.latestVersion,
          printerId: printPrinterId,
          copies: printCopies,
        })
        printMessage = `Print job ${job.id} queued.`
      }
    } catch (err) {
      printError = describeError(err)
    } finally {
      printBusy = false
    }
  }

  // ---- Multi-page authoring ----
  function updatePage(index: number, mutator: (copy: TemplateDoc) => void) {
    if (!doc) return
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    mutator(copy)
    doc = copy
    scheduleSave()
  }

  function selectPage(index: number) {
    if (!doc) return
    const nextIndex = Math.max(0, Math.min(doc.pages.length - 1, index))
    if (nextIndex === activePageIndex) return
    activePageIndex = nextIndex
    editorKey += 1
    status = `Page ${nextIndex + 1}/${doc.pages.length}: ${pageLabel(doc.pages[nextIndex], nextIndex)}`
  }

  function focusPageElement(targetPage: number, elementId: string) {
    pendingFocusElementId = elementId
    if (targetPage === activePageIndex) {
      pendingFocusElementId = ''
      return
    }
    selectPage(targetPage)
  }

  function moveActivePage(delta: number) {
    if (!doc || !multiPageEnabled) return
    const from = activePageIndex
    const to = from + delta
    if (to < 0 || to >= doc.pages.length) return
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const [page] = copy.pages.splice(from, 1)
    copy.pages.splice(to, 0, page)
    doc = copy
    activePageIndex = to
    editorKey += 1
    status = `Moved ${pageLabel(page, to)} to position ${to + 1}`
    scheduleSave()
  }

  function addPage() {
    if (!doc || !multiPageEnabled) return
    if (doc.pages.length >= MAX_PAGES) {
      status = `Page limit reached (${MAX_PAGES})`
      return
    }
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const page = createBlankPage(copy)
    copy.pages.splice(activePageIndex + 1, 0, page)
    doc = copy
    activePageIndex = activePageIndex + 1
    editorKey += 1
    status = `Added ${page.name}`
    scheduleSave()
  }

  function duplicateActivePage() {
    if (!doc || !multiPageEnabled) return
    if (doc.pages.length >= MAX_PAGES) {
      status = `Page limit reached (${MAX_PAGES})`
      return
    }
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const page = duplicatePageData(copy, activePageIndex)
    copy.pages.splice(activePageIndex + 1, 0, page)
    doc = copy
    activePageIndex = activePageIndex + 1
    editorKey += 1
    status = `Duplicated page as ${page.name}`
    scheduleSave()
  }

  function deleteActivePage() {
    if (!doc || !multiPageEnabled) return
    if (doc.pages.length <= 1) return
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const removed = copy.pages[activePageIndex]
    copy.pages.splice(activePageIndex, 1)
    doc = copy
    activePageIndex = Math.max(0, Math.min(copy.pages.length - 1, activePageIndex))
    editorKey += 1
    status = `Deleted ${pageLabel(removed, activePageIndex)}`
    scheduleSave()
  }

  function renamePage(index: number, name: string) {
    const nextName = name.trim()
    if (!nextName || !doc?.pages[index]) return
    updatePage(index, (copy) => {
      copy.pages[index].name = nextName
    })
    status = `Renamed page to ${nextName}`
  }

  function openPageSettings() {
    if (!doc || !multiPageEnabled) return
    pageSettingsDraft = pageSettingsSnapshot(doc, activePageIndex)
    pageSettingsOpen = true
  }

  function savePageSettings() {
    if (!doc) return
    const draft = { ...pageSettingsDraft }
    const updatedDoc = applyPageSettings(doc, activePageIndex, draft)
    doc = updatedDoc
    pageSettingsOpen = false
    editorKey += 1
    status = `Updated page ${pageLabel(updatedDoc.pages[activePageIndex], activePageIndex)}`
    scheduleSave()
  }

  function toggleMultiPage(enabled: boolean) {
    multiPageEnabled = enabled
    try {
      if (enabled) localStorage.setItem(MULTIPAGE_SETTING_KEY, '1')
      else localStorage.removeItem(MULTIPAGE_SETTING_KEY)
    } catch {}
    if (!enabled && (doc?.pages.length || 0) > 1) {
      status = 'Multi-page authoring off; existing multi-page template pages are preserved.'
    } else {
      status = enabled ? 'Multi-page templates enabled' : 'Multi-page templates disabled'
    }
  }

  // ---- Page warnings and export ----
  function selectedPageIndexList(scope: 'all' | 'current'): number[] {
    if (!doc) return [0]
    if (scope === 'current' || doc.pages.length <= 1) return [Math.max(0, Math.min(doc.pages.length - 1, activePageIndex))]
    return doc.pages.map((_, index) => index)
  }

  function pageWarningLines(indices: number[], printer: PrinterProfileLocal | null): string[] {
    const current = doc
    if (!current || !indices.length) return []
    const lines: string[] = []
    const overrides = pageOverrideLines(current)
    if (overrides.length) lines.push(`Page overrides: ${overrides.join('; ')}`)
    if (indices.length > 1) {
      const first = effectivePageSettings(current, current.pages[indices[0]])
      const differs = indices.some((index) => {
        const settings = effectivePageSettings(current, current.pages[index])
        return JSON.stringify(first.size) !== JSON.stringify(settings.size) ||
          first.dpi !== settings.dpi ||
          JSON.stringify(first.layout) !== JSON.stringify(settings.layout)
      })
      if (differs) lines.push('Selected pages differ in size, DPI or layout; PDF export supports mixed page sizes.')
    }
    if (printer) {
      for (const index of indices) {
        const settings = effectivePageSettings(current, current.pages[index])
        if (printer.dpi && Number(printer.dpi) !== settings.dpi) {
          lines.push(`${pageLabel(current.pages[index], index)} uses ${settings.dpi} dpi but printer profile is ${printer.dpi} dpi.`)
        }
      }
    }
    return [...new Set(lines)]
  }

  function downloadBlob(blob: Blob, filename: string) {
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.append(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  async function runExport() {
    if (!doc) return
    exportBusy = true
    status = 'Exporting design report…'
    try {
      const pages = doc.pages.length > 1 ? selectedPageIndexList(exportPageScope) : undefined
      const result = await api.exportMedia(templateId, doc, null, exportFormat, 0, 0, {
        pages,
        order: exportOrder,
        baseName: doc.name || 'label',
      })
      downloadBlob(result.blob, result.filename)
      status = `Exported design report as ${exportFormat.toUpperCase()}`
      exportOpen = false
    } catch (err) {
      error = `Export failed: ${err instanceof Error ? err.message : String(err)}`
    } finally {
      exportBusy = false
    }
  }

  // ---- Icons / Character ----
  async function ensureIconCatalog(): Promise<void> {
    if (iconCatalog || iconCatalogLoading) return
    iconCatalogLoading = true
    iconCatalogError = ''
    try {
      const response = await fetch('/tabler-icons/catalog.json', { cache: 'no-cache' })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = (await response.json()) as TablerCatalog
      if (!Array.isArray(data.outline) || !Array.isArray(data.filled)) throw new Error('invalid icon catalog')
      iconCatalog = data
    } catch (err) {
      iconCatalogError = `Could not load Tabler Icons catalog: ${err instanceof Error ? err.message : String(err)}`
    } finally {
      iconCatalogLoading = false
    }
  }

  function openIconsDialog(): void {
    iconsOpen = true
    iconLimit = 120
    void ensureIconCatalog()
  }

  function iconSvg(icon: TablerIcon, variant: 'outline' | 'filled', color: string): string {
    const attrs = variant === 'filled'
      ? `fill="${color}"`
      : `fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
    return `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" ${attrs}>${icon.body}</svg>`
  }

  function utf8Base64(text: string): string {
    const bytes = new TextEncoder().encode(text)
    let binary = ''
    for (let index = 0; index < bytes.length; index += 1) binary += String.fromCharCode(bytes[index])
    return btoa(binary)
  }

  function iconDataUrl(icon: TablerIcon): string {
    return `data:image/svg+xml;base64,${utf8Base64(iconSvg(icon, iconVariant, '#111827'))}`
  }

  function insertIcon(icon: TablerIcon): void {
    editorApi?.insertSvgIcon?.(icon.id, iconDataUrl(icon))
    iconsOpen = false
    status = `Inserted icon ${icon.id}`
  }

  async function ensureCharacterCatalog(): Promise<void> {
    if (characterCatalog || characterLoading) return
    characterLoading = true
    characterError = ''
    try {
      const response = await fetch('/openmono-nerd/catalog.json', { cache: 'no-cache' })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = (await response.json()) as OpenMonoCatalog
      if (!Array.isArray(data.icons) || !Array.isArray(data.characters)) throw new Error('invalid character catalog')
      characterCatalog = data
    } catch (err) {
      characterError = `Could not load OpenMono Nerd catalog: ${err instanceof Error ? err.message : String(err)}`
    } finally {
      characterLoading = false
    }
  }

  function openCharacterDialog(): void {
    characterOpen = true
    characterLimit = 120
    void ensureCharacterCatalog()
    if (typeof document !== 'undefined' && document.fonts) {
      void Promise.all([
        document.fonts.load('16px "OpenMono Nerd"'),
        document.fonts.load('bold 16px "OpenMono Nerd"'),
        document.fonts.load('italic 16px "OpenMono Nerd"'),
        document.fonts.load('bold italic 16px "OpenMono Nerd"'),
      ]).catch(() => {})
    }
  }

  function insertCharacterItem(item: OpenMonoIcon | OpenMonoCharacter): void {
    const name = 'id' in item ? item.id : (item.name || `U+${item.code}`)
    editorApi?.insertCharacter?.(item.char, name, 'OpenMono Nerd')
    characterOpen = false
    status = `Inserted character ${name} (U+${item.code.toUpperCase()})`
  }

  function handleAppKeydown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return
    const closers: Array<[boolean, () => void]> = [
      [pageSettingsOpen, () => { pageSettingsOpen = false }],
      [settingsOpen, () => { settingsOpen = false }],
      [iconsOpen, () => { iconsOpen = false }],
      [characterOpen, () => { characterOpen = false }],
      [exportOpen, () => { exportOpen = false }],
      [printOpen, () => closePrint()],
      [versionsOpen, () => closeVersions()],
    ]
    const found = closers.find(([open]) => open)
    if (!found) return
    event.preventDefault()
    found[1]()
  }

  function dataURLToBlob(dataUrl: string): Blob {
    const comma = dataUrl.indexOf(',')
    const meta = dataUrl.slice(0, comma)
    const raw = dataUrl.slice(comma + 1)
    const mime = meta.match(/data:([^;]+)/)?.[1] || 'image/png'
    const binary = atob(raw)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return new Blob([bytes], { type: mime })
  }

  onMount(load)
</script>

<svelte:window onkeydown={handleAppKeydown} />

<div class="app-shell designer-shell-root" style="grid-template-columns:minmax(0,1fr)">
  <main class="main">
    <header class="topbar">
      <div class="row">
        <button class="icon-btn" onclick={onback} title="Back to templates">←</button>
        <div>
          <h2>{template?.name || 'Designer'}</h2>
          <span class="small muted">
            {#if template}
              {template.status} · {template.latestVersion ? `v${template.latestVersion}` : 'draft'} · r{revision || '—'}
              {#if doc} · {editorDoc?.size.widthMm || 0} × {editorDoc?.size.heightMm || 0} mm · {editorDoc?.dpi || 203} dpi{#if doc.pages.length > 1} · {doc.pages.length} pages{/if}{/if}
            {:else}
              Loading…
            {/if}
          </span>
        </div>
      </div>
      <div class="row top-actions">
        <span class="save-state {saveState}">
          {#if saveState === 'saving'}Saving…{:else if saveState === 'saved'}Saved{:else if saveState === 'dirty'}Unsaved changes{:else}Ready{/if}
        </span>
        <button class="btn" onclick={openIconsDialog} title="Insert a Tabler SVG icon">SVG Icons</button>
        <button class="btn" onclick={openCharacterDialog} title="Insert an OpenMono Nerd character">Character</button>
        <button class="btn" onclick={() => (settingsOpen = true)} title="Barcode visibility and multi-page">Settings</button>
        <button class="btn" onclick={() => (exportOpen = true)} disabled={!template || !doc} title="Export design report">Export</button>
        {#if canPrint}
          <button class="btn" onclick={openPrint} disabled={!template || !doc || printLoading}>Print</button>
        {/if}
        <button class="btn" onclick={openVersions} disabled={!template || versionsBusy}>Versions</button>
        <button class="btn" onclick={saveNow} disabled={!template || !doc || template.status === 'archived'}>Save draft</button>
        <button class="btn primary" onclick={publish} disabled={!template || !doc || publishing || template.status === 'archived'}>
          {publishing ? 'Publishing…' : 'Publish'}
        </button>
        {#if user}
          <details class="account-menu">
            <summary class="topbar-account" title={user.displayName || user.username}>
              <span class="avatar">{(user.displayName || user.username || '?').split(/\s+/).map((p) => p[0]).join('').slice(0, 2).toUpperCase()}</span>
            </summary>
            <div class="account-popover">
              <strong>{user.displayName || user.username}</strong>
              <span>@{user.username}</span>
              <span>{user.roles.map((role) => role.name).join(' · ') || user.primaryRole || 'User'}</span>
              {#if onlogout}<button class="btn ghost" style="width:100%;margin-top:8px" onclick={onlogout}>Sign out</button>{/if}
            </div>
          </details>
        {/if}
      </div>
    </header>
    <div class="content designer-pwa">
      {#if loading}
        <div class="empty">Loading designer…</div>
      {:else if !template || !doc || !editorDoc}
        <div class="empty">Template not found.</div>
      {:else}
        {#key `${editorKey}:${activePageIndex}`}
          <KonvaEditor
            doc={editorDoc}
            templateId={templateId}
            permissions={permissions}
            leftPanelOpen={leftPanelOpen}
            rightPanelOpen={rightPanelOpen}
            appStatus={status}
            pages={pageSummaries}
            pageIndex={activePageIndex}
            pageEntries={pageEditorEntries}
            {multiPageEnabled}
            {enabledBarcodes}
            blockedByAppModal={appModalOpen}
            focusElementId={pendingFocusElementId}
            onFocusDone={() => { pendingFocusElementId = '' }}
            onFocusElement={focusPageElement}
            onSelectPage={selectPage}
            onAddPage={addPage}
            onDuplicatePage={duplicateActivePage}
            onMovePage={moveActivePage}
            onDeletePage={deleteActivePage}
            onRenamePage={renamePage}
            onPageSettings={openPageSettings}
            onready={(apiReady) => { editorApi = apiReady }}
            oncapabilities={(caps) => { editorCaps = caps }}
            onchange={onDocumentChange}
            onthumbnail={onThumbnail}
            onerror={(message) => { error = message }}
          />
        {/key}
      {/if}
    </div>
  </main>
</div>

<div class="designer-pwa designer-modal-host">
{#if exportOpen}
  <div class="modal-backdrop" onclick={() => (exportOpen = false)}>
    <div class="modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Export" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Export</h2>
          <p class="hint" style="margin:3px 0 0">Render the design report on the server using the current draft.</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (exportOpen = false)}>×</button>
      </div>
      <div class="modal-body">
        <label class="field">Format
          <select class="select" bind:value={exportFormat}>
            <option value="pdf">PDF</option>
            <option value="png">PNG</option>
            <option value="svg">SVG</option>
            <option value="jpeg">JPEG</option>
          </select>
        </label>
        {#if doc && doc.pages.length > 1}
          <div class="grid2">
            <label class="field">Pages
              <select class="select" bind:value={exportPageScope}>
                <option value="all">All pages ({doc.pages.length})</option>
                <option value="current">Current page ({pageLabel(doc.pages[activePageIndex], activePageIndex)})</option>
              </select>
            </label>
            <label class="field">Page order
              <select class="select" bind:value={exportOrder}>
                <option value="record">Record → Pages</option>
                <option value="page">Pages → Records</option>
              </select>
            </label>
          </div>
        {/if}
        {#if exportPageWarnings.length}
          <div class="warn-box" role="status">
            <strong>Page settings warning</strong>
            <ul>{#each exportPageWarnings as line}<li>{line}</li>{/each}</ul>
          </div>
        {/if}
        <p class="hint">PDF combines the selected pages into one document (including mixed page sizes). PNG/JPEG/SVG multi-page exports are packaged as ZIP.</p>
        {#if exportFormat === 'svg'}
          <p class="hint">SVG keeps text, shapes, barcodes and tables as vector output; embedded images stay raster. Use Connectors and Print profiles to render real data.</p>
        {/if}
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" onclick={() => (exportOpen = false)}>Cancel</button>
        <button type="button" class="btn primary" onclick={runExport} disabled={exportBusy}>{exportBusy ? 'Exporting…' : 'Export'}</button>
      </div>
    </div>
  </div>
{/if}

{#if printOpen}
  <div class="modal-backdrop" onclick={closePrint}>
    <div class="modal print-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Print template" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Print template</h2>
          <p class="hint" style="margin:3px 0 0">Queue a direct job or print one label per connector row. {#if doc && doc.pages.length > 1}All {doc.pages.length} pages are sent in page order.{/if}</p>
        </div>
        <button type="button" class="icon-btn" onclick={closePrint}>×</button>
      </div>
      <div class="modal-body">
        {#if printError}<div class="error-box">{printError}</div>{/if}
        {#if printMessage}<div class="ok-box success-box">{printMessage}</div>{/if}
        {#if doc && printWarnings.length}
          <div class="warn-box" role="status">
            <strong>Print warning</strong>
            <ul>{#each printWarnings as line}<li>{line}</li>{/each}</ul>
          </div>
        {/if}
        {#if printLoading}
          <div class="empty">Loading printers and connectors…</div>
        {:else}
          <div class="print-form">
            <label class="field"><span>Printer</span>
              <select class="select" bind:value={printPrinterId}>
                {#if printers.length === 0}<option value="">No printers available</option>{/if}
                {#each printers as printer}<option value={printer.id}>{printer.name} · {printer.protocol} · {printer.mode}</option>{/each}
              </select>
            </label>
            <label class="field"><span>Data source</span>
              <select class="select" bind:value={printConnectorId} onchange={onPrintConnectorChange}>
                <option value="">Direct job (published version)</option>
                {#each printConnectors as connector}<option value={connector.id}>{connector.name} · {connector.kind}</option>{/each}
              </select>
            </label>
            {#if printConnectorId}
              <label class="field"><span>Query</span><textarea class="textarea mono" rows="3" bind:value={printQuery}></textarea></label>
              <label class="field"><span>Maximum rows</span><input class="input" type="number" min="1" max="5000" bind:value={printLimit} /></label>
            {/if}
            <label class="field"><span>Copies per record</span><input class="input" type="number" min="1" max="100" bind:value={printCopies} /></label>
            <p class="small muted">
              {#if printConnectorId}
                Each connector row becomes one label batch. Serial, date and <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> tokens advance per row.
              {:else}
                The published version is printed as a single job. Use a connector to bind data and numbering.
              {/if}
            </p>
          </div>
        {/if}
      </div>
      <div class="modal-foot">
        <button class="btn" onclick={closePrint}>Close</button>
        <button class="btn primary" onclick={submitPrint} disabled={printBusy || printLoading || !printPrinterId}>{printBusy ? 'Queueing…' : 'Queue print'}</button>
      </div>
    </div>
  </div>
{/if}

{#if versionsOpen}
  <div class="modal-backdrop" onclick={closeVersions}>
    <div class="modal versions-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Version history" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Version history</h2>
          <p class="hint" style="margin:3px 0 0">{template?.name || ''}</p>
        </div>
        <button type="button" class="icon-btn" onclick={closeVersions}>×</button>
      </div>
      <div class="modal-body">
        {#if versionError}<div class="error-box">{versionError}</div>{/if}
        {#if versionsBusy}
          <div class="empty">Loading versions…</div>
        {:else if versions.length === 0}
          <div class="empty">
            <strong>No published versions yet</strong>
            <p class="small">Publish the draft to create the first immutable version.</p>
          </div>
        {:else}
          <div class="version-list">
            {#each versions as version}
              <article class="version-card">
                <div class="version-preview">
                  <img
                    src={`/api/v1/templates/${templateId}/preview.png?version=${version.version}&dpi=96`}
                    alt={`Version ${version.version} preview`}
                    loading="lazy"
                    decoding="async"
                  />
                </div>
                <div class="version-body">
                  <div class="spread">
                    <strong>v{version.version}</strong>
                    <span class="small muted">{formatDate(version.publishedAt)}</span>
                  </div>
                  <p class="small" style="margin:6px 0 10px">{version.changelog || 'No changelog.'}</p>
                  <div class="row">
                    <button class="btn" disabled={restoring > 0} onclick={() => restoreVersion(version)}>
                      {restoring === version.version ? 'Restoring…' : 'Restore to draft'}
                    </button>
                    <a class="btn" style="text-decoration:none" href={api.exportURL(templateId, { version: version.version })} download>Download .sld</a>
                  </div>
                </div>
              </article>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}

{#if iconsOpen}
  <div class="modal-backdrop" onclick={() => (iconsOpen = false)}>
    <div class="modal icons-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="SVG Icons" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>SVG Icons</h2>
          <p class="hint" style="margin:3px 0 0">Tabler Icons {iconCatalog?.version || '3.60.0'} · MIT · click an icon to insert into the label</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (iconsOpen = false)}>×</button>
      </div>
      <div class="icons-toolbar">
        <input class="input" type="search" placeholder="Search by name, tag or category…" bind:value={iconSearch} oninput={() => (iconLimit = 120)} aria-label="Search SVG icons" />
        <div class="icons-variant" role="group" aria-label="Icon style">
          <button type="button" class="btn small" class:active={iconVariant === 'outline'} onclick={() => { iconVariant = 'outline'; iconLimit = 120 }}>Outline</button>
          <button type="button" class="btn small" class:active={iconVariant === 'filled'} onclick={() => { iconVariant = 'filled'; iconLimit = 120 }}>Filled</button>
        </div>
      </div>
      <div class="icons-summary">
        {#if iconCatalogLoading}Loading Tabler Icons…{:else if iconCatalog}{iconResults.length} icons · {iconVariant}{:else}Tabler Icons{/if}
      </div>
      <div class="modal-body icons-body">
        {#if iconCatalogError && !iconCatalog}
          <div class="error-box">{iconCatalogError}</div>
        {:else if !iconCatalog}
          <p class="hint">Loading icon catalog…</p>
        {:else if !iconResults.length}
          <p class="hint">No icons match “{iconSearch}”.</p>
        {:else}
          <div class="icons-grid">
            {#each visibleIcons as icon (icon.id)}
              <button type="button" class="icon-card" title={`${icon.id}${icon.category ? ' · ' + icon.category : ''}`} onclick={() => insertIcon(icon)}>
                <span class="icon-preview">{@html iconSvg(icon, iconVariant, 'currentColor')}</span>
                <span class="icon-name">{icon.id}</span>
              </button>
            {/each}
          </div>
          {#if iconResults.length > visibleIcons.length}
            <button type="button" class="btn icons-more" onclick={() => (iconLimit += 120)}>Show more ({iconResults.length - visibleIcons.length} remaining)</button>
          {/if}
        {/if}
      </div>
      <div class="modal-foot">
        <span class="hint icons-foot-hint">Tabler Icons {iconCatalog?.version || '3.60.0'} · MIT · bundled for offline use</span>
        <button type="button" class="btn primary" onclick={() => (iconsOpen = false)}>Close</button>
      </div>
    </div>
  </div>
{/if}

{#if characterOpen}
  <div class="modal-backdrop" onclick={() => (characterOpen = false)}>
    <div class="modal icons-modal character-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Character" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Character</h2>
          <p class="hint" style="margin:3px 0 0">OpenMono Nerd {characterCatalog?.version || '1.002'} · {characterCatalog?.characters.length ? `${characterCatalog.characters.length} characters + ${characterCatalog.icons.length} icons` : 'bundled font + Nerd Fonts icons'} · click to insert as text</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (characterOpen = false)}>×</button>
      </div>
      <div class="character-tabs" role="tablist" aria-label="Character set">
        <button type="button" class="btn small" class:active={characterTab === 'characters'} onclick={() => { characterTab = 'characters'; characterLimit = 120 }}>Characters</button>
        <button type="button" class="btn small" class:active={characterTab === 'icons'} onclick={() => { characterTab = 'icons'; characterLimit = 120 }}>Nerd Icons</button>
      </div>
      <div class="icons-toolbar character-toolbar">
        <input class="input" type="search" placeholder={characterTab === 'icons' ? 'Search Nerd icons by name…' : 'Search characters by name, block or U+ code…'} bind:value={characterSearch} oninput={() => (characterLimit = 120)} aria-label="Search characters" />
        {#if characterTab === 'icons'}
          <select class="select" value={characterCategory} onchange={(event) => { characterCategory = event.currentTarget.value; characterLimit = 120 }} aria-label="Icon category">
            <option value="all">All categories</option>
            {#each characterCatalog?.categories || [] as category}
              <option value={category}>{category}</option>
            {/each}
          </select>
        {:else}
          <select class="select" value={characterBlock} onchange={(event) => { characterBlock = event.currentTarget.value; characterLimit = 120 }} aria-label="Unicode block">
            <option value="all">All blocks</option>
            {#each characterBlocks as block}
              <option value={block}>{block}</option>
            {/each}
          </select>
        {/if}
      </div>
      <div class="icons-summary">
        {#if characterLoading}Loading OpenMono Nerd…{:else if characterCatalog}{characterResults.length} {characterTab === 'icons' ? 'icons' : 'characters'} · OpenMono Nerd{:else}OpenMono Nerd{/if}
      </div>
      <div class="modal-body icons-body">
        {#if characterError && !characterCatalog}
          <div class="error-box">{characterError}</div>
        {:else if !characterCatalog}
          <p class="hint">Loading character catalog…</p>
        {:else if !characterResults.length}
          <p class="hint">No characters match “{characterSearch}”.</p>
        {:else}
          <div class="icons-grid character-grid">
            {#each visibleCharacterResults as item (('id' in item ? item.id : `u-${item.code}`))}
              <button type="button" class="icon-card character-card" title={`${'id' in item ? item.id : item.name} · U+${item.code.toUpperCase()}`} onclick={() => insertCharacterItem(item)}>
                <span class="character-glyph">{item.char}</span>
                <span class="icon-name">{item.name}</span>
              </button>
            {/each}
          </div>
          {#if characterResults.length > visibleCharacterResults.length}
            <button type="button" class="btn icons-more" onclick={() => (characterLimit += 120)}>Show more ({characterResults.length - visibleCharacterResults.length} remaining)</button>
          {/if}
        {/if}
      </div>
      <div class="modal-foot">
        <span class="hint icons-foot-hint">OpenMono Nerd 1.002 · SIL OFL 1.1 + Nerd Fonts 3.5.1 icons · bundled for offline use</span>
        <button type="button" class="btn primary" onclick={() => (characterOpen = false)}>Close</button>
      </div>
    </div>
  </div>
{/if}

{#if settingsOpen}
  <div class="modal-backdrop" onclick={() => (settingsOpen = false)}>
    <div class="modal settings-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Settings" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Settings</h2>
          <p class="hint" style="margin:3px 0 0">Editing features for this browser.</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (settingsOpen = false)}>×</button>
      </div>
      <div class="modal-body">
        <h3>Barcode symbologies</h3>
        <p class="hint" style="margin:0">Common formats are enabled by default (9 / {BARCODE_DEFS.length}). Turn on extra 1D/2D formats only when your labels need them; they appear in the barcode Symbology menu. A template that already uses a hidden format still shows it on the canvas and in its inspector.</p>
        <div class="barcode-settings-actions">
          <button type="button" class="btn small" onclick={useCommonBarcodes}>Common only</button>
          <button type="button" class="btn small" onclick={enableAllBarcodes}>Enable all</button>
          <span class="hint">{enabledBarcodes.length} / {BARCODE_DEFS.length} visible</span>
        </div>
        {#each ['1D', '2D'] as group (group)}
          <div class="barcode-settings-group">
            <strong>{group}</strong>
            <div class="barcode-checks">
              {#each BARCODE_DEFS.filter((def) => def.group === group) as def (def.id)}
                <label class="barcode-check" title={def.common ? 'Common format' : 'Less common format'}>
                  <input type="checkbox" checked={enabledBarcodes.includes(def.id)} onchange={() => toggleBarcodeSymbology(def.id)} />
                  <span>{def.label}{#if !def.common}<small>less common</small>{/if}</span>
                </label>
              {/each}
            </div>
          </div>
        {/each}
        <h3>Advanced</h3>
        <label class="settings-toggle">
          <input type="checkbox" checked={multiPageEnabled} onchange={(event) => toggleMultiPage(event.currentTarget.checked)} />
          <span>
            <strong>Multi-page templates</strong>
            <small>Enable several label pages in one template. Off by default. Pages share the same data record; page size, DPI and layout overrides are allowed with print warnings.</small>
          </span>
        </label>
        {#if doc && doc.pages.length > 1}
          <p class="hint">Current template has {doc.pages.length} pages. Turning this off keeps existing pages; turn it back on to add or remove pages.</p>
        {/if}
      </div>
      <div class="modal-foot">
        <button type="button" class="btn primary" onclick={() => (settingsOpen = false)}>Close</button>
      </div>
    </div>
  </div>
{/if}

{#if pageSettingsOpen}
  <div class="modal-backdrop" onclick={() => (pageSettingsOpen = false)}>
    <div class="modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Page setup" onclick={(event) => event.stopPropagation()}>
      <div class="modal-head">
        <div>
          <h2>Page setup</h2>
          <p class="hint" style="margin:3px 0 0">Page {activePageIndex + 1} of {doc?.pages.length || 1} · overrides apply to this page only.</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (pageSettingsOpen = false)}>×</button>
      </div>
      <div class="modal-body">
        <label class="field">Page name
          <input class="input" bind:value={pageSettingsDraft.name} maxlength="80" />
        </label>
        <label class="checkbox"><input type="checkbox" bind:checked={pageSettingsDraft.override} /> Override template size, DPI and layout for this page</label>
        {#if pageSettingsDraft.override}
          <div class="grid2">
            <label class="field">Width (mm)<input class="input" type="number" min="10" step="0.1" bind:value={pageSettingsDraft.widthMm} /></label>
            <label class="field">Height (mm)<input class="input" type="number" min="10" step="0.1" bind:value={pageSettingsDraft.heightMm} /></label>
          </div>
          <div class="grid2">
            <label class="field">Orientation
              <select class="select" bind:value={pageSettingsDraft.orientation}>
                <option value="landscape">Landscape</option>
                <option value="portrait">Portrait</option>
              </select>
            </label>
            <label class="field">DPI
              <input class="input" type="number" min="72" max="1200" bind:value={pageSettingsDraft.dpi} />
            </label>
          </div>
          <p class="hint">Printing warns when pages differ in size, DPI or layout. PDF export combines mixed page sizes.</p>
        {:else if doc}
          <p class="hint">Inherits template defaults: {doc.size.widthMm} × {doc.size.heightMm} mm · {doc.dpi || 203} dpi.</p>
        {/if}
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" onclick={() => (pageSettingsOpen = false)}>Cancel</button>
        <button type="button" class="btn primary" onclick={savePageSettings}>Apply</button>
      </div>
    </div>
  </div>
{/if}
</div>

<style>
  .app-shell { height: 100vh; display: grid; overflow: hidden; }
  .main { min-width: 0; min-height: 0; display: flex; flex-direction: column; background: var(--cds-background, #f4f4f4); overflow: hidden; }
  .topbar {
    min-height: 3rem; display: flex; align-items: center; justify-content: space-between; gap: 1rem;
    padding: 0.35rem 1rem; background: #161616; color: #f4f4f4; border-bottom: 1px solid #393939;
    position: sticky; top: 0; z-index: 20; flex-wrap: wrap;
  }
  .topbar h2 { margin: 0; color: #f4f4f4; font-size: 0.875rem; font-weight: 600; }
  .topbar .small.muted { color: #c6c6c6; }
  .top-actions { flex-wrap: wrap; gap: 5px; }
  .topbar .btn { height: 2rem; padding: 0 0.6rem; border-color: #78a9ff; color: #78a9ff; font-size: 0.72rem; }
  .topbar .btn:hover { background: #78a9ff; color: #161616; }
  .topbar .btn.primary { background: #0f62fe; border-color: #0f62fe; color: #fff; }
  .topbar .btn.primary:hover { background: #0050e6; border-color: #0050e6; }
  .topbar .btn.ghost { border-color: transparent; color: #78a9ff; }
  .topbar .icon-btn { height: 2rem; width: 2rem; color: #f4f4f4; border-color: #393939; }
  .topbar .account-menu { position: relative; }
  .topbar .account-menu summary { list-style: none; cursor: pointer; }
  .topbar .account-menu summary::-webkit-details-marker { display: none; }
  .topbar-account { display: flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; border-radius: 50%; border: 1px solid #393939; background: #262626; }
  .topbar .avatar { width: 1.5rem; height: 1.5rem; border-radius: 50%; background: var(--brand); color: #fff; display: grid; place-items: center; font-size: 0.625rem; font-weight: 600; }
  .account-popover {
    position: absolute; right: 0; top: calc(100% + 0.5rem); width: 13rem; z-index: 80; display: flex; flex-direction: column; gap: 0.25rem;
    padding: 0.75rem; background: #262626; color: #f4f4f4; border: 1px solid #393939; box-shadow: 0 4px 16px rgba(0, 0, 0, .3);
  }
  .account-popover span { color: #c6c6c6; font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .content { padding: 1rem; flex: 1; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
  .content.designer-pwa { background: var(--bg); }
  .content > :global(.editor-shell) { flex: 1 1 auto; height: auto; min-height: 0; }
  .hidden-input { display: none; }
  .save-state { font-size: 10.5px; color: #c6c6c6; }

  /* Modal + form tokens adapted to Network */
  .modal-backdrop { display: grid; place-items: center; padding: 20px; }
  .modal { margin: 0; border-radius: 10px; }
  .modal.wide { width: min(900px, calc(100vw - 32px)); }
  .modal.icons-modal { width: min(920px, calc(100vw - 32px)); height: min(720px, calc(100vh - 36px)); display: flex; flex-direction: column; }
  .modal.settings-modal { width: min(720px, calc(100vw - 32px)); }
  .modal.versions-modal { width: min(820px, calc(100vw - 32px)); }
  .modal.print-modal { width: min(620px, calc(100vw - 32px)); }
  .modal-head { align-items: flex-start; }
  .modal-head h2 { font-size: 15px; margin: 0; }
  .modal-body { display: flex; flex-direction: column; gap: 0.65rem; overflow: auto; min-height: 0; }
  .modal-body h3 { margin: 4px 0 0; font-size: 12px; text-transform: uppercase; letter-spacing: .06em; color: #64748b; }
  .modal-foot { align-items: center; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .grid3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .hint { margin: 0; color: #64748b; font-size: 11px; line-height: 1.5; }
  .field.check { display: flex; align-items: center; gap: 6px; font-weight: 500; }
  .field input, .field select, .field textarea { font: inherit; font-weight: 400; }
  .btn.small { height: 1.75rem; padding: 0 0.5rem; font-size: 0.72rem; }
  .btn.active { background: color-mix(in srgb, var(--brand) 10%, #fff); border-color: var(--brand); color: var(--brand); }
  .warn-box { padding: 8px 10px; border: 1px solid #fde68a; border-left: 3px solid #d97706; border-radius: 7px; background: #fffbeb; color: #92400e; font-size: 11px; line-height: 1.45; }
  .warn-box ul { margin: 4px 0 0; padding-left: 17px; }
  .success-box { background: #defbe6; color: #0e6027; border: 1px solid #a7f0ba; border-left: 3px solid #24a148; }
  .print-form { display: flex; flex-direction: column; gap: 10px; }
  .version-list { display: flex; flex-direction: column; gap: 12px; }
  .version-card { display: grid; grid-template-columns: 118px minmax(0, 1fr); gap: 14px; border: 1px solid #e0e0e0; padding: 10px; }
  .version-preview { display: flex; align-items: center; justify-content: center; background: #f4f4f4; min-height: 100px; padding: 6px; }
  .version-preview img { max-width: 100%; max-height: 150px; display: block; background: #fff; box-shadow: 0 3px 10px rgba(15, 23, 42, .12); }
  .version-body { min-width: 0; }
  .icons-toolbar { display: flex; align-items: center; gap: 8px; padding: 10px 16px 0; flex: 0 0 auto; }
  .icons-toolbar .input { flex: 1; height: 30px; padding: 0 9px; border: 1px solid #cbd5e1; border-radius: 6px; font-size: 12px; color: #0f172a; background: #fff; }
  .icons-toolbar .select { max-width: 220px; height: 30px; padding: 0 8px; border: 1px solid #cbd5e1; border-radius: 6px; font-size: 12px; background: #fff; color: #0f172a; }
  .icons-variant { display: inline-flex; gap: 4px; flex: 0 0 auto; }
  .icons-summary { padding: 6px 16px 0; color: #64748b; font-size: 11px; flex: 0 0 auto; }
  .icons-body { padding: 10px 16px 14px; overflow: auto; align-content: start; flex: 1; }
  .icons-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(86px, 1fr)); gap: 6px; }
  .icon-card { display: flex; flex-direction: column; align-items: center; gap: 5px; min-width: 0; padding: 9px 4px 7px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fff; color: #334155; font: inherit; cursor: pointer; }
  .icon-card:hover { border-color: var(--brand); background: color-mix(in srgb, var(--brand) 6%, #fff); color: var(--brand); }
  .icon-preview { display: flex; align-items: center; justify-content: center; width: 34px; height: 34px; }
  .icon-preview :global(svg) { display: block; width: 28px; height: 28px; }
  .icon-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: #64748b; font-size: 9.5px; }
  .icon-card:hover .icon-name { color: var(--brand); }
  .icons-more { margin: 10px auto 0; display: flex; }
  .icons-foot-hint { margin-right: auto; align-self: center; }
  .character-tabs { display: flex; gap: 6px; padding: 10px 16px 0; flex: 0 0 auto; }
  .character-grid { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); }
  .character-glyph { display: flex; align-items: center; justify-content: center; width: 34px; height: 34px; font-family: "OpenMono Nerd", ui-monospace, monospace; font-size: 26px; line-height: 1; color: #0f172a; font-variant-ligatures: none; }
  .character-card .icon-name { white-space: normal; text-align: center; line-height: 1.2; max-height: 2.4em; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; }
  .barcode-settings-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .barcode-settings-actions .hint { margin-left: auto; }
  .barcode-settings-group { display: flex; flex-direction: column; gap: 5px; padding: 8px 10px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; }
  .barcode-settings-group > strong { color: #64748b; font-size: 10.5px; letter-spacing: .04em; }
  .barcode-checks { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px 12px; }
  .barcode-check { display: flex; align-items: flex-start; gap: 6px; font-size: 11px; line-height: 1.35; color: #334155; cursor: pointer; }
  .barcode-check small { display: block; color: #94a3b8; font-size: 9.5px; }
  .settings-toggle { display: flex; align-items: flex-start; gap: 9px; padding: 10px 11px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; cursor: pointer; }
  .settings-toggle span { display: flex; flex-direction: column; gap: 3px; }
  .settings-toggle strong { font-size: 12px; color: #0f172a; }
  .settings-toggle small { font-size: 11px; line-height: 1.45; color: #64748b; }
  @media (max-width: 720px) {
    .grid2 { grid-template-columns: 1fr; }
    .version-card { grid-template-columns: 1fr; }
    .barcode-checks { grid-template-columns: 1fr; }
  }
</style>
