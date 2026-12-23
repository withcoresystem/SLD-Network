<script lang="ts">
  import Konva from 'konva'
  import * as bwipjs from 'bwip-js/browser'
  import { onMount, tick } from 'svelte'
  import { resolveCodePattern } from '../lib/code'
  import { api, ApiError } from '../lib/api'
  import {
    BARCODE_DEFS,
    DEFAULT_BARCODE_IDS,
    barcodeDef,
    barcodeEncodeData,
    barcodeIs2D,
    barcodeSample,
    barcodeSupportsErrorCorrection,
    validateBarcodeData,
  } from '../lib/barcodes'
  import Icon from './Icon.svelte'
  import { brandColor, brandRgba } from '../lib/themes'
  import RichTextDialog from './RichTextDialog.svelte'
  import TableDialog from './TableDialog.svelte'
  import type {
    BarcodeSpec,
    BarcodeSymbology,
    LayerGroup,
    EditorDoc,
    TemplateElement,
    TextRun,
    ValidationIssue,
  } from '../lib/types'

  let {
    doc,
    templateId,
    permissions = [],
    onpreview,
    previewing = false,
    onchange,
    onthumbnail,
    onerror,
    onready,
    appStatus = '',
    agentStatus = '',
    leftPanelOpen = true,
    rightPanelOpen = true,
    oncapabilities,
    pages = [],
    pageIndex = 0,
    pageEntries = [],
    multiPageEnabled = false,
    enabledBarcodes = DEFAULT_BARCODE_IDS,
    blockedByAppModal = false,
    focusElementId = '',
    onFocusDone,
    onFocusElement,
    onSelectPage,
    onAddPage,
    onDuplicatePage,
    onMovePage,
    onDeletePage,
    onRenamePage,
    onPageSettings,
  }: {
    doc: EditorDoc
    templateId: string
    permissions?: string[]
    onpreview?: () => void
    previewing?: boolean
    onchange: (doc: EditorDoc) => void
    onthumbnail: (dataUrl: string) => void
    onerror?: (message: string) => void
    onready?: (api: Record<string, (...args: any[]) => any>) => void
    appStatus?: string
    agentStatus?: string
    leftPanelOpen?: boolean
    rightPanelOpen?: boolean
    oncapabilities?: (caps: { canUndo: boolean; canRedo: boolean; hasSelection: boolean; canPaste: boolean }) => void
    pages?: Array<{ id: string; name: string; overridden?: boolean }>
    pageIndex?: number
    pageEntries?: Array<{ index: number; name: string; doc: EditorDoc }>
    multiPageEnabled?: boolean
    enabledBarcodes?: string[]
    blockedByAppModal?: boolean
    focusElementId?: string
    onFocusDone?: () => void
    onFocusElement?: (pageIndex: number, elementId: string) => void
    onSelectPage?: (index: number) => void
    onAddPage?: () => void
    onDuplicatePage?: () => void
    onMovePage?: (delta: number) => void
    onDeletePage?: () => void
    onRenamePage?: (index: number, name: string) => void
    onPageSettings?: () => void
  } = $props()

  const ASSET_BASE = ((import.meta as unknown as { env?: { BASE_URL?: string } }).env?.BASE_URL || '/').replace(/\/?$/, '/')
  const PPM = 4
  const MIN_ZOOM = 0.2
  const MAX_ZOOM = 3
  const RULER = 22
  const SNAP_OBJECT_MM = 1.1
  const SNAP_GRID_MM = 0.75
  const SIZE_PRESETS: { id: string; label: string; w: number; h: number }[] = [
    { id: '2x3', label: '2 × 3 in', w: 50.8, h: 76.2 },
    { id: '2x4', label: '2 × 4 in', w: 50.8, h: 101.6 },
    { id: '4x425', label: '4 × 4.25 in', w: 101.6, h: 107.95 },
    { id: '4x6', label: '4 × 6 in', w: 101.6, h: 152.4 },
    { id: '4x8', label: '4 × 8 in', w: 101.6, h: 203.2 },
    { id: '6x3', label: '6 × 3 in', w: 152.4, h: 76.2 },
    { id: '6x8', label: '6 × 8 in', w: 152.4, h: 203.2 },
    { id: 'a7', label: 'A7', w: 74, h: 105 },
    { id: 'a6', label: 'A6', w: 105, h: 148 },
    { id: 'a5', label: 'A5', w: 148, h: 210 },
    { id: 'a4', label: 'A4', w: 210, h: 297 },
    { id: 'letter', label: 'Letter', w: 215.9, h: 279.4 },
  ]

  let shellEl = $state<HTMLDivElement>()
  let wrap = $state<HTMLDivElement>()
  let fullscreen = $state(false)
  let helpOpen = $state(false)
  const allowCustomDpi = true
  let showCustomDpi = $state(false)
  let previewOpen = $state(false)
  let previewUrl = $state('')
  let previewLoading = $state(false)
  let previewFrameEl = $state<HTMLDivElement>()
  let previewError = $state('')
  let previewRows = $state<Record<string, unknown>[]>([])
  let previewIndex = $state(0)
  let previewPageIndex = $state(0)
  let previewHasData = $state(false)
  let previewSeq = 0
  let richEditorOpen = $state(false)
  let tableEditorOpen = $state(false)
  let richEditorId = $state('')
  let tableEditorId = $state('')
  let stage: Konva.Stage | undefined
  let layer: Konva.Layer | undefined
  let rulerLayer: Konva.Layer | undefined
  let view: Konva.Group | undefined
  let gridGroup: Konva.Group | undefined
  let guideGroup: Konva.Group | undefined
  let transformer: Konva.Transformer | undefined
  let nodes = new Map<string, Konva.Group>()
  let selectedId = $state('')
  let selectedIds = $state<string[]>([])
  let zoom = $state(1)
  let history = $state<string[]>([])
  let historyIndex = $state(-1)
  let thumbsTimer: ReturnType<typeof setTimeout> | undefined
  let imageInput: HTMLInputElement | undefined
  let uploadingImage = $state(false)
  let snapEnabled = $state(true)
  let gridMm = $state(1)
  let showGrid = $state(true)
  let showRulers = $state(true)
  let pan = $state({ x: 0, y: 0 })
  let viewX = 0
  let viewY = 0
  let panning = false
  let spacePressed = false
  let panStart = { x: 0, y: 0 }
  let panOrigin = { x: 0, y: 0 }
  let marqueeStart: { x: number; y: number } | null = null
  let marqueeNode: Konva.Rect | undefined
  let marqueeAdditive = false
  let marqueeDidSelect = false
  let clipboard = $state<{ elements: TemplateElement[]; groups: LayerGroup[] } | null>(null)
  let pasteCount = 0
  let dataOpen = $state(false)
  let dataRows = $state<Record<string, unknown>[]>([])
  let dataColumns = $state<{ name: string; type: string }[]>([])
  let dataRowIndex = $state(0)
  let dataError = $state('')
  let connectors = $state<{ id: string; name: string; kind: string }[]>([])
  let connectorsLoaded = $state(false)
  let dataConnectorId = $state('')
  let dataLoading = $state(false)
  let fonts = $state<string[]>(['Noto Sans', 'DejaVu Sans', 'Inter', 'Arial', 'Noto Sans KR', 'OpenMono Nerd'])
  const baseFontSizes = [6, 7, 8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 32, 36, 48, 64, 72]
  function fontSizeChoices(current?: number): number[] {
    const value = current || 10
    return baseFontSizes.includes(value) ? baseFontSizes : [...baseFontSizes, value].sort((a, b) => a - b)
  }
  let customFonts = $state<{ name: string; url: string }[]>([])
  let fontVersion = $state(0)
  let fontInput = $state<HTMLInputElement>()
  let uploadingFont = $state(false)
  let fontError = $state('')
  let fontMessage = $state('')
  let openMonoFacePromise: Promise<void> | null = null
  let settingsOpen = $state(false)
  let validationOpen = $state(false)
  type PageValidationIssue = ValidationIssue & { pageIndex?: number; pageName?: string }
  let validationIssues = $state<PageValidationIssue[]>([])
  let validationError = $state('')
  let validationSeq = 0
  let validationTimer: ReturnType<typeof setTimeout> | undefined
  let exportOpen = $state(false)
  let exportFormat = $state<'png' | 'jpeg' | 'svg' | 'pdf'>('png')
  let exportBusy = $state(false)
  let exportError = $state('')
  let selectedGroupId = $state('')
  let renamingPage = $state(-1)
  let pageNameDraft = $state('')
  let pageRenameInput = $state<HTMLInputElement>()
  let activeCell = $state<{ row: number; col: number } | null>(null)
  let groupNameDraft = $state('')
  let renamingGroupId = $state('')
  let draggingGroup: {
    ids: string[]
    primaryId: string
    startX: number
    startY: number
    minX: number
    maxX: number
    minY: number
    maxY: number
    positions: Map<string, { x: number; y: number }>
  } | null = null
  const canUseData = $derived(permissions.includes('connector.read') && permissions.includes('dataset.preview'))

  const labelW = $derived(doc.size?.widthMm || 100)
  const labelH = $derived(doc.size?.heightMm || 150)
  const selected = $derived(doc.elements.find((e) => e.id === selectedId) ?? null)
  const visibleBarcodeDefs = $derived.by(() => {
    const allowed = new Set(enabledBarcodes.length ? enabledBarcodes : DEFAULT_BARCODE_IDS)
    const current = selected?.barcode?.symbology
    return BARCODE_DEFS.filter((def) => allowed.has(def.id) || def.id === current)
  })
  const layers = $derived([...doc.elements].sort((a, b) => (b.z || 0) - (a.z || 0)))
  const sampleRow = $derived(dataRows[dataRowIndex] ?? null)

  const RESERVED_DATA_TOKENS = new Set(['serial', 'serialno', 'seq', 'date', 'today', 'time', 'datetime', 'now', 'code', 'check'])

  function dataTokenNames(value: string | undefined): string[] {
    if (!value) return []
    const names: string[] = []
    const pattern = /\{\{\s*([^{}]+?)\s*\}\}/g
    let match: RegExpExecArray | null
    while ((match = pattern.exec(value))) {
      const base = String(match[1]).split(/[:,]/, 1)[0].trim()
      if (base && !RESERVED_DATA_TOKENS.has(base.toLowerCase())) names.push(base)
    }
    return names
  }

  function elementDataFields(element: TemplateElement): string[] {
    const fields = new Set<string>()
    if (element.binding?.field) fields.add(element.binding.field)
    for (const name of dataTokenNames(element.text)) fields.add(name)
    for (const run of element.runs || []) for (const name of dataTokenNames(run.text)) fields.add(name)
    for (const name of dataTokenNames(element.barcode?.data)) fields.add(name)
    for (const row of element.table?.rows || []) {
      for (const cell of row.cells || []) {
        if (cell.binding?.field) fields.add(cell.binding.field)
        for (const name of dataTokenNames(cell.text)) fields.add(name)
      }
    }
    return [...fields]
  }

  interface MissingFieldWarning {
    elementId: string
    elementName: string
    field: string
    knownColumn: boolean
    pageIndex: number
    pageName: string
  }

  function missingFieldsFor(elements: TemplateElement[], pIndex: number, pName: string): MissingFieldWarning[] {
    if (!sampleRow) return []
    const present = new Set(Object.keys(sampleRow).map((key) => key.toLowerCase()))
    const knownColumns = new Set(dataColumns.map((column) => column.name.toLowerCase()))
    const missing: MissingFieldWarning[] = []
    const seen = new Set<string>()
    for (const element of elements) {
      for (const field of elementDataFields(element)) {
        if (present.has(field.toLowerCase())) continue
        const key = `${element.id}|${field.toLowerCase()}`
        if (seen.has(key)) continue
        seen.add(key)
        missing.push({
          elementId: element.id,
          elementName: element.name || element.id || element.type,
          field,
          knownColumn: knownColumns.has(field.toLowerCase()),
          pageIndex: pIndex,
          pageName: pName,
        })
      }
    }
    return missing
  }

  const missingDataFields = $derived.by(() => {
    const name = pages[pageIndex]?.name || `Page ${pageIndex + 1}`
    return missingFieldsFor(doc.elements, pageIndex, name)
  })

  const validationPages = $derived(pageEntries?.length
    ? pageEntries
    : [{ index: pageIndex, name: pages[pageIndex]?.name || 'Page 1', doc }])

  const allMissingDataFields = $derived.by(() => {
    const out: MissingFieldWarning[] = []
    for (const entry of validationPages) {
      const elements = entry.index === pageIndex ? doc.elements : entry.doc.elements
      out.push(...missingFieldsFor(elements || [], entry.index, entry.name))
    }
    return out
  })
  const groups = $derived([...(doc.groups || [])].sort((a, b) => {
    const az = Math.max(0, ...doc.elements.filter((e) => e.groupId === a.id).map((e) => e.z || 0))
    const bz = Math.max(0, ...doc.elements.filter((e) => e.groupId === b.id).map((e) => e.z || 0))
    return bz - az
  }))
  const ungroupedLayers = $derived(layers.filter((e) => !e.groupId || !doc.groups?.some((g) => g.id === e.groupId)))
  const selectedGroup = $derived(doc.groups?.find((g) => g.id === selectedGroupId) ?? null)
  const richEditorElement = $derived(doc.elements.find((element) => element.id === richEditorId) ?? null)
  const tableEditorElement = $derived(doc.elements.find((element) => element.id === tableEditorId) ?? null)
  const currentSizePreset = $derived(
    SIZE_PRESETS.find((preset) =>
      (Math.abs(preset.w - labelW) < 0.11 && Math.abs(preset.h - labelH) < 0.11) ||
      (Math.abs(preset.w - labelH) < 0.11 && Math.abs(preset.h - labelW) < 0.11),
    )?.id || 'custom',
  )
  const selectionElements = $derived.by(() => {
    if (selectedIds.length > 1) {
      const set = new Set(selectedIds)
      return doc.elements.filter((e) => set.has(e.id))
    }
    if (selectedGroup) return doc.elements.filter((e) => e.groupId === selectedGroup.id)
    return selected ? [selected] : []
  })

  function cloneDoc(): EditorDoc {
    // `doc` is a Svelte state proxy; structuredClone rejects proxies.
    return JSON.parse(JSON.stringify(doc)) as EditorDoc
  }

  function commit(next: EditorDoc, thumb = true) {
    const serialized = JSON.stringify(next)
    if (historyIndex < 0 || history[historyIndex] !== serialized) {
      history = [...history.slice(0, historyIndex + 1), serialized].slice(-50)
      historyIndex = history.length - 1
    }
    onchange(next)
    if (thumb) scheduleThumbnail()
  }

  function scheduleValidation(content?: EditorDoc) {
    if (validationTimer) clearTimeout(validationTimer)
    validationTimer = setTimeout(() => { void refreshValidation(content) }, 900)
  }

  async function refreshValidation(content?: EditorDoc) {
    const seq = ++validationSeq
    try {
      const entries = validationPages
      const activePayload = content ? (JSON.parse(JSON.stringify(content)) as EditorDoc) : cloneDoc()
      const results = await Promise.all(entries.map(async (entry) => {
        const payload = entry.index === pageIndex
          ? activePayload
          : JSON.parse(JSON.stringify(entry.doc)) as EditorDoc
        const res = await api.validateTemplate(templateId, payload, sampleRow, dataRowIndex || 0)
        return { entry, issues: Array.isArray(res?.issues) ? res.issues as ValidationIssue[] : [] }
      }))
      if (seq !== validationSeq) return
      const multi = entries.length > 1
      validationIssues = results.flatMap(({ entry, issues }) => issues.map((issue) => ({
        ...issue,
        pageIndex: entry.index,
        pageName: multi ? entry.name : undefined,
      })))
      validationError = ''
    } catch (err) {
      if (seq !== validationSeq) return
      validationIssues = []
      validationError = err instanceof ApiError ? err.message : String(err)
    }
  }

  function openValidation() {
    validationOpen = true
    void refreshValidation()
  }

  function gotoIssue(issue: PageValidationIssue) {
    validationOpen = false
    if (!issue.elementId) return
    if (issue.pageIndex !== undefined && issue.pageIndex !== pageIndex) {
      onFocusElement?.(issue.pageIndex, issue.elementId)
      return
    }
    selectElement(issue.elementId)
  }

  function gotoMissing(warning: MissingFieldWarning) {
    validationOpen = false
    dataOpen = false
    if (warning.pageIndex !== pageIndex) {
      onFocusElement?.(warning.pageIndex, warning.elementId)
      return
    }
    selectElement(warning.elementId)
  }

  function openExport() {
    exportOpen = true
    exportError = ''
  }

  async function downloadExport() {
    exportBusy = true
    exportError = ''
    try {
      const { blob, filename } = await api.exportMedia(
        templateId,
        cloneDoc(),
        sampleRow,
        exportFormat,
        dataRowIndex || 0,
        doc.dpi || 203,
      )
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
      exportOpen = false
    } catch (err) {
      exportError = err instanceof ApiError ? err.message : String(err)
    } finally {
      exportBusy = false
    }
  }

  function restoreHistory(index: number) {
    if (index < 0 || index >= history.length) return
    historyIndex = index
    const next = JSON.parse(history[index]) as EditorDoc
    if (!next.elements.some((e) => e.id === selectedId)) selectedId = ''
    onchange(next)
    scheduleThumbnail()
  }

  function undo() {
    if (historyIndex > 0) restoreHistory(historyIndex - 1)
  }

  function redo() {
    if (historyIndex >= 0 && historyIndex < history.length - 1) restoreHistory(historyIndex + 1)
  }

  function px(mm: number) {
    return mm * PPM
  }

  function ptToPx(pt: number) {
    return (pt || 10) * PPM * 25.4 / 72
  }

  function round(v: number) {
    return Math.round(v * 100) / 100
  }

  function scheduleThumbnail() {
    if (thumbsTimer) clearTimeout(thumbsTimer)
    thumbsTimer = setTimeout(() => {
      if (!stage) return
      const width = px(labelW) * zoom
      const height = px(labelH) * zoom
      if (width < 2 || height < 2) return
      if (transformer) transformer.visible(false)
      gridGroup?.visible(false)
      guideGroup?.visible(false)
      layer?.draw()
      const dataUrl = stage.toDataURL({
        x: viewX, y: viewY, width, height, pixelRatio: 1,
      })
      if (transformer) transformer.visible(true)
      gridGroup?.visible(showGrid)
      guideGroup?.visible(true)
      layer?.draw()
      onthumbnail(dataUrl)
    }, 700)
  }

  const RMQR_VERSIONS = [
    'R7x43', 'R7x59', 'R7x77', 'R7x99', 'R7x139',
    'R9x43', 'R9x59', 'R9x77', 'R9x99', 'R9x139',
    'R11x27', 'R11x43', 'R11x59', 'R11x77', 'R11x99', 'R11x139',
    'R13x27', 'R13x43', 'R13x59', 'R13x77', 'R13x99', 'R13x139',
    'R15x43', 'R15x59', 'R15x77', 'R15x99', 'R15x139',
    'R17x43', 'R17x59', 'R17x77', 'R17x99', 'R17x139',
  ].sort((a, b) => {
    const area = (value: string) => {
      const [h, w] = value.slice(1).split('x').map(Number)
      return h * w
    }
    return area(a) - area(b)
  })

  function bcidFor(sym: string, data = '') {
    switch (sym) {
      case 'code128': return 'code128'
      case 'code39': return 'code39'
      case 'code93': return 'code93'
      case 'ean13': return 'ean13'
      case 'ean8': return 'ean8'
      case 'upca': return 'upca'
      case 'upce': return 'upce'
      case 'itf': return 'interleaved2of5'
      case 'itf14': return 'itf14'
      case 'codabar': return 'rationalizedCodabar'
      case 'gs1-128': return 'gs1-128'
      case 'gs1databar': return 'databaromni'
      case 'gs1databartruncated': return 'databartruncated'
      case 'gs1databarstacked': return 'databarstacked'
      case 'gs1databarstackedomni': return 'databarstackedomni'
      case 'gs1databarlimited': return 'databarlimited'
      case 'gs1databarexpanded': return 'databarexpanded'
      case 'gs1databarexpandedstacked': return 'databarexpandedstacked'
      case 'industrial2of5': return 'industrial2of5'
      case 'matrix2of5': return 'matrix2of5'
      case 'msi': return 'msi'
      case 'postnet': return 'postnet'
      case 'upcaddon': return data.trim().length === 2 ? 'ean2' : 'ean5'
      case 'bookland': return 'ean13'
      case 'uspsimb': return 'onecode'
      case 'qr': return 'qrcode'
      case 'microqr': return 'microqrcode'
      case 'rmqr': return 'rectangularmicroqrcode'
      case 'datamatrix': return 'datamatrix'
      case 'gs1datamatrix': return 'gs1datamatrix'
      case 'pdf417': return 'pdf417'
      case 'micropdf417': return 'micropdf417'
      case 'maxicode': return 'maxicode'
      case 'aztec': return 'azteccode'
      case 'gs1qr': return 'gs1qrcode'
      default: return 'code128'
    }
  }

  function barcodeNode(el: TemplateElement, w: number, h: number): Konva.Group {
    const canvas = document.createElement('canvas')
    const spec = el.barcode ?? { symbology: 'code128', data: '' }
    const raw = spec.data || ''
    const data = renderedText(raw, el.binding?.field)
    const hasToken = /\{\{/.test(raw)
    if (hasToken && !sampleRow) {
      const group = new Konva.Group({ width: w, height: h })
      group.add(new Konva.Rect({ width: w, height: h, fill: '#f8fafc', stroke: '#cbd5e1', dash: [4, 3] }))
      group.add(new Konva.Text({
        width: w, height: h, text: `Barcode\n${raw}`, align: 'center', verticalAlign: 'middle',
        fontSize: Math.max(8, Math.min(12, w / 14)), fill: '#64748b',
      }))
      return group
    }
    const issue = validateBarcodeData(spec.symbology, data)
    if (issue) {
      const group = new Konva.Group({ width: w, height: h })
      group.add(new Konva.Rect({ width: w, height: h, fill: '#fff1f2', stroke: '#fda4af', dash: [4, 3] }))
      group.add(new Konva.Text({
        width: Math.max(1, w - 6), height: Math.max(1, h - 4), x: 3, y: 2,
        text: `Invalid barcode\n${issue}`, align: 'center', verticalAlign: 'middle',
        fontSize: Math.max(7, Math.min(10, w / 16)), fill: '#be123c', wrap: 'word',
      }))
      return group
    }
    const is2D = barcodeIs2D(spec.symbology)
    const sym = spec.symbology
    const encodeData = barcodeEncodeData(sym, data)
    const showText = spec.showText === true
    let quiet = Math.max(0, spec.quietZoneMm || 0) * PPM
    let innerW = Math.max(1, w - quiet * 2)
    const captionSize = showText
      ? (spec.textSizeMm && spec.textSizeMm > 0 ? spec.textSizeMm * PPM : Math.min(3.6 * PPM, h * 0.22))
      : 0
    const captionH = captionSize * 1.35
    const availH = Math.max(1, h - captionH)
    const group = new Konva.Group({ width: w, height: h })
    try {
      const options: bwipjs.RenderOptions = {
        bcid: bcidFor(sym, encodeData),
        text: encodeData || ' ',
        scale: 2,
        includetext: false,
        backgroundcolor: 'FFFFFF',
        ...(is2D ? {} : { height: 10 }),
        // BWIPP omits the two mandatory Code 93 check characters unless this
        // flag is set. Without them phone scanners such as Cognex reject the
        // symbol even though desktop readers may still tolerate it.
        ...(sym === 'code93' ? { includecheck: true } : {}),
        ...(sym === 'msi' ? { includecheck: true, includecheckintext: false } : {}),
        ...(sym === 'databarexpandedstacked' ? { segments: 4 } : {}),
        ...(sym === 'maxicode' ? { mode: 4 } : {}),
      }
      if (barcodeSupportsErrorCorrection(sym) && spec.errorCorrection) {
        ;(options as unknown as Record<string, unknown>).eclevel = spec.errorCorrection
      } else if (sym === 'microqr') {
        const level = String(spec.errorCorrection || '').toUpperCase()
        ;(options as unknown as Record<string, unknown>).eclevel = ['L', 'M', 'Q'].includes(level) ? level : (level === 'H' ? 'Q' : 'M')
      } else if (sym === 'rmqr') {
        ;(options as unknown as Record<string, unknown>).eclevel = String(spec.errorCorrection || '').toUpperCase() === 'H' ? 'H' : 'M'
      }
      let activeCanvas = canvas
      if (sym === 'rmqr') {
        let rendered = false
        for (const version of RMQR_VERSIONS) {
          const trial = document.createElement('canvas')
          try {
            bwipjs.toCanvas(trial, { ...options, version } as bwipjs.RenderOptions)
            activeCanvas = trial
            rendered = true
            break
          } catch {
            // Try the next (larger) rMQR version.
          }
        }
        if (!rendered) throw new Error('rMQR data is too large')
      } else {
        bwipjs.toCanvas(activeCanvas, options)
      }
      if (!is2D && sym === 'code93' && quiet === 0) {
        const modules = Math.max(1, activeCanvas.width / 2)
        quiet = w * 10 / (modules + 20)
        innerW = Math.max(1, w - quiet * 2)
      }
      if (is2D) {
        const scale = Math.min(innerW / Math.max(1, activeCanvas.width), availH / Math.max(1, activeCanvas.height))
        const dw = Math.max(1, activeCanvas.width * scale)
        const dh = Math.max(1, activeCanvas.height * scale)
        group.add(new Konva.Image({
          image: activeCanvas, x: quiet + (innerW - dw) / 2, y: (availH - dh) / 2, width: dw, height: dh,
        }))
      } else {
        group.add(new Konva.Image({ image: activeCanvas, x: quiet, y: 0, width: innerW, height: availH }))
      }
      if (showText) {
        group.add(new Konva.Text({
          x: quiet,
          y: availH + (spec.textOffsetMm || 0) * PPM,
          width: innerW,
          height: Math.max(1, captionH),
          text: data,
          align: 'center',
          fontSize: captionSize,
          fontFamily: el.style.fontFamily || 'Noto Sans',
          fill: el.style.color || '#111827',
          wrap: 'none',
          ellipsis: true,
          listening: false,
        }))
      }
      return group
    } catch {
      group.add(new Konva.Rect({ width: w, height: h, stroke: '#fda4af', fill: '#fff1f2', dash: [3, 3] }))
      group.add(new Konva.Text({
        width: Math.max(1, w - 6), height: Math.max(1, h - 4), x: 3, y: 2,
        text: `Cannot encode\n${spec.symbology}: ${data || '—'}`,
        align: 'center', verticalAlign: 'middle', fontSize: Math.max(7, Math.min(10, w / 16)), fill: '#be123c', wrap: 'word',
      }))
      return group
    }
  }

  function tableNode(el: TemplateElement, w: number, h: number): Konva.Group {
    const group = new Konva.Group({ width: w, height: h })
    const table = el.table
    if (!table?.rows?.length) {
      group.add(new Konva.Rect({ width: w, height: h, stroke: '#cbd5e1', dash: [3, 3] }))
      return group
    }
    const columns = table.columns?.length ? table.columns : [el.w / 2, el.w / 2]
    const totalW = columns.reduce((a, b) => a + b, 0) || el.w
    const sx = w / totalW
    const fontSize = ptToPx(el.style.fontSizePt || 8)
    let y = 0
    const border = table.borderColor || '#111827'
    const borderWidth = Math.max(0.5, (table.borderWidthMm || 0.2) * PPM)
    const padding = Math.max(0, table.cellPaddingMm && table.cellPaddingMm > 0 ? table.cellPaddingMm : 1) * PPM
    const totalHeightMM = Math.max(1, table.rows.reduce((a, r) => a + r.heightMm, 0))
    table.rows.forEach((row, rowIndex) => {
      const rh = (row.heightMm / totalHeightMM) * h
      let x = 0
      columns.forEach((col, colIndex) => {
        const cw = col * sx
        const cell = row.cells?.[colIndex] || {}
        const header = rowIndex < (table.headerRows || 0)
        if (cell.fill || header) {
          group.add(new Konva.Rect({ x, y, width: cw, height: rh, fill: cell.fill || '#eef2f7' }))
        }
        group.add(new Konva.Rect({
          x, y, width: cw, height: rh, stroke: border, strokeWidth: borderWidth,
        }))
        const text = renderedText(cell.text || '', cell.binding?.field)
        if (text) {
          const align = cell.align || (header ? table.headerAlign : table.dataAlign) || 'left'
          const verticalAlign = cell.verticalAlign || (header ? table.headerVerticalAlign : table.dataVerticalAlign) || 'middle'
          group.add(new Konva.Text({
            x: x + padding, y: y + padding, width: Math.max(1, cw - padding * 2), height: Math.max(1, rh - padding * 2),
            text, fontSize: cell.fontSizePt ? ptToPx(cell.fontSizePt) : fontSize,
            fontFamily: cell.fontFamily || el.style.fontFamily || 'Noto Sans',
            fontStyle: cell.bold || header ? 'bold' : 'normal',
            fill: cell.color || el.style.color || '#111827',
            align, verticalAlign,
            wrap: 'none', ellipsis: true,
          }))
        }
        x += cw
      })
      y += rh
    })
    return group
  }

  function shapePoints(shape: string): number[][] | null {
    switch (shape) {
      case 'triangle': return [[0.5, 0], [1, 1], [0, 1]]
      case 'righttriangle': return [[0, 0], [0, 1], [1, 1]]
      case 'diamond': return [[0.5, 0], [1, 0.5], [0.5, 1], [0, 0.5]]
      case 'pentagon': return [[0.5, 0], [1, 0.38], [0.82, 1], [0.18, 1], [0, 0.38]]
      case 'hexagon': return [[0.25, 0], [0.75, 0], [1, 0.5], [0.75, 1], [0.25, 1], [0, 0.5]]
      case 'octagon': return [[0.3, 0], [0.7, 0], [1, 0.3], [1, 0.7], [0.7, 1], [0.3, 1], [0, 0.7], [0, 0.3]]
      case 'star': return [[0.5, 0], [0.62, 0.35], [1, 0.38], [0.7, 0.6], [0.8, 1], [0.5, 0.76], [0.2, 1], [0.3, 0.6], [0, 0.38], [0.38, 0.35]]
      case 'arrowright': return [[0, 0.32], [0.62, 0.32], [0.62, 0.1], [1, 0.5], [0.62, 0.9], [0.62, 0.68], [0, 0.68]]
      case 'arrowleft': return [[1, 0.32], [0.38, 0.32], [0.38, 0.1], [0, 0.5], [0.38, 0.9], [0.38, 0.68], [1, 0.68]]
      case 'arrowup': return [[0.32, 1], [0.32, 0.38], [0.1, 0.38], [0.5, 0], [0.9, 0.38], [0.68, 0.38], [0.68, 1]]
      case 'arrowdown': return [[0.32, 0], [0.32, 0.62], [0.1, 0.62], [0.5, 1], [0.9, 0.62], [0.68, 0.62], [0.68, 0]]
      case 'parallelogram': return [[0.2, 0], [1, 0], [0.8, 1], [0, 1]]
      case 'trapezoid': return [[0.2, 0], [0.8, 0], [1, 1], [0, 1]]
      case 'cross': return [[0.33, 0], [0.67, 0], [0.67, 0.33], [1, 0.33], [1, 0.67], [0.67, 0.67], [0.67, 1], [0.33, 1], [0.33, 0.67], [0, 0.67], [0, 0.33], [0.33, 0.33]]
      default: return null
    }
  }

  function shapeNode(el: TemplateElement, w: number, h: number): Konva.Shape {
    const shape = el.type === 'ellipse' ? 'ellipse' : (el.shape || 'rect')
    const stroke = el.style.stroke || '#111827'
    const strokeWidth = Math.max(0.5, (el.style.strokeWidthMm || 0.2) * PPM)
    const dash = el.style.lineStyle === 'dash' ? [6, 4] : el.style.lineStyle === 'dot' ? [2, 3] : el.style.lineStyle === 'dashdot' ? [6, 3, 2, 3] : undefined
    if (shape === 'ellipse' || shape === 'circle' || shape === 'oval') {
      return new Konva.Ellipse({
        x: w / 2, y: h / 2, radiusX: w / 2, radiusY: h / 2,
        fill: el.style.fill || 'transparent', stroke, strokeWidth, dash,
      })
    }
    const points = shapePoints(shape)
    if (points) {
      const flat: number[] = []
      for (const point of points) flat.push(point[0] * w, point[1] * h)
      return new Konva.Line({
        points: flat, closed: true, fill: el.style.fill || 'transparent',
        stroke, strokeWidth, dash,
      })
    }
    return new Konva.Rect({
      width: w, height: h, fill: el.style.fill || 'transparent',
      stroke: el.style.stroke || (el.style.fill ? undefined : '#111827'),
      strokeWidth, dash,
      cornerRadius: shape === 'roundrect' || shape === 'roundedrect' || shape === 'rounded'
        ? (el.style.cornerRadiusMm && el.style.cornerRadiusMm > 0 ? el.style.cornerRadiusMm : Math.min(el.w, el.h) * 0.12) * PPM
        : 0,
    })
  }

  function groupLocked(groupId?: string) {
    if (!groupId) return false
    return !!doc.groups?.find((g) => g.id === groupId)?.locked
  }

  function groupHidden(groupId?: string) {
    if (!groupId) return false
    return !!doc.groups?.find((g) => g.id === groupId)?.hidden
  }

  function elementById(id: string) {
    return doc.elements.find((el) => el.id === id)
  }

  function snapTargets(excluded: Set<string>) {
    const xs = [0, labelW / 2, labelW]
    const ys = [0, labelH / 2, labelH]
    for (const other of doc.elements) {
      if (excluded.has(other.id) || other.hidden || groupHidden(other.groupId)) continue
      xs.push(other.x, other.x + other.w / 2, other.x + other.w)
      ys.push(other.y, other.y + other.h / 2, other.y + other.h)
    }
    return { xs, ys }
  }

  function nearestSnap(edges: number[], targets: number[]) {
    let best: { delta: number; line: number; distance: number } | null = null
    for (const edge of edges) {
      for (const target of targets) {
        const delta = target - edge
        const distance = Math.abs(delta)
        if (distance > SNAP_OBJECT_MM) continue
        if (!best || distance < best.distance) best = { delta, line: target, distance }
      }
    }
    if (best) return best
    if (!snapEnabled || gridMm <= 0) return null
    for (const edge of edges) {
      const target = Math.round(edge / gridMm) * gridMm
      const delta = target - edge
      const distance = Math.abs(delta)
      if (distance <= SNAP_GRID_MM && (!best || distance < best.distance)) best = { delta, line: target, distance }
    }
    return best
  }

  function snapBox(x: number, y: number, w: number, h: number, excluded: Set<string>) {
    const { xs, ys } = snapTargets(excluded)
    const sx = nearestSnap([x, x + w / 2, x + w], xs)
    const sy = nearestSnap([y, y + h / 2, y + h], ys)
    return { dx: sx?.delta ?? 0, dy: sy?.delta ?? 0, v: sx?.line, h: sy?.line }
  }

  function drawGuides(v?: number, h?: number) {
    if (!guideGroup) return
    guideGroup.destroyChildren()
    if (v !== undefined) {
      guideGroup.add(new Konva.Line({
        points: [v * PPM, -18 / Math.max(zoom, 0.01), v * PPM, px(labelH) + 18 / Math.max(zoom, 0.01)],
        stroke: brandColor(), strokeWidth: 1, dash: [4, 3], strokeScaleEnabled: false, listening: false,
      }))
    }
    if (h !== undefined) {
      guideGroup.add(new Konva.Line({
        points: [-18 / Math.max(zoom, 0.01), h * PPM, px(labelW) + 18 / Math.max(zoom, 0.01), h * PPM],
        stroke: brandColor(), strokeWidth: 1, dash: [4, 3], strokeScaleEnabled: false, listening: false,
      }))
    }
    guideGroup.moveToTop()
    layer?.batchDraw()
  }

  function clearGuides() {
    if (!guideGroup) return
    guideGroup.destroyChildren()
    layer?.batchDraw()
  }

  function beginDrag(el: TemplateElement, node: Konva.Group) {
    const members = selectionElements.length > 1 || selectedGroupId === el.groupId
      ? selectionElements
      : [el]
    const positions = new Map<string, { x: number; y: number }>()
    for (const member of members) positions.set(member.id, { x: member.x, y: member.y })
    const origin = positions.get(el.id)
    if (!origin) {
      draggingGroup = null
      return
    }
    draggingGroup = {
      ids: members.map((member) => member.id),
      primaryId: el.id,
      startX: origin.x,
      startY: origin.y,
      minX: Math.min(...members.map((member) => member.x)),
      maxX: Math.max(...members.map((member) => member.x + member.w)),
      minY: Math.min(...members.map((member) => member.y)),
      maxY: Math.max(...members.map((member) => member.y + member.h)),
      positions,
    }
    clearGuides()
    node.position({ x: origin.x * PPM, y: origin.y * PPM })
  }

  function moveDrag(el: TemplateElement, node: Konva.Group) {
    if (!draggingGroup) return
    const origin = draggingGroup.positions.get(draggingGroup.primaryId)
    if (!origin) return
    let dx = node.x() / PPM - origin.x
    let dy = node.y() / PPM - origin.y
    dx = Math.max(-draggingGroup.minX, Math.min(labelW - draggingGroup.maxX, dx))
    dy = Math.max(-draggingGroup.minY, Math.min(labelH - draggingGroup.maxY, dy))
    if (snapEnabled) {
      const snap = snapBox(
        draggingGroup.minX + dx,
        draggingGroup.minY + dy,
        draggingGroup.maxX - draggingGroup.minX,
        draggingGroup.maxY - draggingGroup.minY,
        new Set(draggingGroup.ids),
      )
      dx = Math.max(-draggingGroup.minX, Math.min(labelW - draggingGroup.maxX, dx + snap.dx))
      dy = Math.max(-draggingGroup.minY, Math.min(labelH - draggingGroup.maxY, dy + snap.dy))
      drawGuides(snap.v, snap.h)
    } else {
      clearGuides()
    }
    for (const id of draggingGroup.ids) {
      const start = draggingGroup.positions.get(id)
      const other = nodes.get(id)
      if (!start || !other) continue
      other.position({ x: (start.x + dx) * PPM, y: (start.y + dy) * PPM })
    }
    layer?.batchDraw()
  }

  function endDrag() {
    if (!draggingGroup) return
    const next = cloneDoc()
    for (const id of draggingGroup.ids) {
      const node = nodes.get(id)
      const target = next.elements.find((element) => element.id === id)
      if (!node || !target) continue
      target.x = round(node.x() / PPM)
      target.y = round(node.y() / PPM)
    }
    draggingGroup = null
    clearGuides()
    commit(next)
  }

  function buildGrid() {
    if (!gridGroup) return
    gridGroup.destroyChildren()
    if (!showGrid || gridMm <= 0) return
    let step = Math.max(0.25, gridMm)
    // Keep the visual grid readable at low zoom, like desktop. Snapping still
    // uses the exact grid size set by the user.
    while (step * PPM * zoom < 6) step *= 5
    if (labelW / step > 2500 || labelH / step > 2500) return
    const totalW = px(labelW)
    const totalH = px(labelH)
    for (let x = 0; x <= labelW + 0.001; x += step) {
      const major = Math.abs(x / 10 - Math.round(x / 10)) < 0.001
      gridGroup.add(new Konva.Line({
        points: [x * PPM, 0, x * PPM, totalH],
        stroke: major ? brandRgba(0.22) : brandRgba(0.11),
        strokeWidth: major ? 1 : 0.75, strokeScaleEnabled: false, listening: false,
      }))
    }
    for (let y = 0; y <= labelH + 0.001; y += step) {
      const major = Math.abs(y / 10 - Math.round(y / 10)) < 0.001
      gridGroup.add(new Konva.Line({
        points: [0, y * PPM, totalW, y * PPM],
        stroke: major ? brandRgba(0.22) : brandRgba(0.11),
        strokeWidth: major ? 1 : 0.75, strokeScaleEnabled: false, listening: false,
      }))
    }
  }

  function buildRulers() {
    if (!rulerLayer || !stage) return
    rulerLayer.destroyChildren()
    if (!showRulers) {
      rulerLayer.batchDraw()
      return
    }
    const width = stage.width()
    const height = stage.height()
    const scale = zoom * PPM
    const ox = viewX
    const oy = viewY
    const bg = '#fbfcfe'
    rulerLayer.add(new Konva.Rect({ x: 0, y: 0, width, height: RULER, fill: bg, stroke: '#e4e9f0', strokeWidth: 1, listening: false }))
    rulerLayer.add(new Konva.Rect({ x: 0, y: 0, width: RULER, height, fill: bg, stroke: '#e4e9f0', strokeWidth: 1, listening: false }))
    rulerLayer.add(new Konva.Rect({ x: 0, y: 0, width: RULER, height: RULER, fill: '#f1f5f9', stroke: '#e4e9f0', strokeWidth: 1, listening: false }))
    rulerLayer.add(new Konva.Line({ points: [ox, RULER - 2, ox + labelW * scale, RULER - 2], stroke: brandColor(), strokeWidth: 2, opacity: 0.55, listening: false }))
    rulerLayer.add(new Konva.Line({ points: [RULER - 2, oy, RULER - 2, oy + labelH * scale], stroke: brandColor(), strokeWidth: 2, opacity: 0.55, listening: false }))
    const step = [1, 2, 5, 10, 20, 50, 100, 200].find((candidate) => candidate * scale >= 38) || 200
    const tick = '#94a3b8'
    const label = '#64748b'
    const minX = Math.floor((RULER - ox) / scale)
    const maxX = Math.ceil((width - ox) / scale)
    for (let mm = minX; mm <= maxX; mm++) {
      const x = ox + mm * scale
      if (x < RULER || x > width - 1) continue
      const major = mm % step === 0
      const mid = mm % 5 === 0
      const size = major ? 9 : mid ? 5 : 3
      rulerLayer.add(new Konva.Line({ points: [x, RULER, x, RULER - size], stroke: tick, strokeWidth: 1, listening: false }))
      if (major && x < width - 18) {
        rulerLayer.add(new Konva.Text({ x: x + 2, y: 3, text: String(mm), fontSize: 9, fontFamily: 'Inter, sans-serif', fill: label, listening: false }))
      }
    }
    const minY = Math.floor((RULER - oy) / scale)
    const maxY = Math.ceil((height - oy) / scale)
    for (let mm = minY; mm <= maxY; mm++) {
      const y = oy + mm * scale
      if (y < RULER || y > height - 1) continue
      const major = mm % step === 0
      const mid = mm % 5 === 0
      const size = major ? 9 : mid ? 5 : 3
      rulerLayer.add(new Konva.Line({ points: [RULER, y, RULER - size, y], stroke: tick, strokeWidth: 1, listening: false }))
      if (major && y < height - 18) {
        rulerLayer.add(new Konva.Text({ x: 3, y: y + 2, text: String(mm), fontSize: 9, fontFamily: 'Inter, sans-serif', fill: label, rotation: -90, listening: false }))
      }
    }
    rulerLayer.add(new Konva.Text({ x: 3, y: 3, text: 'mm', fontSize: 9, fontFamily: 'Inter, sans-serif', fill: label, listening: false }))
    rulerLayer.batchDraw()
  }

  function layoutStage(rebuildGrid = false) {
    if (!stage || !wrap || !view) return
    const width = Math.max(240, wrap.clientWidth)
    const height = Math.max(240, wrap.clientHeight)
    stage.width(width)
    stage.height(height)
    const sheetW = px(labelW) * zoom
    const sheetH = px(labelH) * zoom
    viewX = Math.round((width - sheetW) / 2 + pan.x)
    viewY = Math.round((height - sheetH) / 2 + pan.y)
    view.position({ x: viewX, y: viewY })
    view.scale({ x: zoom, y: zoom })
    if (rebuildGrid) buildGrid()
    buildRulers()
    stage.batchDraw()
  }

  function arrowHead(parent: Konva.Group, x: number, y: number, angle: number, kind: string, size: number, color: string, strokeWidth: number) {
    const k = (kind || 'none').toLowerCase()
    if (k === 'none') return
    if (k === 'circle' || k === 'dot') {
      parent.add(new Konva.Circle({ x, y, radius: size * 0.35, fill: color }))
      return
    }
    if (k === 'triangle' || k === 'arrowfilled') {
      const baseX = x - size * Math.cos(angle)
      const baseY = y - size * Math.sin(angle)
      parent.add(new Konva.Line({
        points: [
          x, y,
          baseX - size * 0.45 * Math.sin(angle), baseY + size * 0.45 * Math.cos(angle),
          baseX + size * 0.45 * Math.sin(angle), baseY - size * 0.45 * Math.cos(angle),
        ],
        closed: true, fill: color, stroke: color, strokeWidth: 0.5,
      }))
      return
    }
    if (k === 'square') {
      const s = size * 0.45
      parent.add(new Konva.Rect({ x: x - s / 2, y: y - s / 2, width: s, height: s, fill: color }))
      return
    }
    parent.add(new Konva.Line({
      points: [
        x - size * Math.cos(angle - 0.45), y - size * Math.sin(angle - 0.45),
        x, y,
        x - size * Math.cos(angle + 0.45), y - size * Math.sin(angle + 0.45),
      ],
      stroke: color, strokeWidth, lineCap: 'round', lineJoin: 'round',
    }))
  }

  function elementNode(el: TemplateElement): Konva.Group {
    const w = px(el.w)
    const h = el.type === 'line' ? Math.max(px(el.h), 1) : px(el.h)
    const group = new Konva.Group({
      x: px(el.x), y: px(el.y), rotation: el.rotation || 0,
      draggable: !el.locked && !groupLocked(el.groupId), id: el.id,
    })
    group.setAttr('sldElementId', el.id)
    const content = new Konva.Group({
      width: w, height: h,
      scaleX: el.flipX ? -1 : 1, scaleY: el.flipY ? -1 : 1,
      offsetX: el.flipX ? w : 0, offsetY: el.flipY ? h : 0,
    })
    group.add(content)
    const strokeWidth = Math.max(0.5, (el.style.strokeWidthMm || 0.2) * PPM)

    if (el.type === 'text' || el.type === 'richtext') {
      if (el.runs?.length) {
        content.add(richTextNode(el, w, h))
      } else {
        const script = !!(el.style.subscript || el.style.superscript)
        const baseFont = ptToPx(el.style.fontSizePt || 10)
        content.add(new Konva.Text({
          width: w, height: h,
          y: script ? (el.style.superscript ? -baseFont * 0.38 : baseFont * 0.22) : 0,
          text: renderedText(el.text || '', el.binding?.field),
          fontFamily: el.style.fontFamily || 'Noto Sans',
          fontSize: script ? baseFont * 0.68 : baseFont,
          fontStyle: [el.style.bold ? 'bold' : '', el.style.italic ? 'italic' : ''].filter(Boolean).join(' ') || 'normal',
          textDecoration: [el.style.underline ? 'underline' : '', el.style.strikethrough ? 'line-through' : ''].filter(Boolean).join(' '),
          fill: el.style.color || '#111827',
          align: el.style.align || 'left',
          verticalAlign: el.style.verticalAlign || 'top',
          lineHeight: el.style.lineSpacing || 1,
          wrap: 'word',
          ellipsis: true,
        }))
      }
    } else if (el.type === 'barcode') {
      content.add(barcodeNode(el, w, h))
    } else if (el.type === 'image' && el.src) {
      const img = new Image()
      const imageNode = new Konva.Image({ width: w, height: h, image: undefined })
      img.onload = () => {
        const iw = img.naturalWidth || img.width
        const ih = img.naturalHeight || img.height
        const fit = el.style.imageFit || 'contain'
        if (iw > 0 && ih > 0) {
          if (fit === 'cover') {
            const targetRatio = w / h
            const sourceRatio = iw / ih
            if (sourceRatio > targetRatio) {
              const cropWidth = ih * targetRatio
              imageNode.crop({ x: (iw - cropWidth) / 2, y: 0, width: cropWidth, height: ih })
            } else {
              const cropHeight = iw / targetRatio
              imageNode.crop({ x: 0, y: (ih - cropHeight) / 2, width: iw, height: cropHeight })
            }
            imageNode.width(w)
            imageNode.height(h)
          } else if (fit === 'stretch') {
            imageNode.width(w)
            imageNode.height(h)
          } else {
            const scale = Math.min(w / iw, h / ih)
            imageNode.width(iw * scale)
            imageNode.height(ih * scale)
            imageNode.x((w - iw * scale) / 2)
            imageNode.y((h - ih * scale) / 2)
          }
        }
        imageNode.image(img)
        layer?.draw()
      }
      img.src = el.src
      content.add(imageNode)
    } else if (el.type === 'line') {
      const stroke = String(el.style.stroke || el.style.color || '#111827')
      const dash = el.style.lineStyle === 'dash' ? [6, 4] : el.style.lineStyle === 'dot' ? [2, 3] : el.style.lineStyle === 'dashdot' ? [6, 3, 2, 3] : undefined
      const midY = h / 2
      content.add(new Konva.Line({
        points: [0, midY, w, midY], stroke, strokeWidth, dash,
      }))
      const size = Math.max(2.4 * PPM, strokeWidth * 3)
      arrowHead(content, w, midY, 0, String(el.style.endArrow || 'none'), size, stroke, strokeWidth)
      arrowHead(content, 0, midY, Math.PI, String(el.style.startArrow || 'none'), size, stroke, strokeWidth)
    } else if (el.type === 'ellipse') {
      content.add(shapeNode(el, w, h))
    } else if (el.type === 'table') {
      content.add(tableNode(el, w, h))
    } else {
      content.add(shapeNode(el, w, h))
    }

    group.on('click tap', (event) => {
      event.cancelBubble = true
      if ((event.evt as MouseEvent).detail >= 2) {
        openAdvancedEditor(el)
        return
      }
      const additive = !!(event.evt.ctrlKey || event.evt.metaKey || event.evt.shiftKey)
      if (additive) {
        selectElement(el.id, true)
      } else {
        selectedIds = [el.id]
        selectedId = el.id
        selectedGroupId = el.groupId || ''
      }
      updateSelection()
      layer?.draw()
    })
    group.on('dblclick dbltap', (event) => {
      event.cancelBubble = true
      selectedIds = [el.id]
      selectedId = el.id
      selectedGroupId = el.groupId || ''
      updateSelection()
      openAdvancedEditor(el)
    })
    group.on('dragstart', () => beginDrag(el, group))
    group.on('dragmove', () => moveDrag(el, group))
    group.on('dragend', endDrag)
    group.on('transformend', () => {
      const next = cloneDoc()
      const activeNodes = transformer?.nodes() || [group]
      const activeIds = new Set(activeNodes.map((node) => String(node.id())))
      for (const node of activeNodes) {
        const id = String(node.id())
        const target = next.elements.find((e) => e.id === id)
        if (!target) continue
        let x = node.x() / PPM
        let y = node.y() / PPM
        let w = Math.max(0.5, target.w * node.scaleX())
        let h = Math.max(0.5, target.h * node.scaleY())
        if (snapEnabled) {
          const snap = snapBox(x, y, w, h, activeIds)
          x += snap.dx
          y += snap.dy
          w = Math.round(w / gridMm) * gridMm
          h = Math.round(h / gridMm) * gridMm
        }
        target.x = round(x)
        target.y = round(y)
        target.w = round(w)
        target.h = round(h)
        target.rotation = round(node.rotation())
        node.position({ x: x * PPM, y: y * PPM })
        node.scale({ x: 1, y: 1 })
      }
      clearGuides()
      commit(next)
    })
    return group
  }

  function renderScene() {
    if (!stage || !layer) return
    layer.destroyChildren()
    nodes = new Map()
    view = new Konva.Group()
    layer.add(view)
    const sheetW = px(labelW)
    const sheetH = px(labelH)
    const sheetNode = new Konva.Rect({
      width: sheetW, height: sheetH, fill: '#ffffff', listening: false,
      shadowColor: '#0f172a', shadowBlur: 18, shadowOpacity: 0.16,
      shadowOffset: { x: 0, y: 8 },
    })
    view.add(sheetNode)
    gridGroup = new Konva.Group({ listening: false })
    view.add(gridGroup)
    buildGrid()
    const sorted = [...doc.elements].filter((e) => !e.hidden && !groupHidden(e.groupId)).sort((a, b) => (a.z || 0) - (b.z || 0))
    for (const el of sorted) {
      const node = elementNode(el)
      nodes.set(el.id, node)
      view.add(node)
    }
    guideGroup = new Konva.Group({ listening: false })
    view.add(guideGroup)
    transformer = new Konva.Transformer({
      rotateEnabled: true,
      borderStroke: brandColor(),
      borderDash: [5, 4],
      anchorStroke: brandColor(),
      anchorFill: '#ffffff',
      anchorSize: 9,
      anchorCornerRadius: 2,
      boundBoxFunc: (oldBox, newBox) => (newBox.width < 8 || newBox.height < 8 ? oldBox : newBox),
    })
    view.add(transformer)
    sheetNode.moveToBottom()
    gridGroup.moveToBottom()
    gridGroup.moveUp()
    updateSelection()
    layoutStage()
    layer.draw()
  }

  function updateSelection() {
    if (!transformer) return
    const selection = selectionElements.filter((el) => !el.locked && !groupLocked(el.groupId) && !el.hidden && !groupHidden(el.groupId))
    const activeNodes = selection.map((el) => nodes.get(el.id)).filter((node): node is Konva.Group => !!node)
    if (!activeNodes.length) {
      transformer.nodes([])
      transformer.visible(false)
      return
    }
    transformer.visible(true)
    transformer.nodes(activeNodes)
  }

  function fit() {
    if (!wrap) return
    const maxW = Math.max(200, wrap.clientWidth - (showRulers ? RULER : 0) - 52)
    const maxH = Math.max(200, wrap.clientHeight - (showRulers ? RULER : 0) - 52)
    const next = Math.min(maxW / px(labelW), maxH / px(labelH), MAX_ZOOM)
    zoom = Math.max(MIN_ZOOM, Math.round(next * 100) / 100)
    pan = { x: 0, y: 0 }
  }

  function setZoom(next: number) {
    zoom = Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, Math.round(next * 100) / 100))
  }

  function updateElement(patch: Partial<TemplateElement>) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    Object.assign(target, patch)
    commit(next)
  }

  function updateStyle(patch: Record<string, unknown>) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    target.style = { ...target.style, ...patch }
    commit(next)
  }

  function updateBarcode(patch: Record<string, unknown>) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    target.barcode = { ...(target.barcode || { symbology: 'code128', data: '' }), ...patch }
    commit(next)
  }

  function selectElement(id: string, additive = false) {
    if (additive) {
      selectedIds = selectedIds.includes(id) ? selectedIds.filter((item) => item !== id) : [...selectedIds, id]
      selectedId = selectedIds.includes(id) ? id : (selectedIds[selectedIds.length - 1] || '')
    } else {
      selectedIds = [id]
      selectedId = id
    }
    selectedGroupId = ''
    activeCell = null
    updateSelection()
  }

  function sampleField(name: string) {
    if (!sampleRow) return undefined
    if (name in sampleRow) return sampleRow[name]
    const key = Object.keys(sampleRow).find((item) => item.toLowerCase() === name.toLowerCase())
    return key ? sampleRow[key] : undefined
  }

  function sampleValue(name: string): string | undefined {
    const value = sampleField(name)
    return value === undefined ? undefined : String(value)
  }

  function padNumber(value: number, width: number) {
    const text = String(Math.trunc(value))
    const pad = Math.max(0, Math.min(12, Math.trunc(width || 0)))
    return text.length < pad ? '0'.repeat(pad - text.length) + text : text
  }

  function serialValue(arg = '') {
    const serial = doc.serial || {}
    let start = Number(serial.start ?? 1)
    let step = Number(serial.step ?? 1)
    let pad = Number(serial.padding ?? 0)
    if (!Number.isFinite(start)) start = 1
    if (!Number.isFinite(step) || step === 0) step = 1
    if (arg.trim() !== '' && Number.isFinite(Number(arg))) pad = Number(arg)
    return padNumber(start + (dataRowIndex || 0) * step, pad)
  }

  function formatWhen(format: string, fallback: string) {
    const now = new Date()
    const layout = (format || fallback)
      .replace(/YYYY/g, String(now.getFullYear()))
      .replace(/YY/g, String(now.getFullYear()).slice(-2))
      .replace(/DD/g, String(now.getDate()).padStart(2, '0'))
      .replace(/MM/g, String(now.getMonth() + 1).padStart(2, '0'))
      .replace(/HH/g, String(now.getHours()).padStart(2, '0'))
      .replace(/mm/g, String(now.getMinutes()).padStart(2, '0'))
      .replace(/ss/g, String(now.getSeconds()).padStart(2, '0'))
    return layout
  }


  function resolveTokenValue(rawName: string): string | undefined {
    const name = rawName.trim()
    const direct = sampleValue(name)
    if (direct !== undefined) return direct
    const separator = name.search(/[:,]/)
    const key = (separator >= 0 ? name.slice(0, separator) : name).trim().toLowerCase()
    const arg = separator >= 0 ? name.slice(separator + 1).trim() : ''
    if (key === 'serial' || key === 'serialno' || key === 'seq') return serialValue(arg)
    if (key === 'date' || key === 'today') return formatWhen(arg, 'YYYY-MM-DD')
    if (key === 'time') return formatWhen(arg, 'HH:mm:ss')
    if (key === 'datetime' || key === 'now') return formatWhen(arg, 'YYYY-MM-DD HH:mm:ss')
    return undefined
  }

  function codePreview(pattern: string) {
    return resolveCodePattern(pattern, sampleRow || {}, dataRowIndex || 0, doc.code || {})
  }

  function renderedText(text: string, bindingField?: string) {
    let out = text
    if (bindingField) {
      const value = sampleValue(bindingField)
      if (value !== undefined) out = value
    }
    return out.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (match, token) => {
      const name = String(token).trim()
      if (name.toLowerCase() === 'code') {
        const code = codePreview(doc.code?.pattern || '')
        return code || match
      }
      const value = resolveTokenValue(name)
      return value === undefined ? match : value
    })
  }

  function barcodeIssueFor(el: TemplateElement): string | null {
    if (!el.barcode) return 'Barcode data is missing.'
    const raw = el.barcode.data || ''
    if ((/\{\{/.test(raw) || el.binding?.field) && !sampleRow) return null
    if (el.binding?.field && sampleField(el.binding.field) === undefined) {
      return `Field “${el.binding.field}” not found in the current record. Bind to an available column.`
    }
    const value = renderedText(raw, el.binding?.field)
    return validateBarcodeData(el.barcode.symbology, value)
  }


  function openAdvancedEditor(element: TemplateElement) {
    selectedIds = [element.id]
    selectedId = element.id
    selectedGroupId = element.groupId || ''
    updateSelection()
    if (element.type === 'richtext') {
      richEditorId = element.id
      richEditorOpen = true
    } else if (element.type === 'table') {
      activeCell = { row: 0, col: 0 }
      tableEditorId = element.id
      tableEditorOpen = true
    } else if (element.type === 'text') {
      tick().then(() => {
        const input = document.querySelector('.inspector-scroll .textarea') as HTMLTextAreaElement | null
        input?.focus()
        input?.select()
      })
    } else if (element.type === 'barcode') {
      tick().then(() => {
        const input = document.querySelector('.inspector-scroll input.mono') as HTMLInputElement | null
        input?.focus()
        input?.select()
      })
    }
  }

  function applyRichTextEditor(runs: TextRun[], text: string, stylePatch: Record<string, unknown>) {
    if (!richEditorId) return
    const next = cloneDoc()
    const target = next.elements.find((element) => element.id === richEditorId)
    if (!target) {
      richEditorOpen = false
      richEditorId = ''
      return
    }
    target.type = 'richtext'
    target.runs = runs
    target.text = text
    target.style = { ...target.style, ...stylePatch }
    commit(next)
    richEditorOpen = false
    richEditorId = ''
  }

  function applyTableEditor(table: NonNullable<TemplateElement['table']>) {
    if (!tableEditorId) return
    const next = cloneDoc()
    const target = next.elements.find((element) => element.id === tableEditorId)
    if (!target) return
    target.table = JSON.parse(JSON.stringify(table))
    target.w = round((table.columns || []).reduce((sum, width) => sum + width, 0))
    target.h = round((table.rows || []).reduce((sum, row) => sum + row.heightMm, 0))
    commit(next)
    tableEditorOpen = false
    tableEditorId = ''
  }

  function convertToRichText() {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    if (!target.runs?.length) {
      target.runs = [{
        text: target.text || '',
        bold: target.style.bold,
        italic: target.style.italic,
        underline: target.style.underline,
        fontFamily: target.style.fontFamily,
        fontSizePt: target.style.fontSizePt,
        color: target.style.color,
      }]
    }
    target.type = 'richtext'
    commit(next)
  }


  function richTextNode(el: TemplateElement, w: number, h: number): Konva.Group {
    const group = new Konva.Group({ width: w, height: h })
    group.add(new Konva.Rect({ width: w, height: h, fill: 'rgba(0,0,0,0.001)', listening: true }))
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    if (!ctx) return group
    const baseFamily = el.style.fontFamily || 'Noto Sans'
    const baseSize = ptToPx(el.style.fontSizePt || 10)
    const baseColor = el.style.color || '#111827'
    const items: Array<{
      text: string; width: number; size: number; family: string; bold: boolean; italic: boolean
      underline: boolean; strike: boolean; color: string; sub: boolean; sup: boolean; highlight?: string
    }> = []
    const sourceRuns = el.runs?.length ? el.runs : [{ text: el.text || '' }]
    for (const run of sourceRuns) {
      const family = run.fontFamily || baseFamily
      const size = ptToPx(run.fontSizePt || el.style.fontSizePt || 10) * (run.subscript || run.superscript ? 0.68 : 1)
      const text = renderedText(run.text || '', el.binding?.field)
      ctx.font = `${run.italic ? 'italic ' : ''}${run.bold ? 'bold ' : ''}${size}px "${family}"`
      const tokens = text.match(/\n|[^\S\n]+|[^\s]+/g) || []
      for (const token of tokens) {
        if (token === '\n') {
          items.push({ text: '\n', width: 0, size, family, bold: !!run.bold, italic: !!run.italic, underline: !!run.underline, strike: !!run.strikethrough, color: run.color || baseColor, sub: !!run.subscript, sup: !!run.superscript, highlight: run.highlight })
          continue
        }
        items.push({
          text: token,
          width: ctx.measureText(token).width,
          size, family, bold: !!run.bold, italic: !!run.italic,
          underline: !!run.underline, strike: !!run.strikethrough,
          color: run.color || baseColor, sub: !!run.subscript, sup: !!run.superscript,
          highlight: run.highlight,
        })
      }
    }
    const lines: typeof items[] = [[]]
    let currentWidth = 0
    for (const item of items) {
      if (item.text === '\n') {
        lines.push([])
        currentWidth = 0
        continue
      }
      if (currentWidth + item.width > w && lines[lines.length - 1].length > 0 && item.text.trim() !== '') {
        lines.push([])
        currentWidth = 0
      }
      lines[lines.length - 1].push(item)
      currentWidth += item.width
    }
    if (lines.length > 1 && lines[lines.length - 1].length === 0) lines.pop()
    const maxSize = Math.max(baseSize, ...items.map((item) => item.size))
    const spacing = el.style.lineSpacing && el.style.lineSpacing > 0 ? el.style.lineSpacing : 1
    const lineHeight = maxSize * 1.25 * spacing
    const totalHeight = lines.length * lineHeight
    let startY = 0
    if (el.style.verticalAlign === 'middle') startY = (h - totalHeight) / 2
    else if (el.style.verticalAlign === 'bottom') startY = h - totalHeight
    lines.forEach((line, lineIndex) => {
      const lineWidth = line.reduce((sum, item) => sum + item.width, 0)
      let x = 0
      if (el.style.align === 'center') x = (w - lineWidth) / 2
      else if (el.style.align === 'right') x = w - lineWidth
      const lineY = startY + lineIndex * lineHeight
      for (const item of line) {
        const yShift = item.sup ? -item.size * 0.36 : item.sub ? item.size * 0.2 : 0
        const y = lineY + (lineHeight - item.size * 1.18) / 2 + yShift
        if (item.highlight) {
          group.add(new Konva.Rect({ x, y, width: item.width, height: item.size * 1.18, fill: item.highlight, listening: false }))
        }
        const decoration = [item.underline ? 'underline' : '', item.strike ? 'line-through' : ''].filter(Boolean).join(' ')
        group.add(new Konva.Text({
          x, y, text: item.text, fontFamily: item.family, fontSize: item.size,
          fontStyle: [item.bold ? 'bold' : '', item.italic ? 'italic' : ''].filter(Boolean).join(' ') || 'normal',
          textDecoration: decoration || undefined, fill: item.color, wrap: 'none', listening: false,
        }))
        x += item.width
      }
    })
    return group
  }

  function updateTableCellBinding(rowIndex: number, colIndex: number, field: string) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const cell = target?.table?.rows?.[rowIndex]?.cells[colIndex]
    if (!cell) return
    if (field) cell.binding = { field }
    else delete cell.binding
    commit(next)
  }

  function updateTableCellAlign(rowIndex: number, colIndex: number, align: string) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const cell = target?.table?.rows?.[rowIndex]?.cells[colIndex]
    if (!cell) return
    if (align) cell.align = align
    else delete cell.align
    commit(next)
  }

  function updateTableCellProps(rowIndex: number, colIndex: number, patch: Record<string, unknown>) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const cell = target?.table?.rows?.[rowIndex]?.cells[colIndex]
    if (!cell) return
    Object.assign(cell, patch)
    commit(next)
  }

  function updateTableRowHeight(index: number, value: number) {
    if (!selected?.table?.rows?.[index]) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const rows = target?.table?.rows
    const row = rows?.[index]
    if (!target?.table || !rows || !row) return
    row.heightMm = Math.max(1, Math.round(value * 10) / 10)
    target.h = round(rows.reduce((sum, item) => sum + item.heightMm, 0))
    commit(next)
  }

  function updateTableDefaults(patch: Record<string, unknown>) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target?.table) return
    target.table = { ...target.table, ...patch }
    commit(next)
  }

  async function toggleFullscreen() {
    fullscreen = !fullscreen
    if (shellEl) {
      shellEl.scrollTop = 0
      shellEl.scrollLeft = 0
    }
    await tick()
    requestAnimationFrame(() => {
      layoutStage(true)
      setTimeout(() => layoutStage(true), 80)
    })
  }

  function beginRenamePage(index: number) {
    if (!multiPageEnabled) return
    renamingPage = index
    pageNameDraft = pages[index]?.name || ''
    void tick().then(() => pageRenameInput?.focus())
  }

  function commitRenamePage() {
    if (renamingPage < 0) return
    const index = renamingPage
    renamingPage = -1
    const next = pageNameDraft.trim()
    if (next) onRenamePage?.(index, next)
  }

  function updateDocField(patch: Record<string, unknown>) {
    const next = cloneDoc()
    Object.assign(next, patch)
    commit(next)
  }

  function resetCustomFontState() {
    fontError = ''
    fontMessage = ''
    void loadFonts()
  }

  function editorUsesOpenMonoNerd(): boolean {
    const matches = (value: unknown) => typeof value === 'string' && value.trim().toLowerCase() === 'openmono nerd'
    for (const element of doc.elements) {
      if (matches(element.style?.fontFamily)) return true
      for (const run of element.runs || []) if (matches(run.fontFamily)) return true
      for (const row of element.table?.rows || []) {
        for (const cell of row.cells || []) {
          if (matches(cell.fontFamily)) return true
          for (const run of cell.runs || []) if (matches(run.fontFamily)) return true
        }
      }
    }
    return false
  }

  async function ensureOpenMonoFace(): Promise<void> {
    if (typeof document === 'undefined' || !document.fonts) return
    if (!openMonoFacePromise) {
      openMonoFacePromise = Promise.all([
        document.fonts.load('16px "OpenMono Nerd"'),
        document.fonts.load('bold 16px "OpenMono Nerd"'),
        document.fonts.load('italic 16px "OpenMono Nerd"'),
        document.fonts.load('bold italic 16px "OpenMono Nerd"'),
      ]).then(() => {
        fontVersion += 1
      }).catch(() => {
        openMonoFacePromise = null
      })
    }
    await openMonoFacePromise
  }

  async function loadFonts() {
    const out = await api.listFonts()
    if (Array.isArray(out.items) && out.items.length) fonts = [...new Set(out.items)].sort((a, b) => a.localeCompare(b))
    customFonts = out.custom || []
    for (const item of customFonts) {
      try {
        const face = new FontFace(item.name, `url("${item.url}")`)
        await face.load()
        document.fonts.add(face)
      } catch {
        // The server can still render the font even if this browser rejects it.
      }
    }
    fontVersion++
  }

  async function onFontFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    uploadingFont = true
    fontError = ''
    fontMessage = ''
    try {
      const result = await api.uploadFont(file)
      await loadFonts()
      fontMessage = `Font “${result.name}” is available on the server.`
    } catch (err) {
      fontError = err instanceof ApiError ? err.message : String(err)
    } finally {
      uploadingFont = false
    }
  }

  async function removeFont(name: string) {
    if (!window.confirm(`Remove font “${name}” from the server?`)) return
    fontError = ''
    fontMessage = ''
    try {
      await api.deleteFont(name)
      await loadFonts()
      fontMessage = `Font “${name}” removed.`
    } catch (err) {
      fontError = err instanceof ApiError ? err.message : String(err)
    }
  }

  function updateSerial(patch: Record<string, unknown>) {
    const next = cloneDoc()
    next.serial = { ...(next.serial || {}), ...patch }
    commit(next)
  }

  function updateCodeRule(patch: Record<string, unknown>) {
    const next = cloneDoc()
    next.code = { ...(next.code || {}), ...patch }
    commit(next)
  }



  function selectGroup(group: LayerGroup) {
    selectedIds = []
    selectedGroupId = group.id
    const first = doc.elements.find((e) => e.groupId === group.id)
    selectedId = first?.id || ''
    updateSelection()
    layer?.draw()
  }

  function groupMembers(groupId: string) {
    return doc.elements.filter((e) => e.groupId === groupId)
  }

  function createGroup() {
    if (!selectionElements.length) return
    const next = cloneDoc()
    next.groups = next.groups || []
    const id = `grp_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 5)}`
    const group: LayerGroup = { id, name: `Group ${next.groups.length + 1}` }
    next.groups.push(group)
    for (const element of selectionElements) {
      const target = next.elements.find((e) => e.id === element.id)
      if (target) target.groupId = id
    }
    selectedGroupId = id
    commit(next)
  }

  function focusSelect(node: HTMLInputElement) {
    node.focus()
    node.select()
  }

  function renameGroup(group: LayerGroup, name: string) {
    const trimmed = name.trim()
    if (!trimmed) return
    const next = cloneDoc()
    const target = next.groups?.find((g) => g.id === group.id)
    if (!target) return
    target.name = trimmed
    renamingGroupId = ''
    commit(next)
  }

  function ungroup(group: LayerGroup) {
    const next = cloneDoc()
    for (const element of next.elements) {
      if (element.groupId === group.id) element.groupId = undefined
    }
    next.groups = (next.groups || []).filter((g) => g.id !== group.id)
    if (selectedGroupId === group.id) selectedGroupId = ''
    commit(next)
  }

  function toggleGroup(group: LayerGroup, key: 'hidden' | 'locked' | 'collapsed') {
    const next = cloneDoc()
    const target = next.groups?.find((g) => g.id === group.id)
    if (!target) return
    target[key] = !target[key]
    commit(next)
  }

  function setSelectedGroup(groupId: string) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    if (groupId) target.groupId = groupId
    else delete target.groupId
    selectedGroupId = ''
    commit(next)
  }

  function previewDocFor(index: number): EditorDoc {
    if (index === pageIndex) return doc
    return pageEntries?.find((entry) => entry.index === index)?.doc || doc
  }

  function previewPageName(index: number): string {
    return pageEntries?.find((entry) => entry.index === index)?.name || pages[index]?.name || `Page ${index + 1}`
  }

  function previewRecordData(): Record<string, unknown> {
    const row = previewRows[previewIndex] || {}
    const pattern = previewDocFor(previewPageIndex).code?.pattern?.trim()
    return pattern ? { ...row, code: resolveCodePattern(pattern, row, previewIndex, previewDocFor(previewPageIndex).code || {}) } : row
  }

  function previewTargetDpi(target: EditorDoc): number {
    const widthMm = Math.max(1, Number(target.size?.widthMm) || 1)
    const heightMm = Math.max(1, Number(target.size?.heightMm) || 1)
    const modalWidth = Math.min(940, Math.max(320, window.innerWidth - 32))
    const frameWidth = previewFrameEl ? previewFrameEl.clientWidth - 32 : modalWidth - 66
    const targetWidth = Math.max(80, frameWidth)
    const targetHeight = Math.max(80, window.innerHeight * 0.62)
    const pxPerMm = Math.min(targetWidth / widthMm, targetHeight / heightMm)
    const displayDpi = pxPerMm * 25.4
    const dpr = Math.min(2, Math.max(1, window.devicePixelRatio || 1))
    const wanted = Math.ceil((displayDpi * dpr * 1.1) / 5) * 5
    const docDpi = Math.max(1, Number(target.dpi) || 203)
    return Math.min(docDpi, Math.max(36, wanted))
  }

  async function refreshPreview() {
    const seq = ++previewSeq
    previewError = ''
    previewLoading = true
    try {
      const target = previewDocFor(previewPageIndex)
      const previewDoc = { ...target, dpi: previewTargetDpi(target) }
      const result = await api.exportMedia(templateId, previewDoc, previewRecordData(), 'png', previewIndex)
      const url = URL.createObjectURL(result.blob)
      await new Promise<void>((resolve, reject) => {
        const image = new Image()
        image.onload = () => resolve()
        image.onerror = () => reject(new Error('Could not decode preview image'))
        image.src = url
      })
      if (seq !== previewSeq || !previewOpen) {
        URL.revokeObjectURL(url)
        return
      }
      const previous = previewUrl
      previewUrl = url
      if (previous) URL.revokeObjectURL(previous)
    } catch (error) {
      if (seq === previewSeq) previewError = error instanceof Error ? error.message : String(error)
    } finally {
      if (seq === previewSeq) previewLoading = false
    }
  }

  async function openPreview() {
    if (previewUrl) URL.revokeObjectURL(previewUrl)
    previewUrl = ''
    previewError = ''
    const rows = dataRows
    previewHasData = rows.length > 0
    previewRows = rows.length ? rows.map((row) => ({ ...row })) : [{}]
    previewIndex = Math.min(previewRows.length - 1, Math.max(0, dataRowIndex || 0))
    previewPageIndex = pageIndex
    previewOpen = true
    await tick()
    if (!previewOpen) return
    await refreshPreview()
  }

  function closePreview() {
    previewSeq += 1
    previewOpen = false
    previewLoading = false
    previewError = ''
    if (previewUrl) URL.revokeObjectURL(previewUrl)
    previewUrl = ''
  }

  function gotoPreview(index: number) {
    if (!previewRows.length) return
    previewIndex = Math.max(0, Math.min(previewRows.length - 1, index))
    dataRowIndex = previewIndex
    void refreshPreview()
  }

  function stepPreview(delta: number) {
    if (previewRows.length < 2) return
    gotoPreview((previewIndex + delta + previewRows.length) % previewRows.length)
  }

  function gotoPreviewPage(index: number) {
    if (!validationPages.some((entry) => entry.index === index)) return
    previewPageIndex = index
    void refreshPreview()
  }

  async function openDataPanel() {
    dataOpen = true
    dataError = ''
    if (connectorsLoaded) {
      if (!dataConnectorId && connectors.length) dataConnectorId = connectors[0].id
      if (dataConnectorId && dataRows.length === 0) await loadData()
      return
    }
    dataLoading = true
    try {
      const result = await api.listConnectors()
      connectors = result.items.filter((item) => item.status !== 'disabled')
      connectorsLoaded = true
      if (!dataConnectorId && connectors.length) {
        dataConnectorId = connectors[0].id
      }
      if (dataConnectorId) await loadData()
    } catch (err) {
      dataError = err instanceof ApiError ? err.message : String(err)
    } finally {
      dataLoading = false
    }
  }

  async function loadData() {
    if (!dataConnectorId) return
    dataLoading = true
    dataError = ''
    try {
      const preview = await api.previewSavedConnector(dataConnectorId, { limit: 20 })
      dataColumns = preview.columns.map((column) => ({ name: column.name, type: column.type }))
      dataRows = (preview.rows || []).map((row) => ({ ...row }))
      dataRowIndex = 0
    } catch (err) {
      dataRows = []
      dataColumns = []
      dataRowIndex = 0
      dataError = err instanceof ApiError ? err.message : String(err)
    } finally {
      dataLoading = false
    }
  }

  function selectDataConnector(id: string) {
    dataConnectorId = id
    dataRows = []
    dataColumns = []
    dataRowIndex = 0
    dataError = ''
  }

  function gotoStatusRecord(index: number) {
    if (!dataRows.length) return
    dataRowIndex = Math.max(0, Math.min(dataRows.length - 1, index))
  }

  function bindSelectedField(field: string) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    target.binding = { field }
    commit(next)
  }

  function clearSelectedBinding() {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    delete target.binding
    commit(next)
  }

  function insertToken(field: string) {
    if (!selected) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target) return
    if (target.type === 'barcode') {
      target.barcode = { ...(target.barcode || { symbology: 'code128', data: '' }), data: `{{${field}}}` }
    } else {
      target.text = `${target.text || ''}{{${field}}}`
    }
    commit(next)
  }

  function toggleHidden(el: TemplateElement) {
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === el.id)
    if (!target) return
    target.hidden = !target.hidden
    commit(next)
  }

  function toggleLocked(el: TemplateElement) {
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === el.id)
    if (!target) return
    target.locked = !target.locked
    commit(next)
  }

  function copySelected(remove = false) {
    const selection = selectionElements
    if (!selection.length) return
    const groupIds = new Set(selection.map((element) => element.groupId).filter(Boolean) as string[])
    clipboard = {
      elements: JSON.parse(JSON.stringify(selection)) as TemplateElement[],
      groups: JSON.parse(JSON.stringify((doc.groups || []).filter((group) => groupIds.has(group.id)))) as LayerGroup[],
    }
    pasteCount = 0
    if (remove) deleteSelected()
  }

  function pasteClipboard() {
    if (!clipboard?.elements.length) return
    const next = cloneDoc()
    next.groups = next.groups || []
    const groupMap = new Map<string, string>()
    for (const group of clipboard.groups) {
      const id = `grp_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 5)}`
      groupMap.set(group.id, id)
      next.groups.push({ ...group, id, name: `${group.name} copy` })
    }
    pasteCount++
    const offset = 4 + (pasteCount - 1) * 1.5
    let topZ = Math.max(0, ...next.elements.map((element) => element.z || 0))
    const ids: string[] = []
    for (const source of clipboard.elements) {
      const copy = JSON.parse(JSON.stringify(source)) as TemplateElement
      copy.id = `el_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
      copy.name = `${source.name || source.type} copy`
      copy.x = round(Math.min(labelW - copy.w, source.x + offset))
      copy.y = round(Math.min(labelH - copy.h, source.y + offset))
      copy.z = ++topZ
      if (copy.groupId && groupMap.has(copy.groupId)) copy.groupId = groupMap.get(copy.groupId)
      next.elements.push(copy)
      ids.push(copy.id)
    }
    selectedIds = ids
    selectedId = ids[0] || ''
    selectedGroupId = ''
    commit(next)
  }

  function selectAll() {
    const ids = doc.elements
      .filter((element) => !element.hidden && !groupHidden(element.groupId))
      .map((element) => element.id)
    selectedIds = ids
    selectedId = ids[0] || ''
    selectedGroupId = ''
    updateSelection()
  }

  function duplicateSelected() {
    const selection = selectionElements
    if (!selection.length) return
    const next = cloneDoc()
    let topZ = Math.max(0, ...next.elements.map((e) => e.z || 0))
    let activeGroup: string | undefined
    if (selectedGroup) {
      activeGroup = `grp_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 5)}`
      next.groups = next.groups || []
      next.groups.push({ ...selectedGroup, id: activeGroup, name: `${selectedGroup.name} copy` })
    }
    let firstId = ''
    for (const element of selection) {
      const source = next.elements.find((e) => e.id === element.id)
      if (!source) continue
      const copy = JSON.parse(JSON.stringify(source)) as TemplateElement
      copy.id = `el_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
      copy.name = `${source.name || source.type} copy`
      copy.x = round(source.x + 2)
      copy.y = round(source.y + 2)
      copy.z = ++topZ
      if (activeGroup) copy.groupId = activeGroup
      next.elements.push(copy)
      firstId = firstId || copy.id
    }
    selectedId = firstId
    selectedIds = firstId ? [firstId] : []
    if (activeGroup) selectedGroupId = activeGroup
    commit(next)
  }

  function reorderSelected(delta: number) {
    if (!selected) return
    const next = cloneDoc()
    const ordered = [...next.elements].sort((a, b) => (a.z || 0) - (b.z || 0))
    const index = ordered.findIndex((e) => e.id === selected.id)
    const swap = index + delta
    if (index < 0 || swap < 0 || swap >= ordered.length) return
    const tmp = ordered[index]
    ordered[index] = ordered[swap]
    ordered[swap] = tmp
    ordered.forEach((element, i) => {
      const target = next.elements.find((e) => e.id === element.id)
      if (target) target.z = i + 1
    })
    commit(next)
  }

  function alignSelected(kind: 'left' | 'centerX' | 'right' | 'top' | 'middleY' | 'bottom') {
    const selection = selectionElements
    if (!selection.length) return
    const next = cloneDoc()
    const targets = selection.map((element) => next.elements.find((e) => e.id === element.id)).filter((e): e is TemplateElement => !!e)
    if (!targets.length) return
    const minX = Math.min(...targets.map((e) => e.x))
    const maxX = Math.max(...targets.map((e) => e.x + e.w))
    const minY = Math.min(...targets.map((e) => e.y))
    const maxY = Math.max(...targets.map((e) => e.y + e.h))
    let dx = 0
    let dy = 0
    if (kind === 'left') dx = -minX
    if (kind === 'centerX') dx = round((labelW - (maxX - minX)) / 2 - minX)
    if (kind === 'right') dx = round(labelW - (maxX - minX) - minX)
    if (kind === 'top') dy = -minY
    if (kind === 'middleY') dy = round((labelH - (maxY - minY)) / 2 - minY)
    if (kind === 'bottom') dy = round(labelH - (maxY - minY) - minY)
    for (const target of targets) {
      target.x = round(target.x + dx)
      target.y = round(target.y + dy)
    }
    commit(next)
  }

  function updateTableCell(rowIndex: number, colIndex: number, text: string) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const cell = target?.table?.rows?.[rowIndex]?.cells[colIndex]
    if (!cell) return
    cell.text = text
    delete cell.runs
    commit(next)
  }

  function addTableRow() {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const rows = target?.table?.rows
    if (!target?.table || !rows) return
    const columns = target.table.columns?.length || 2
    const lastHeight = rows[rows.length - 1]?.heightMm || 6
    rows.push({
      heightMm: lastHeight,
      cells: Array.from({ length: columns }, () => ({ text: '' })),
    })
    target.h = round(rows.reduce((sum, row) => sum + row.heightMm, 0))
    commit(next)
  }

  function removeTableRow(index: number) {
    if (!selected?.table?.rows || selected.table.rows.length <= 1) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    const rows = target?.table?.rows
    if (!target?.table || !rows) return
    rows.splice(index, 1)
    target.h = round(rows.reduce((sum, row) => sum + row.heightMm, 0))
    commit(next)
  }

  function addTableColumn() {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target?.table) return
    target.table.columns = [...(target.table.columns || []), 20]
    for (const row of target.table.rows || []) row.cells.push({ text: '' })
    target.w = round((target.table.columns || []).reduce((sum, width) => sum + width, 0))
    commit(next)
  }

  function removeTableColumn(index: number) {
    if (!selected?.table || (selected.table.columns?.length || 0) <= 1) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target?.table) return
    target.table.columns?.splice(index, 1)
    for (const row of target.table.rows || []) row.cells.splice(index, 1)
    target.w = round((target.table.columns || []).reduce((sum, width) => sum + width, 0))
    commit(next)
  }

  function updateTableColumn(index: number, value: number) {
    if (!selected?.table) return
    const next = cloneDoc()
    const target = next.elements.find((e) => e.id === selected.id)
    if (!target?.table?.columns) return
    target.table.columns[index] = Math.max(2, value)
    target.w = round(target.table.columns.reduce((sum, width) => sum + width, 0))
    commit(next)
  }

  function setSizePreset(id: string) {
    const preset = SIZE_PRESETS.find((item) => item.id === id)
    if (!preset) return
    const next = cloneDoc()
    const landscape = (next.layout?.orientation || 'portrait') === 'landscape'
    const widthMm = landscape ? Math.max(preset.w, preset.h) : Math.min(preset.w, preset.h)
    const heightMm = landscape ? Math.min(preset.w, preset.h) : Math.max(preset.w, preset.h)
    next.size = { widthMm, heightMm }
    if (next.layout) {
      next.layout = next.layout.media === 'label'
        ? { ...next.layout, mediaWidthMm: widthMm, mediaHeightMm: heightMm }
        : { ...next.layout }
    }
    commit(next)
  }

  function setOrientation(orientation: 'portrait' | 'landscape') {
    const next = cloneDoc()
    const landscape = orientation === 'landscape'
    const portraitNow = next.size.widthMm <= next.size.heightMm
    if ((landscape && portraitNow) || (!landscape && !portraitNow)) {
      next.size = { widthMm: next.size.heightMm, heightMm: next.size.widthMm }
    }
    if (next.layout) {
      let mediaW = Number(next.layout.mediaWidthMm || next.size.widthMm)
      let mediaH = Number(next.layout.mediaHeightMm || next.size.heightMm)
      if ((landscape && mediaW < mediaH) || (!landscape && mediaW > mediaH)) {
        ;[mediaW, mediaH] = [mediaH, mediaW]
      }
      next.layout = { ...next.layout, orientation, mediaWidthMm: mediaW, mediaHeightMm: mediaH }
    }
    commit(next)
  }

  function updateDocSize(widthMm: number, heightMm: number, dpi: number) {
    const next = cloneDoc()
    const width = Math.max(10, round(widthMm))
    const height = Math.max(10, round(heightMm))
    next.size = { ...next.size, widthMm: width, heightMm: height }
    next.dpi = Math.max(72, Math.min(1200, Math.round(dpi || next.dpi || 203)))
    if (next.layout && (next.layout.media === 'label' || next.layout.media === 'custom')) {
      next.layout = { ...next.layout, mediaWidthMm: width, mediaHeightMm: height }
    }
    commit(next)
  }

  function updateTextSelectionStyle(patch: Record<string, unknown>) {
    const targets = selectionElements.filter((element) => element.type === 'text')
    if (!targets.length) return
    const next = cloneDoc()
    let changed = false
    for (const source of targets) {
      const target = next.elements.find((element) => element.id === source.id)
      if (!target) continue
      target.style = { ...target.style, ...patch }
      changed = true
    }
    if (changed) commit(next)
  }

  function setStyleFlag(key: 'bold' | 'italic' | 'underline', value: boolean) {
    updateTextSelectionStyle({ [key]: value })
  }

  function shapeIcon(shape?: string) {
    switch ((shape || 'rect').toLowerCase()) {
      case 'roundrect': case 'roundedrect': case 'rounded': return 'shapeRounded'
      case 'ellipse': case 'circle': case 'oval': return 'shapeEllipse'
      case 'triangle': case 'righttriangle': return 'shapeTriangle'
      case 'diamond': case 'rhombus': return 'shapeDiamond'
      case 'pentagon': return 'shapePentagon'
      case 'hexagon': return 'shapeHexagon'
      case 'star': case 'star5': return 'shapeStar'
      case 'arrowright': case 'arrow': return 'shapeArrow'
      default: return 'shapeRect'
    }
  }

  function layerIcon(type: string, shape?: string) {
    if (type === 'text' || type === 'richtext') return 'text'
    if (type === 'barcode') return 'barcode'
    if (type === 'image') return 'image'
    if (type === 'line') return 'shapeLine'
    if (type === 'ellipse') return 'shapeEllipse'
    if (type === 'table') return 'grid'
    return shapeIcon(shape)
  }

  function addElement(kind: 'text' | 'richtext' | 'rect' | 'roundrect' | 'ellipse' | 'triangle' | 'diamond' | 'pentagon' | 'hexagon' | 'star' | 'arrowright' | 'line' | 'barcode' | 'qr' | 'image' | 'table', src?: string, assetId?: string) {
    const next = cloneDoc()
    const z = Math.max(0, ...next.elements.map((e) => e.z || 0)) + 1
    const id = `el_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
    const base: TemplateElement = {
      id, type: 'text', name: 'Text', x: round(labelW / 2 - 20), y: round(labelH / 2 - 4),
      w: 40, h: 8, rotation: 0, z, style: { fontFamily: 'Noto Sans', fontSizePt: 10, color: '#111827', align: 'left', verticalAlign: 'top' },
      text: 'New text',
    }
    if (kind === 'richtext') {
      base.type = 'richtext'; base.name = 'Rich text'; base.text = 'Rich text\nSecond line'
      base.w = 50; base.h = 14; base.x = round(labelW / 2 - 25); base.y = round(labelH / 2 - 7)
      base.runs = [
        { text: 'Rich text', bold: true, fontSizePt: 12, color: '#111827' },
        { text: '\nSecond line', fontSizePt: 9, color: '#475467' },
      ]
    } else if (kind === 'rect' || kind === 'roundrect' || kind === 'triangle' || kind === 'diamond' || kind === 'pentagon' || kind === 'hexagon' || kind === 'star' || kind === 'arrowright') {
      const shapeNames: Record<string, string> = {
        rect: 'Rectangle', roundrect: 'Rounded rectangle', triangle: 'Triangle', diamond: 'Diamond',
        pentagon: 'Pentagon', hexagon: 'Hexagon', star: 'Star', arrowright: 'Arrow',
      }
      base.type = 'rect'; base.name = shapeNames[kind] || 'Shape'; base.shape = kind === 'rect' ? undefined : kind
      base.style = { fill: '#ffffff', stroke: '#111827', strokeWidthMm: 0.3 }
      if (kind === 'roundrect') base.style.cornerRadiusMm = 3
      base.w = 35; base.h = 20; base.y = round(labelH / 2 - 10)
    } else if (kind === 'ellipse') {
      base.type = 'ellipse'; base.name = 'Ellipse'; base.style = { fill: '#ffffff', stroke: '#111827', strokeWidthMm: 0.3 }
      base.w = 30; base.h = 20; base.y = round(labelH / 2 - 10)
    } else if (kind === 'line') {
      base.type = 'line'; base.name = 'Line'; base.style = { stroke: '#111827', strokeWidthMm: 0.3 }
      base.w = 40; base.h = 0
    } else if (kind === 'barcode' || kind === 'qr') {
      base.type = 'barcode'; base.name = kind === 'qr' ? 'QR Code' : 'Barcode'
      base.w = kind === 'qr' ? 20 : 45; base.h = kind === 'qr' ? 20 : 15
      base.x = round(labelW / 2 - base.w / 2); base.y = round(labelH / 2 - base.h / 2)
      base.style = { color: '#111827' }
      base.barcode = { symbology: kind === 'qr' ? 'qr' : 'code128', data: kind === 'qr' ? 'https://sld.local' : '000123', showText: kind !== 'qr' }
    } else if (kind === 'table') {
      base.type = 'table'; base.name = 'Table'; base.w = 80; base.h = 30
      base.x = round(labelW / 2 - 40); base.y = round(labelH / 2 - 15)
      base.style = { fontFamily: 'Noto Sans', fontSizePt: 8, color: '#111827' }
      base.table = {
        columns: [40, 40], headerRows: 1, borderColor: '#cbd5e1', borderWidthMm: 0.2,
        rows: [
          { heightMm: 6, cells: [{ text: 'Header 1', bold: true }, { text: 'Header 2', bold: true }] },
          { heightMm: 6, cells: [{ text: '' }, { text: '' }] },
        ],
      }
    } else if (kind === 'image' && src) {
      base.type = 'image'; base.name = 'Image'; base.src = src
      if (assetId) base.assetId = assetId
      base.w = 30; base.h = 20; base.style = {}
    }
    next.elements.push(base)
    selectedId = id
    selectedIds = [id]
    selectedGroupId = ''
    commit(next)
  }

  function insertSvgIcon(name: string, src: string) {
    const next = cloneDoc()
    const z = Math.max(0, ...next.elements.map((e) => e.z || 0)) + 1
    const id = `el_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
    const size = Math.round(Math.min(18, Math.max(8, Math.min(labelW, labelH) * 0.18)) * 10) / 10
    const element: TemplateElement = {
      id,
      type: 'image',
      name: `Icon ${name}`,
      x: round((labelW - size) / 2),
      y: round((labelH - size) / 2),
      w: size,
      h: size,
      rotation: 0,
      z,
      style: { imageFit: 'contain' },
      src,
    }
    next.elements.push(element)
    selectedId = id
    selectedIds = [id]
    selectedGroupId = ''
    commit(next)
  }

  function insertCharacter(char: string, name?: string, family = 'OpenMono Nerd') {
    const next = cloneDoc()
    const z = Math.max(0, ...next.elements.map((e) => e.z || 0)) + 1
    const id = `el_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
    const fontSizePt = Math.round(Math.min(36, Math.max(12, Math.min(labelW, labelH) * 0.3)) * 2) / 2
    const glyphH = fontSizePt * 0.3528
    const w = Math.round(Math.max(8, glyphH * 1.8) * 10) / 10
    const h = Math.round(Math.max(6, glyphH * 1.4) * 10) / 10
    const element: TemplateElement = {
      id,
      type: 'text',
      name: `Character ${name || char}`,
      x: round((labelW - w) / 2),
      y: round((labelH - h) / 2),
      w,
      h,
      rotation: 0,
      z,
      style: { fontFamily: family, fontSizePt, color: '#111827', align: 'center', verticalAlign: 'middle' },
      text: char,
    }
    next.elements.push(element)
    selectedId = id
    selectedIds = [id]
    selectedGroupId = ''
    commit(next)
    if (family.toLowerCase() === 'openmono nerd') void ensureOpenMonoFace()
  }

  async function onImageFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    uploadingImage = true
    try {
      const asset = await api.uploadTemplateAsset(templateId, file)
      addElement('image', asset.url, asset.assetId)
    } catch (err) {
      onerror?.(err instanceof ApiError ? err.message : String(err))
    } finally {
      uploadingImage = false
    }
  }

  function deleteSelected() {
    const selection = selectionElements
    if (!selection.length) return
    const next = cloneDoc()
    const ids = new Set(selection.map((e) => e.id))
    next.elements = next.elements.filter((e) => !ids.has(e.id))
    if (selectedGroup) {
      next.groups = (next.groups || []).filter((g) => g.id !== selectedGroup.id)
      selectedGroupId = ''
    }
    selectedId = ''
    selectedIds = []
    commit(next)
  }

  function handleKey(event: KeyboardEvent) {
    if (event.defaultPrevented || blockedByAppModal) return
    if (previewOpen) {
      if (event.key === 'Escape') {
        event.preventDefault()
        closePreview()
      } else if (event.key === 'ArrowLeft') {
        event.preventDefault()
        stepPreview(-1)
      } else if (event.key === 'ArrowRight') {
        event.preventDefault()
        stepPreview(1)
      }
      return
    }
    if (event.key === 'Escape') {
      if (dataOpen) {
        event.preventDefault()
        dataOpen = false
        return
      }
      if (settingsOpen) {
        event.preventDefault()
        settingsOpen = false
        return
      }
      if (helpOpen) {
        event.preventDefault()
        helpOpen = false
        return
      }
      if (validationOpen) {
        event.preventDefault()
        validationOpen = false
        return
      }
      if (exportOpen) {
        event.preventDefault()
        exportOpen = false
        return
      }
      if (richEditorOpen) {
        event.preventDefault()
        richEditorOpen = false
        richEditorId = ''
        return
      }
      if (tableEditorOpen) {
        event.preventDefault()
        tableEditorOpen = false
        tableEditorId = ''
        return
      }
    }
    const target = event.target as HTMLElement
    const editing = !!(target?.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target?.tagName || ''))
    if (editing || richEditorOpen || tableEditorOpen || helpOpen || settingsOpen || dataOpen) {
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z') {
      event.preventDefault()
      if (event.shiftKey) redo()
      else undo()
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'y') {
      event.preventDefault()
      redo()
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'd') {
      event.preventDefault()
      duplicateSelected()
      return
    }
    if (event.key === 'F1') {
      event.preventDefault()
      helpOpen = !helpOpen
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a') {
      event.preventDefault()
      selectAll()
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'c') {
      event.preventDefault()
      copySelected()
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'x') {
      event.preventDefault()
      copySelected(true)
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'v') {
      event.preventDefault()
      pasteClipboard()
      return
    }
    if ((event.ctrlKey || event.metaKey) && (event.key === '=' || event.key === '+')) {
      event.preventDefault()
      setZoom(zoom + 0.1)
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key === '-') {
      event.preventDefault()
      setZoom(zoom - 0.1)
      return
    }
    if ((event.ctrlKey || event.metaKey) && event.key === '0') {
      event.preventDefault()
      fit()
      return
    }
    if (event.key === 'Escape') {
      selectedId = ''
      selectedIds = []
      selectedGroupId = ''
      updateSelection()
      return
    }
    if (event.key === 'Delete' || event.key === 'Backspace') {
      event.preventDefault()
      deleteSelected()
      return
    }
    if (selectionElements.length && ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
      event.preventDefault()
      const step = event.shiftKey ? 5 : event.altKey ? 0.1 : 1
      const next = cloneDoc()
      const ids = new Set(selectionElements.map((e) => e.id))
      for (const target of next.elements) {
        if (!ids.has(target.id)) continue
        if (event.key === 'ArrowLeft') target.x = round(target.x - step)
        if (event.key === 'ArrowRight') target.x = round(target.x + step)
        if (event.key === 'ArrowUp') target.y = round(target.y - step)
        if (event.key === 'ArrowDown') target.y = round(target.y + step)
      }
      commit(next)
    }
  }

  onMount(() => {
    let disposed = false
    onready?.({
      undo,
      redo,
      cut: () => copySelected(true),
      copy: () => copySelected(false),
      paste: pasteClipboard,
      duplicate: duplicateSelected,
      remove: deleteSelected,
      selectAll,
      openSettings: () => { settingsOpen = true },
      openHelp: () => { helpOpen = true },
      toggleFullscreen,
      openValidation,
      openDataPanel,
      openPreview,
      insertSvgIcon,
      insertCharacter,
      resetFonts: resetCustomFontState,
    })
    let resizeObserver: ResizeObserver | undefined
    let removeViewportListeners: (() => void) | undefined
    const handleSpaceDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement
      if (target?.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target?.tagName || '')) return
      if (richEditorOpen || tableEditorOpen || helpOpen || settingsOpen || dataOpen || previewOpen) return
      if (event.code === 'Space') {
        spacePressed = true
        event.preventDefault()
        if (stage) stage.container().style.cursor = 'grab'
      }
    }
    const handleSpaceUp = (event: KeyboardEvent) => {
      if (event.code === 'Space') {
        spacePressed = false
        if (!panning && stage) stage.container().style.cursor = ''
      }
    }
    const handleF11Capture = (event: KeyboardEvent) => {
      if (event.key !== 'F11' && event.code !== 'F11') return
      event.preventDefault()
      event.stopPropagation()
      void toggleFullscreen()
    }
    tick().then(() => {
      if (disposed || !wrap) return
      stage = new Konva.Stage({
        container: wrap,
        width: Math.max(240, wrap.clientWidth),
        height: Math.max(240, wrap.clientHeight),
      })
      layer = new Konva.Layer()
      stage.add(layer)
      rulerLayer = new Konva.Layer({ listening: false })
      stage.add(rulerLayer)
      stage.on('click tap', (event) => {
        if (marqueeDidSelect) {
          marqueeDidSelect = false
          return
        }
        if (event.target === stage) {
          selectedId = ''
          selectedIds = []
          selectedGroupId = ''
          updateSelection()
          layer?.draw()
        }
      })
      const stageMm = () => {
        const point = stage?.getPointerPosition()
        if (!point) return null
        return { x: (point.x - viewX) / (PPM * zoom), y: (point.y - viewY) / (PPM * zoom) }
      }
      stage.on('mousedown touchstart', (event) => {
        if (event.target !== stage || spacePressed) return
        const point = stageMm()
        if (!point) return
        marqueeStart = point
        marqueeAdditive = !!(event.evt.ctrlKey || event.evt.metaKey || event.evt.shiftKey)
        marqueeNode?.destroy()
        marqueeNode = new Konva.Rect({
          x: point.x * PPM, y: point.y * PPM, width: 0, height: 0,
          fill: brandRgba(0.07), stroke: brandColor(), strokeWidth: 1,
          dash: [4, 3], strokeScaleEnabled: false, listening: false,
        })
        view?.add(marqueeNode)
        layer?.batchDraw()
      })
      stage.on('mousemove touchmove', () => {
        if (!marqueeStart || !marqueeNode) return
        const point = stageMm()
        if (!point) return
        marqueeNode.setAttrs({
          x: Math.min(marqueeStart.x, point.x) * PPM,
          y: Math.min(marqueeStart.y, point.y) * PPM,
          width: Math.abs(point.x - marqueeStart.x) * PPM,
          height: Math.abs(point.y - marqueeStart.y) * PPM,
        })
        layer?.batchDraw()
      })
      stage.on('mouseup touchend', () => {
        if (!marqueeStart) return
        const start = marqueeStart
        const node = marqueeNode
        marqueeStart = null
        marqueeNode = undefined
        if (!node) return
        const x1 = Math.min(start.x, node.x() / PPM)
        const y1 = Math.min(start.y, node.y() / PPM)
        const x2 = Math.max(start.x, (node.x() + node.width()) / PPM)
        const y2 = Math.max(start.y, (node.y() + node.height()) / PPM)
        const tiny = (x2 - x1) * PPM * zoom < 3 && (y2 - y1) * PPM * zoom < 3
        node.destroy()
        layer?.batchDraw()
        if (tiny) {
          if (!marqueeAdditive) {
            selectedId = ''
            selectedIds = []
            selectedGroupId = ''
            updateSelection()
          }
          return
        }
        const ids = doc.elements
          .filter((el) => !el.hidden && !groupHidden(el.groupId))
          .filter((el) => el.x < x2 && el.x + el.w > x1 && el.y < y2 && el.y + el.h > y1)
          .map((el) => el.id)
        selectedIds = marqueeAdditive ? Array.from(new Set([...selectedIds, ...ids])) : ids
        selectedId = ids[0] || ''
        selectedGroupId = ''
        marqueeDidSelect = ids.length > 0
        updateSelection()
        layer?.draw()
      })
      window.addEventListener('keydown', handleF11Capture, true)
      window.addEventListener('keydown', handleKey)
      window.addEventListener('keydown', handleSpaceDown)
      window.addEventListener('keyup', handleSpaceUp)
      loadFonts().catch(() => {})
      if (history.length === 0) {
        history = [JSON.stringify(doc)]
        historyIndex = 0
      }
      resizeObserver = new ResizeObserver(() => layoutStage(true))
      resizeObserver.observe(wrap)

      const container = stage.container()
      const pointerDown = (event: PointerEvent) => {
        if (event.button !== 1 && !(spacePressed && event.button === 0)) return
        event.preventDefault()
        event.stopPropagation()
        panning = true
        panStart = { x: event.clientX, y: event.clientY }
        panOrigin = { ...pan }
        container.setPointerCapture(event.pointerId)
        container.style.cursor = 'grabbing'
      }
      const pointerMove = (event: PointerEvent) => {
        if (!panning) return
        pan = {
          x: panOrigin.x + event.clientX - panStart.x,
          y: panOrigin.y + event.clientY - panStart.y,
        }
        layoutStage()
      }
      const pointerUp = (event: PointerEvent) => {
        if (!panning) return
        panning = false
        if (container.hasPointerCapture(event.pointerId)) container.releasePointerCapture(event.pointerId)
        container.style.cursor = spacePressed ? 'grab' : ''
      }
      const windowPointerUp = () => {
        if (!panning) return
        panning = false
        container.style.cursor = spacePressed ? 'grab' : ''
      }
      const resetCursor = () => {
        panning = false
        spacePressed = false
        container.style.cursor = ''
      }
      const wheel = (event: WheelEvent) => {
        event.preventDefault()
        if (!stage) return
        if (event.ctrlKey || event.metaKey) {
          const rect = container.getBoundingClientRect()
          const pointerX = event.clientX - rect.left
          const pointerY = event.clientY - rect.top
          const mmX = (pointerX - viewX) / (PPM * zoom)
          const mmY = (pointerY - viewY) / (PPM * zoom)
          const next = Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, zoom * Math.exp(-event.deltaY * 0.0015)))
          const sheetW = px(labelW) * next
          const sheetH = px(labelH) * next
          pan = {
            x: pointerX - mmX * PPM * next - (stage.width() - sheetW) / 2,
            y: pointerY - mmY * PPM * next - (stage.height() - sheetH) / 2,
          }
          setZoom(next)
          layoutStage()
        } else {
          pan = {
            x: pan.x - (event.shiftKey ? event.deltaY : event.deltaX),
            y: pan.y - (event.shiftKey ? 0 : event.deltaY),
          }
          layoutStage()
        }
      }
      container.addEventListener('pointerdown', pointerDown, true)
      container.addEventListener('pointermove', pointerMove)
      container.addEventListener('pointerup', pointerUp)
      container.addEventListener('pointercancel', pointerUp)
      container.addEventListener('wheel', wheel, { passive: false })
      window.addEventListener('pointerup', windowPointerUp)
      window.addEventListener('blur', resetCursor)
      removeViewportListeners = () => {
        container.removeEventListener('pointerdown', pointerDown, true)
        container.removeEventListener('pointermove', pointerMove)
        container.removeEventListener('pointerup', pointerUp)
        container.removeEventListener('pointercancel', pointerUp)
        container.removeEventListener('wheel', wheel)
        window.removeEventListener('pointerup', windowPointerUp)
        window.removeEventListener('blur', resetCursor)
        container.style.cursor = ''
      }
      fit()
      renderScene()
      scheduleThumbnail()
      if (focusElementId) {
        if (doc.elements.some((entry) => entry.id === focusElementId)) selectElement(focusElementId)
        onFocusDone?.()
      }
    })
    return () => {
      disposed = true
      window.removeEventListener('keydown', handleF11Capture, true)
      window.removeEventListener('keydown', handleKey)
      window.removeEventListener('keydown', handleSpaceDown)
      window.removeEventListener('keyup', handleSpaceUp)
      resizeObserver?.disconnect()
      removeViewportListeners?.()
      stage?.destroy()
    }
  })

  $effect(() => {
    oncapabilities?.({
      canUndo: historyIndex > 0,
      canRedo: historyIndex >= 0 && historyIndex < history.length - 1,
      hasSelection: selectionElements.length > 0,
      canPaste: Boolean(clipboard?.elements.length),
    })
  })

  $effect(() => {
    if (editorUsesOpenMonoNerd()) void ensureOpenMonoFace()
  })

  $effect(() => {
    // Rebuild only when the document or rendering context changes. Selection
    // updates are handled separately so clicking layers stays instant.
    void doc
    void zoom
    void showGrid
    void showRulers
    void gridMm
    void dataRows
    void dataRowIndex
    void fontVersion
    void fullscreen
    if (stage) renderScene()
  })

  $effect(() => {
    // Validate after edits and data-row changes, debounced so typing does not
    // spam the server.
    void doc
    void dataRows
    void dataRowIndex
    scheduleValidation()
  })

  $effect(() => {
    void selectedId
    void selectedIds
    void selectedGroupId
    updateSelection()
    layer?.draw()
  })
</script>

<svelte:window onresize={() => { if (wrap) layoutStage(true) }} />

<div class="editor-shell" class:fullscreen bind:this={shellEl}>
  <div class="editor-toolbar">
    <div class="toolbar-row toolbar-primary">
      <div class="toolbar-main">
{#if !selected && !selectedGroup}
      <div class="toolbar-group design-tools">
        <button class="btn toggle" class:active={showGrid} title="Show millimetre grid inside the label" onclick={() => (showGrid = !showGrid)}>
          <Icon name="grid" size={14} /> Grid
        </button>
        <button class="btn toggle" class:active={showRulers} title="Show rulers" onclick={() => (showRulers = !showRulers)}>
          <Icon name="ruler" size={14} /> Rulers
        </button>
        <button class="btn toggle" class:active={snapEnabled} title="Snap to grid, label guides and other objects" onclick={() => (snapEnabled = !snapEnabled)}>
          <Icon name="magnet" size={14} /> Snap
        </button>
        <button class="icon-btn" title="Zoom out" onclick={() => setZoom(zoom - 0.1)}><Icon name="minus" size={15} /></button>
        <span class="small muted zoom-label">{Math.round(zoom * 100)}%</span>
        <button class="icon-btn" title="Zoom in" onclick={() => setZoom(zoom + 0.1)}><Icon name="plus" size={15} /></button>
        <button class="btn" onclick={fit}>Fit</button>
      </div>
{/if}



      {#if selected || selectedGroup}
        <div class="context-label">
          <Icon name={selected ? layerIcon(selected.type, selected.shape) : 'layers'} size={14} />
          <strong title={selectedGroup?.name || selected?.name || ''}>{selectedGroup?.name || selected?.name || selected?.type}</strong>
          <span class="badge">{selectedGroup ? 'group' : selected?.type}</span>
        </div>

        <div class="toolbar-group align-tools">
          <button class="icon-btn" title="Align left" onclick={() => alignSelected('left')}><Icon name="alignLeft" size={15} /></button>
          <button class="icon-btn" title="Align center" onclick={() => alignSelected('centerX')}><Icon name="alignCenter" size={15} /></button>
          <button class="icon-btn" title="Align right" onclick={() => alignSelected('right')}><Icon name="alignRight" size={15} /></button>
          <button class="icon-btn" title="Align top" onclick={() => alignSelected('top')}><Icon name="alignTop" size={15} /></button>
          <button class="icon-btn" title="Align middle" onclick={() => alignSelected('middleY')}><Icon name="alignMiddle" size={15} /></button>
          <button class="icon-btn" title="Align bottom" onclick={() => alignSelected('bottom')}><Icon name="alignBottom" size={15} /></button>
          <button class="icon-btn" title="Bring forward" onclick={() => reorderSelected(1)}><Icon name="arrowUp" size={15} /></button>
          <button class="icon-btn" title="Send backward" onclick={() => reorderSelected(-1)}><Icon name="arrowDown" size={15} /></button>
        </div>

        <div class="toolbar-group">
          <button class="btn" class:active={!!selected?.flipX} title="Flip horizontally" onclick={() => updateElement({ flipX: !selected?.flipX })}>Flip H</button>
          <button class="btn" class:active={!!selected?.flipY} title="Flip vertically" onclick={() => updateElement({ flipY: !selected?.flipY })}>Flip V</button>
          <button class="icon-btn" title={selected?.locked || selectedGroup?.locked ? 'Unlock' : 'Lock'} onclick={() => selectedGroup ? toggleGroup(selectedGroup, 'locked') : updateElement({ locked: !selected?.locked })}>
            <Icon name={selected?.locked || selectedGroup?.locked ? 'lock' : 'unlock'} size={14} />
          </button>
          <button class="icon-btn" title={selected?.hidden || selectedGroup?.hidden ? 'Show' : 'Hide'} onclick={() => selectedGroup ? toggleGroup(selectedGroup, 'hidden') : updateElement({ hidden: !selected?.hidden })}>
            <Icon name={selected?.hidden || selectedGroup?.hidden ? 'eyeOff' : 'eye'} size={14} />
          </button>
          {#if selectedGroup}
            <button class="btn" onclick={() => ungroup(selectedGroup)}><Icon name="unlock" size={13} /> Ungroup</button>
          {:else if selectionElements.length > 1}
            <button class="btn" onclick={createGroup}><Icon name="layers" size={13} /> Group</button>
          {/if}
        </div>

        {#if selected?.type === 'text'}
          <div class="toolbar-group context-text">
            <select class="select compact-select" value={selected.style.fontFamily || 'Noto Sans'} onchange={(e) => updateTextSelectionStyle({ fontFamily: e.currentTarget.value })} title="Font family">
              {#each fonts as font}<option value={font}>{font}</option>{/each}
            </select>
            <select class="select compact-select font-size-select" value={String(selected.style.fontSizePt || 10)} onchange={(e) => updateTextSelectionStyle({ fontSizePt: Number(e.currentTarget.value) })} title="Font size (pt)" aria-label="Font size (pt)">
              {#each fontSizeChoices(selected.style.fontSizePt) as size}<option value={String(size)}>{size}</option>{/each}
            </select>
            <button class="icon-btn" class:active={!!selected.style.bold} title="Bold" onclick={() => setStyleFlag('bold', !selected?.style.bold)}><strong>B</strong></button>
            <button class="icon-btn" class:active={!!selected.style.italic} title="Italic" onclick={() => setStyleFlag('italic', !selected?.style.italic)}><em>I</em></button>
            <button class="icon-btn" class:active={!!selected.style.underline} title="Underline" onclick={() => setStyleFlag('underline', !selected?.style.underline)}><span style="text-decoration:underline">U</span></button>
            <select class="select compact-select" value={selected.style.align || 'left'} onchange={(e) => updateTextSelectionStyle({ align: e.currentTarget.value })} title="Text align">
              <option value="left">Left</option><option value="center">Center</option><option value="right">Right</option>
            </select>
          </div>
        {:else if selected?.type === 'richtext'}
          <div class="toolbar-group">
            <button class="btn" onclick={() => openAdvancedEditor(selected!)}><Icon name="text" size={13} /> Edit rich text</button>
          </div>
        {:else if selected?.type === 'barcode'}
          <div class="toolbar-group">
            <label class="checkbox"><input type="checkbox" checked={!!selected.barcode?.showText} onchange={(e) => updateBarcode({ showText: e.currentTarget.checked })} /> Text</label>
          </div>
        {:else if selected?.type === 'image'}
          <div class="toolbar-group">
            <select class="select compact-select" value={selected.style.imageFit || 'contain'} onchange={(e) => updateStyle({ imageFit: e.currentTarget.value })} title="Image fit">
              <option value="contain">Contain</option><option value="cover">Cover</option><option value="stretch">Stretch</option>
            </select>
          </div>
        {/if}


      {:else}
        <div class="context-label">
          <Icon name="settings" size={14} />
          <strong>Canvas</strong>
        </div>
        <span class="context-hint">Drag empty canvas to select · Space + drag to pan · Ctrl + wheel to zoom</span>
        <button class="btn" onclick={selectAll}>Select all</button>

      {/if}
      </div>

      <div class="toolbar-group toolbar-right">
        <button class="btn toggle validation-btn" class:has-errors={validationIssues.some((issue) => issue.severity === 'error')} title="Review validation warnings for this label and sample record" onclick={openValidation}>
          <Icon name="audit" size={14} /> Validate
          {#if validationIssues.length > 0}
            <span class="badge" class:error={validationIssues.some((issue) => issue.severity === 'error')}>{validationIssues.length}</span>
          {/if}
        </button>
        <button class="btn toggle" class:active={dataOpen || dataRows.length > 0} title="Preview sample rows from a saved connector and bind fields" onclick={openDataPanel}>
          <Icon name="connectors" size={15} /> Data
        </button>
        <button class="btn" title="Preview server render" onclick={openPreview}>
          <Icon name="eye" size={14} /> Preview
        </button>
        <button class="btn" title="Export a design report as PNG, JPEG, SVG or PDF" onclick={openExport}><Icon name="download" size={14} /> Export</button>
        <button class="btn" title="Template setup" onclick={() => (settingsOpen = true)}><Icon name="settings" size={14} /> Setup</button>
        <button class="btn" title="Maximize designer" onclick={toggleFullscreen}><Icon name={fullscreen ? 'fullscreenExit' : 'fullscreen'} size={14} /> {fullscreen ? 'Exit' : 'Maximize'}</button>
        <button class="btn" title="Help (Ctrl+F1)" onclick={() => (helpOpen = true)}><Icon name="help" size={14} /> Help</button>
      </div>
    </div>

  </div>

  <div class="editor-main" class:no-left={!leftPanelOpen} class:no-right={!rightPanelOpen}>
    <aside class="editor-left panel">
      <div class="sidebar-heading">
        <span>Objects</span>
        <span class="badge">{doc.elements.length}</span>
      </div>
      <div class="object-palette">
        <div class="palette-group-label">Text &amp; data</div>
        <div class="palette-grid">
          <button class="palette-btn" onclick={() => addElement('text')}><Icon name="text" size={14} /> Text</button>
          <button class="palette-btn" onclick={() => addElement('richtext')}><Icon name="text" size={14} /> Rich text</button>
          <button class="palette-btn" onclick={() => addElement('barcode')}><Icon name="barcode" size={14} /> Barcode</button>
          <button class="palette-btn" onclick={() => addElement('qr')}><Icon name="qr" size={14} /> QR code</button>
          <label class="palette-btn">
            <Icon name="image" size={14} /> {uploadingImage ? 'Uploading…' : 'Image'}
            <input bind:this={imageInput} type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" hidden onchange={onImageFile} disabled={uploadingImage} />
          </label>
          <button class="palette-btn" onclick={() => addElement('table')}><Icon name="grid" size={14} /> Table</button>
        </div>
        <div class="palette-group-label">Shapes</div>
        <div class="palette-grid">
          <button class="palette-btn" onclick={() => addElement('rect')}><Icon name="shapeRect" size={14} /> Rectangle</button>
          <button class="palette-btn" onclick={() => addElement('roundrect')}><Icon name="shapeRounded" size={14} /> Rounded</button>
          <button class="palette-btn" onclick={() => addElement('ellipse')}><Icon name="shapeEllipse" size={14} /> Ellipse</button>
          <button class="palette-btn" onclick={() => addElement('triangle')}><Icon name="shapeTriangle" size={14} /> Triangle</button>
          <button class="palette-btn" onclick={() => addElement('diamond')}><Icon name="shapeDiamond" size={14} /> Diamond</button>
          <button class="palette-btn" onclick={() => addElement('pentagon')}><Icon name="shapePentagon" size={14} /> Pentagon</button>
          <button class="palette-btn" onclick={() => addElement('hexagon')}><Icon name="shapeHexagon" size={14} /> Hexagon</button>
          <button class="palette-btn" onclick={() => addElement('star')}><Icon name="shapeStar" size={14} /> Star</button>
          <button class="palette-btn" onclick={() => addElement('arrowright')}><Icon name="shapeArrow" size={14} /> Arrow</button>
          <button class="palette-btn" onclick={() => addElement('line')}><Icon name="shapeLine" size={14} /> Line</button>
        </div>
      </div>
      <div class="sidebar-heading"><span>Context</span></div>
      <div class="left-context">
        {#if selected}
          <div class="context-object">
            <Icon name={layerIcon(selected.type, selected.shape)} size={14} />
            <strong>{selectedGroup?.name || selected.name || selected.type}</strong>
            <span class="badge">{selectedGroup ? 'group' : selected.type}</span>
          </div>
          <label class="field"><span>Name</span><input class="input" value={selected.name || ''} oninput={(e) => updateElement({ name: e.currentTarget.value })} /></label>
          <div class="geometry-grid">
            <label class="field"><span>X</span><input class="input" type="number" step="0.1" value={selected.x} oninput={(e) => updateElement({ x: Number(e.currentTarget.value) })} /></label>
            <label class="field"><span>Y</span><input class="input" type="number" step="0.1" value={selected.y} oninput={(e) => updateElement({ y: Number(e.currentTarget.value) })} /></label>
            <label class="field"><span>W</span><input class="input" type="number" step="0.1" value={selected.w} oninput={(e) => updateElement({ w: Number(e.currentTarget.value) })} /></label>
            <label class="field"><span>H</span><input class="input" type="number" step="0.1" value={selected.h} oninput={(e) => updateElement({ h: Number(e.currentTarget.value) })} /></label>
            <label class="field"><span>Rotation</span><input class="input" type="number" step="1" value={selected.rotation || 0} oninput={(e) => updateElement({ rotation: Number(e.currentTarget.value) })} /></label>
          </div>
          <div class="row" style="flex-wrap:wrap">
            <label class="checkbox"><input type="checkbox" checked={!!selected.locked} onchange={(e) => updateElement({ locked: e.currentTarget.checked })} /> Locked</label>
            <label class="checkbox"><input type="checkbox" checked={!!selected.hidden} onchange={(e) => updateElement({ hidden: e.currentTarget.checked })} /> Hidden</label>
          </div>
        {:else}
          <p class="small muted">Select an object to see quick X/Y/W/H context. Full properties live in the right dock.</p>
          <div class="context-shortcuts">
            <div class="context-shortcut"><span class="keys"><kbd>Space</kbd><kbd>drag</kbd></span><span>Pan canvas</span></div>
            <div class="context-shortcut"><span class="keys"><kbd>Ctrl</kbd><kbd>wheel</kbd></span><span>Zoom</span></div>
            <div class="context-shortcut"><span class="keys"><kbd>drag</kbd></span><span>Empty canvas to select</span></div>
            <div class="context-shortcut"><span class="keys"><kbd>F11</kbd></span><span>Maximize</span></div>
            <div class="context-shortcut"><span class="keys"><kbd>Ctrl</kbd><kbd>F1</kbd></span><span>Help</span></div>
          </div>
        {/if}
      </div>
    </aside>

    <div class="canvas-column">
      <div class="canvas-wrap" bind:this={wrap}></div>
      {#if pages.length > 1 || multiPageEnabled}
        <div class="sheet-bar" aria-label="Template pages">
          <div class="sheet-tabs" role="tablist">
            {#each pages as page, index (page.id)}
              {#if renamingPage === index}
                <input bind:this={pageRenameInput} class="sheet-rename" bind:value={pageNameDraft} onblur={commitRenamePage} onkeydown={(event) => { if (event.key === 'Enter') { event.preventDefault(); event.currentTarget.blur() } else if (event.key === 'Escape') { renamingPage = -1 } }} aria-label="Page name" />
              {:else}
                <button type="button" class="sheet-tab" class:active={index === pageIndex} role="tab" aria-selected={index === pageIndex} title={page.name + (page.overridden ? ' · custom size/DPI/layout' : '')} onclick={() => onSelectPage?.(index)} ondblclick={() => beginRenamePage(index)}>
                  {page.name}{#if page.overridden}<span class="sheet-override" title="Custom page size/DPI/layout">•</span>{/if}
                </button>
              {/if}
            {/each}
            {#if multiPageEnabled}
              <button type="button" class="sheet-add" title="Add page" aria-label="Add page" onclick={() => onAddPage?.()}><Icon name="plus" size={13} /></button>
            {/if}
          </div>
          {#if multiPageEnabled}
            <div class="sheet-actions">
              <button type="button" class="mini-action" title="Move page left" aria-label="Move page left" disabled={pageIndex <= 0} onclick={() => onMovePage?.(-1)}><Icon name="chevronLeft" size={13} /></button>
              <button type="button" class="mini-action" title="Move page right" aria-label="Move page right" disabled={pageIndex >= pages.length - 1} onclick={() => onMovePage?.(1)}><Icon name="chevronRight" size={13} /></button>
              <button type="button" class="mini-action" title="Duplicate page" aria-label="Duplicate page" onclick={() => onDuplicatePage?.()}><Icon name="duplicate" size={13} /></button>
              <button type="button" class="mini-action" title="Page setup" aria-label="Page setup" onclick={() => onPageSettings?.()}><Icon name="settings" size={13} /></button>
              <button type="button" class="mini-action" title="Delete page" aria-label="Delete page" disabled={pages.length <= 1} onclick={() => onDeletePage?.()}><Icon name="trash" size={13} /></button>
            </div>
          {:else}
            <span class="sheet-hint">Enable Multi-page in Settings to edit pages</span>
          {/if}
        </div>
      {/if}
    </div>

    <aside class="editor-right panel">
      <div class="right-properties">
        <div class="sidebar-heading"><span>Properties</span></div>
        {#if selected}

        <div class="inspector-head">
          <div>
            <div class="filter-title">Selected object</div>
            <strong>{selected.name || selected.type}</strong>
          </div>
          <span class="badge">{selected.type}</span>
        </div>
        <div class="inspector-scroll">
          <section class="inspector-section">
            <div class="section-title">Geometry</div>
            <label class="field"><span>Name</span><input class="input" value={selected.name || ''} oninput={(e) => updateElement({ name: e.currentTarget.value })} /></label>
            <div class="geometry-grid">
              <label class="field"><span>X</span><input class="input" type="number" step="0.1" value={selected.x} oninput={(e) => updateElement({ x: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Y</span><input class="input" type="number" step="0.1" value={selected.y} oninput={(e) => updateElement({ y: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>W</span><input class="input" type="number" step="0.1" value={selected.w} oninput={(e) => updateElement({ w: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>H</span><input class="input" type="number" step="0.1" value={selected.h} oninput={(e) => updateElement({ h: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Rotation</span><input class="input" type="number" step="1" value={selected.rotation || 0} oninput={(e) => updateElement({ rotation: Number(e.currentTarget.value) })} /></label>
            </div>
            <div class="row" style="margin-top:2px;flex-wrap:wrap">
              <label class="checkbox"><input type="checkbox" checked={!!selected.locked} onchange={(e) => updateElement({ locked: e.currentTarget.checked })} /> Locked</label>
              <label class="checkbox"><input type="checkbox" checked={!!selected.hidden} onchange={(e) => updateElement({ hidden: e.currentTarget.checked })} /> Hidden</label>
              <button class="btn" class:active={!!selected.flipX} title="Flip horizontal" onclick={() => updateElement({ flipX: !selected.flipX })}>Flip H</button>
              <button class="btn" class:active={!!selected.flipY} title="Flip vertical" onclick={() => updateElement({ flipY: !selected.flipY })}>Flip V</button>
            </div>
            <label class="field"><span>Group</span>
              <select class="select" value={selected.groupId || ''} onchange={(e) => setSelectedGroup(e.currentTarget.value)}>
                <option value="">Ungrouped</option>
                {#each doc.groups || [] as group}<option value={group.id}>{group.name}</option>{/each}
              </select>
            </label>
            {#if !selected.groupId}<button class="btn" onclick={createGroup}><Icon name="layers" size={13} /> Group selection</button>{/if}
          </section>

          {#if selected.type === 'text' && !selected.runs?.length}
            <section class="inspector-section">
              <div class="section-title">Text</div>
              <label class="field"><span>Content</span><textarea class="textarea" rows="3" value={selected.text || ''} oninput={(e) => updateElement({ text: e.currentTarget.value })}></textarea></label>
              <label class="field"><span>Font family</span>
                <select class="select" value={selected.style.fontFamily || 'Noto Sans'} onchange={(e) => updateTextSelectionStyle({ fontFamily: e.currentTarget.value })}>
                  {#each fonts as font}<option value={font}>{font}</option>{/each}
                </select>
              </label>
              <div class="geometry-grid">
                <label class="field"><span>Size (pt)</span><input class="input" type="number" step="0.5" value={selected.style.fontSizePt || 10} oninput={(e) => updateStyle({ fontSizePt: Number(e.currentTarget.value) })} /></label>
                <label class="field"><span>Line height</span><input class="input" type="number" step="0.1" value={selected.style.lineSpacing || 1} oninput={(e) => updateStyle({ lineSpacing: Number(e.currentTarget.value) })} /></label>
                <label class="field"><span>Align</span>
                  <select class="select" value={selected.style.align || 'left'} onchange={(e) => updateTextSelectionStyle({ align: e.currentTarget.value })}>
                    <option value="left">Left</option><option value="center">Center</option><option value="right">Right</option>
                  </select>
                </label>
                <label class="field"><span>Vertical</span>
                  <select class="select" value={selected.style.verticalAlign || 'top'} onchange={(e) => updateTextSelectionStyle({ verticalAlign: e.currentTarget.value })}>
                    <option value="top">Top</option><option value="middle">Middle</option><option value="bottom">Bottom</option>
                  </select>
                </label>
              </div>
              <div class="row" style="flex-wrap:wrap">
                <label class="checkbox"><input type="checkbox" checked={!!selected.style.bold} onchange={(e) => setStyleFlag('bold', e.currentTarget.checked)} /> Bold</label>
                <label class="checkbox"><input type="checkbox" checked={!!selected.style.italic} onchange={(e) => setStyleFlag('italic', e.currentTarget.checked)} /> Italic</label>
                <label class="checkbox"><input type="checkbox" checked={!!selected.style.underline} onchange={(e) => setStyleFlag('underline', e.currentTarget.checked)} /> Underline</label>
              </div>
              <label class="field"><span>Color</span><input class="input" type="color" value={selected.style.color || '#111827'} oninput={(e) => updateTextSelectionStyle({ color: e.currentTarget.value })} /></label>
              <button class="btn" onclick={convertToRichText}><Icon name="text" size={13} /> Convert to rich text</button>
            </section>
          {:else if selected.type === 'richtext' || selected.runs?.length}
            <section class="inspector-section">
              <div class="section-title">Rich text</div>
              <p class="small muted" style="margin:0">Content and formatting are edited in the rich text dialog to keep one source of control.</p>
              <button class="btn primary" onclick={() => openAdvancedEditor(selected!)}><Icon name="text" size={13} /> Edit rich text…</button>
              <div class="grid-2">
                <label class="field"><span>Object align</span>
                  <select class="select" value={selected.style.align || 'left'} onchange={(e) => updateStyle({ align: e.currentTarget.value })}>
                    <option value="left">Left</option><option value="center">Center</option><option value="right">Right</option>
                  </select>
                </label>
                <label class="field"><span>Vertical align</span>
                  <select class="select" value={selected.style.verticalAlign || 'top'} onchange={(e) => updateStyle({ verticalAlign: e.currentTarget.value })}>
                    <option value="top">Top</option><option value="middle">Middle</option><option value="bottom">Bottom</option>
                  </select>
                </label>
              </div>
              <label class="field"><span>Line height</span><input class="input" type="number" step="0.1" value={selected.style.lineSpacing || 1} oninput={(e) => updateStyle({ lineSpacing: Number(e.currentTarget.value) })} /></label>
            </section>
          {/if}

          {#if selected.type === 'barcode'}
            <section class="inspector-section">
              <div class="section-title">Barcode</div>
              <label class="field"><span>Symbology</span>
                <select class="select" value={selected.barcode?.symbology || 'code128'} onchange={(e) => updateBarcode({ symbology: e.currentTarget.value })}>
                  <optgroup label="1D">
                    {#each visibleBarcodeDefs.filter((def) => def.group === '1D') as def}<option value={def.id}>{def.label}</option>{/each}
                  </optgroup>
                  <optgroup label="2D">
                    {#each visibleBarcodeDefs.filter((def) => def.group === '2D') as def}<option value={def.id}>{def.label}</option>{/each}
                  </optgroup>
                </select>
              </label>
              <label class="field"><span>Data / token</span><input class="input mono" value={selected.barcode?.data || ''} oninput={(e) => updateBarcode({ data: e.currentTarget.value })} /></label>
              <div class="row">
                <button class="btn" onclick={() => updateBarcode({ data: barcodeSample(selected.barcode?.symbology || 'code128') })}>Use sample</button>
                {#if selected.binding?.field}<span class="tag mono">Bound: {selected.binding.field}</span>{/if}
              </div>
              <p class="small muted">{barcodeDef(selected.barcode?.symbology || 'code128').rule}</p>
              {#if selected.binding?.field && sampleRow}
                <p class="small muted">Bound value: <span class="mono">{renderedText(selected.barcode?.data || '', selected.binding.field)}</span></p>
              {/if}
              {#if barcodeIssueFor(selected)}
                <p class="barcode-error">{barcodeIssueFor(selected)}</p>
              {/if}
              {#if barcodeSupportsErrorCorrection(selected.barcode?.symbology || '')}
                <label class="field"><span>Error correction</span>
                  <select class="select" value={selected.barcode?.errorCorrection || 'M'} onchange={(e) => updateBarcode({ errorCorrection: e.currentTarget.value })}>
                    <option value="L">L — about 7% recovery</option>
                    <option value="M">M — about 15% recovery</option>
                    <option value="Q">Q — about 25% recovery</option>
                    <option value="H">H — about 30% recovery</option>
                  </select>
                </label>
              {/if}
              <label class="checkbox"><input type="checkbox" checked={!!selected.barcode?.showText} onchange={(e) => updateBarcode({ showText: e.currentTarget.checked })} /> Show human-readable text</label>
              {#if !barcodeIs2D(selected.barcode?.symbology || '')}
                <div class="grid-2">
                  <label class="field"><span>Text size (mm)</span><input class="input" type="number" min="0" step="0.1" value={selected.barcode?.textSizeMm || 0} oninput={(e) => updateBarcode({ textSizeMm: Number(e.currentTarget.value) })} /></label>
                  <label class="field"><span>Text offset (mm)</span><input class="input" type="number" min="0" step="0.1" value={selected.barcode?.textOffsetMm || 0} oninput={(e) => updateBarcode({ textOffsetMm: Number(e.currentTarget.value) })} /></label>
                </div>
                {#if ['ean13','ean8','upca','upce','bookland'].includes(selected.barcode?.symbology || '')}
                  <label class="field"><span>Guard bar extension (mm)</span><input class="input" type="number" min="0" step="0.1" value={selected.barcode?.guardBarHeightMm || 0} oninput={(e) => updateBarcode({ guardBarHeightMm: Number(e.currentTarget.value) })} /></label>
                {/if}
              {/if}
              <label class="field"><span>Quiet zone (mm, each side)</span><input class="input" type="number" min="0" step="0.5" value={selected.barcode?.quietZoneMm || 0} oninput={(e) => updateBarcode({ quietZoneMm: Number(e.currentTarget.value) })} /></label>
            </section>
          {/if}

          {#if selected.type === 'image'}
            <section class="inspector-section">
              <div class="section-title">Image</div>
              <label class="field"><span>Fit</span>
                <select class="select" value={selected.style.imageFit || 'contain'} onchange={(e) => updateStyle({ imageFit: e.currentTarget.value })}>
                  <option value="contain">Contain</option><option value="cover">Cover</option><option value="stretch">Stretch</option>
                </select>
              </label>
              <p class="small muted">Click the canvas image to reposition. Replace via the Image button in the toolbar.</p>
            </section>
          {/if}

          {#if selected.type === 'table' && selected.table}
            <section class="inspector-section">
              <div class="section-title">Table</div>
              <div class="row" style="flex-wrap:wrap">
                <button class="btn" onclick={addTableRow}>Add row</button>
                <button class="btn" onclick={addTableColumn}>Add column</button>
                <label class="field" style="width:110px"><span>Header rows</span><input class="input" type="number" min="0" value={selected.table.headerRows || 0} onchange={(e) => updateElement({ table: { ...selected.table, headerRows: Number(e.currentTarget.value) } })} /></label>
              </div>
              <div class="table-column-widths">
                {#each selected.table.columns || [] as width, index}
                  <label class="field"><span>Col {index + 1} mm</span>
                    <div class="row">
                      <input class="input" type="number" min="2" step="0.5" value={width} onchange={(e) => updateTableColumn(index, Number(e.currentTarget.value))} />
                      <button class="mini-action" title="Remove column" onclick={() => removeTableColumn(index)}><Icon name="trash" size={12} /></button>
                    </div>
                  </label>
                {/each}
              </div>
              <div class="table-editor">
                {#each selected.table.rows || [] as row, rowIndex}
                  <div class="table-editor-row">
                    <div class="spread" style="margin-bottom:4px">
                      <span class="small muted">Row {rowIndex + 1}</span>
                      <div class="row" style="gap:4px">
                        <label class="field" style="width:72px"><span>Height</span><input class="input" type="number" min="1" step="0.5" value={row.heightMm} onchange={(e) => updateTableRowHeight(rowIndex, Number(e.currentTarget.value))} /></label>
                        <button class="mini-action" title="Remove row" onclick={() => removeTableRow(rowIndex)}><Icon name="trash" size={12} /></button>
                      </div>
                    </div>
                    <div class="table-cell-grid" style="grid-template-columns:repeat({(selected.table.columns || []).length},{'minmax(0,1fr)'})">
                      {#each row.cells as cell, colIndex}
                        <div class="table-cell-editor" class:active={activeCell?.row === rowIndex && activeCell?.col === colIndex}>
                          <input class="input" value={cell.text || ''} placeholder={`Cell ${colIndex + 1}`} onfocus={() => (activeCell = { row: rowIndex, col: colIndex })} oninput={(e) => updateTableCell(rowIndex, colIndex, e.currentTarget.value)} />
                          <div class="table-cell-tools">
                            <select class="select" title="Bind this cell to a data field" value={cell.binding?.field || ''} onchange={(e) => updateTableCellBinding(rowIndex, colIndex, e.currentTarget.value)}>
                              <option value="">Static</option>
                              {#each dataColumns as column}<option value={column.name}>{column.name}</option>{/each}
                            </select>
                            <select class="select" title="Cell alignment" value={cell.align || ''} onchange={(e) => updateTableCellAlign(rowIndex, colIndex, e.currentTarget.value)}>
                              <option value="">Auto</option>
                              <option value="left">L</option>
                              <option value="center">C</option>
                              <option value="right">R</option>
                            </select>
                          </div>
                        </div>
                      {/each}
                    </div>
                  </div>
                {/each}
              </div>
              {#if activeCell && selected.table.rows?.[activeCell.row]?.cells?.[activeCell.col]}
                {@const cell = selected.table.rows[activeCell.row].cells[activeCell.col]}
                {@const ar = activeCell.row}
                {@const ac = activeCell.col}
                <div class="cell-format">
                  <div class="spread"><span class="section-title">Cell {activeCell.row + 1} / {activeCell.col + 1}</span><button class="mini-action" title="Clear cell formatting" onclick={() => updateTableCellProps(ar, ac, { bold: false, fontFamily: '', fontSizePt: 0, color: '', fill: '', align: '', verticalAlign: '' })}><Icon name="refresh" size={12} /></button></div>
                  <div class="row" style="flex-wrap:wrap">
                    <label class="checkbox"><input type="checkbox" checked={!!cell.bold} onchange={(e) => updateTableCellProps(ar, ac, { bold: e.currentTarget.checked })} /> Bold</label>
                    <label class="field" style="min-width:120px"><span>Font</span>
                      <select class="select" value={cell.fontFamily || selected.style.fontFamily || 'Noto Sans'} onchange={(e) => updateTableCellProps(ar, ac, { fontFamily: e.currentTarget.value })}>
                        {#each fonts as font}<option value={font}>{font}</option>{/each}
                      </select>
                    </label>
                    <label class="field" style="width:66px"><span>Size</span><input class="input" type="number" step="0.5" value={cell.fontSizePt || selected.style.fontSizePt || 8} oninput={(e) => updateTableCellProps(ar, ac, { fontSizePt: Number(e.currentTarget.value) })} /></label>
                  </div>
                  <div class="grid-2">
                    <label class="field"><span>Text colour</span><input class="input" type="color" value={cell.color || selected.style.color || '#111827'} oninput={(e) => updateTableCellProps(ar, ac, { color: e.currentTarget.value })} /></label>
                    <label class="field"><span>Fill</span><input class="input" type="color" value={cell.fill || '#ffffff'} oninput={(e) => updateTableCellProps(ar, ac, { fill: e.currentTarget.value })} /></label>
                    <label class="field"><span>Align</span>
                      <select class="select" value={cell.align || ''} onchange={(e) => updateTableCellProps(ar, ac, { align: e.currentTarget.value })}>
                        <option value="">Auto</option><option value="left">Left</option><option value="center">Center</option><option value="right">Right</option>
                      </select>
                    </label>
                    <label class="field"><span>Vertical</span>
                      <select class="select" value={cell.verticalAlign || ''} onchange={(e) => updateTableCellProps(ar, ac, { verticalAlign: e.currentTarget.value })}>
                        <option value="">Auto</option><option value="top">Top</option><option value="middle">Middle</option><option value="bottom">Bottom</option>
                      </select>
                    </label>
                  </div>
                </div>
              {/if}
              <div class="grid-2">
                <label class="field"><span>Border color</span><input class="input" type="color" value={selected.table.borderColor || '#cbd5e1'} onchange={(e) => updateElement({ table: { ...selected.table, borderColor: e.currentTarget.value } })} /></label>
                <label class="field"><span>Border width (mm)</span><input class="input" type="number" step="0.05" value={selected.table.borderWidthMm || 0.2} onchange={(e) => updateElement({ table: { ...selected.table, borderWidthMm: Number(e.currentTarget.value) } })} /></label>
                <label class="field"><span>Header align</span>
                  <select class="select" value={selected.table.headerAlign || ''} onchange={(e) => updateTableDefaults({ headerAlign: e.currentTarget.value })}>
                    <option value="">Left</option><option value="center">Center</option><option value="right">Right</option>
                  </select>
                </label>
                <label class="field"><span>Data align</span>
                  <select class="select" value={selected.table.dataAlign || ''} onchange={(e) => updateTableDefaults({ dataAlign: e.currentTarget.value })}>
                    <option value="">Left</option><option value="center">Center</option><option value="right">Right</option>
                  </select>
                </label>
                <label class="field"><span>Header vertical</span>
                  <select class="select" value={selected.table.headerVerticalAlign || ''} onchange={(e) => updateTableDefaults({ headerVerticalAlign: e.currentTarget.value })}>
                    <option value="">Middle</option><option value="top">Top</option><option value="bottom">Bottom</option>
                  </select>
                </label>
                <label class="field"><span>Data vertical</span>
                  <select class="select" value={selected.table.dataVerticalAlign || ''} onchange={(e) => updateTableDefaults({ dataVerticalAlign: e.currentTarget.value })}>
                    <option value="">Middle</option><option value="top">Top</option><option value="bottom">Bottom</option>
                  </select>
                </label>
              </div>
            </section>
          {/if}

          {#if selected.type === 'rect' || selected.type === 'line' || selected.type === 'ellipse'}
            <section class="inspector-section">
              <div class="section-title">Shape</div>
              {#if selected.type === 'rect'}
                <label class="field"><span>Shape type</span>
                  <select class="select" value={selected.shape || 'rect'} onchange={(e) => {
                    const shape = e.currentTarget.value
                    if (shape === 'roundrect' && !(selected.style.cornerRadiusMm && selected.style.cornerRadiusMm > 0)) {
                      updateElement({ shape, style: { ...selected.style, cornerRadiusMm: 3 } })
                    } else {
                      updateElement({ shape })
                    }
                  }}>
                    <option value="rect">Rectangle</option>
                    <option value="roundrect">Rounded rectangle</option>
                    <option value="ellipse">Ellipse</option>
                    <option value="triangle">Triangle</option>
                    <option value="righttriangle">Right triangle</option>
                    <option value="diamond">Diamond</option>
                    <option value="pentagon">Pentagon</option>
                    <option value="hexagon">Hexagon</option>
                    <option value="octagon">Octagon</option>
                    <option value="star">Star</option>
                    <option value="arrowright">Arrow right</option>
                    <option value="arrowleft">Arrow left</option>
                    <option value="arrowup">Arrow up</option>
                    <option value="arrowdown">Arrow down</option>
                    <option value="parallelogram">Parallelogram</option>
                    <option value="trapezoid">Trapezoid</option>
                    <option value="cross">Cross</option>
                  </select>
                </label>
              {/if}
              <div class="grid-2">
                {#if selected.type !== 'line'}
                  <label class="field"><span>Fill</span><input class="input" type="color" value={selected.style.fill || '#ffffff'} oninput={(e) => updateStyle({ fill: e.currentTarget.value })} /></label>
                {/if}
                <label class="field"><span>Stroke</span><input class="input" type="color" value={selected.style.stroke || '#111827'} oninput={(e) => updateStyle({ stroke: e.currentTarget.value })} /></label>
              </div>
              <div class="grid-2">
                <label class="field"><span>Stroke width (mm)</span><input class="input" type="number" step="0.05" value={selected.style.strokeWidthMm || 0.2} oninput={(e) => updateStyle({ strokeWidthMm: Number(e.currentTarget.value) })} /></label>
                <label class="field"><span>Line style</span>
                  <select class="select" value={selected.style.lineStyle || 'solid'} onchange={(e) => updateStyle({ lineStyle: e.currentTarget.value })}>
                    <option value="solid">Solid</option><option value="dash">Dash</option><option value="dot">Dot</option><option value="dashdot">Dash-dot</option>
                  </select>
                </label>
              </div>
              {#if selected.type === 'rect' && ['roundrect','roundedrect','rounded'].includes((selected.shape || 'rect').toLowerCase())}
                <label class="field"><span>Corner radius (mm)</span><input class="input" type="number" step="0.1" min="0" value={selected.style.cornerRadiusMm ?? 3} oninput={(e) => updateStyle({ cornerRadiusMm: Number(e.currentTarget.value) })} /></label>
              {/if}
              {#if selected.type === 'line'}
                <div class="grid-2">
                  <label class="field"><span>Start arrow</span>
                    <select class="select" value={String(selected.style.startArrow || 'none')} onchange={(e) => updateStyle({ startArrow: e.currentTarget.value })}>
                      <option value="none">None</option><option value="arrow">Open arrow</option><option value="triangle">Filled triangle</option><option value="circle">Circle</option><option value="square">Square</option>
                    </select>
                  </label>
                  <label class="field"><span>End arrow</span>
                    <select class="select" value={String(selected.style.endArrow || 'none')} onchange={(e) => updateStyle({ endArrow: e.currentTarget.value })}>
                      <option value="none">None</option><option value="arrow">Open arrow</option><option value="triangle">Filled triangle</option><option value="circle">Circle</option><option value="square">Square</option>
                    </select>
                  </label>
                </div>
              {/if}
            </section>
          {/if}
        </div>
        {:else}
          <div class="document-settings right-doc-settings">
        <div class="sidebar-heading"><span>Label</span><button class="mini-action" title="Template setup" onclick={() => (settingsOpen = true)}><Icon name="settings" size={13} /></button></div>
        <label class="field"><span>Label name</span><input class="input" value={doc.name || ''} oninput={(e) => updateDocField({ name: e.currentTarget.value })} /></label>
        <label class="field"><span>Size preset</span>
          <select class="select" value={currentSizePreset} onchange={(e) => setSizePreset(e.currentTarget.value)}>
            <option value="custom">Custom</option>
            {#each SIZE_PRESETS as preset}<option value={preset.id}>{preset.label}</option>{/each}
          </select>
        </label>
        <label class="field"><span>Orientation</span>
          <select class="select" value={String(doc.layout?.orientation || 'portrait')} onchange={(e) => setOrientation(e.currentTarget.value as 'portrait' | 'landscape')}>
            <option value="portrait">Portrait</option><option value="landscape">Landscape</option>
          </select>
        </label>
        <div class="doc-grid">
          <label class="field"><span>Width (mm)</span><input class="input" type="number" min="10" step="0.1" value={labelW} onchange={(e) => updateDocSize(Number(e.currentTarget.value), labelH, doc.dpi || 203)} /></label>
          <label class="field"><span>Height (mm)</span><input class="input" type="number" min="10" step="0.1" value={labelH} onchange={(e) => updateDocSize(labelW, Number(e.currentTarget.value), doc.dpi || 203)} /></label>
        </div>
        <div class="doc-grid">
          <label class="field"><span>DPI</span>
            <select class="select" value={allowCustomDpi && (showCustomDpi || ![203, 300, 600].includes(doc.dpi || 203)) ? 'custom' : String(doc.dpi || 203)} onchange={(e) => {
              const value = e.currentTarget.value
              if (value === 'custom') {
                showCustomDpi = true
              } else {
                showCustomDpi = false
                updateDocSize(labelW, labelH, Number(value))
              }
            }}>
              {#if ![203, 300, 600].includes(doc.dpi || 203)}<option value={String(doc.dpi || 203)}>{doc.dpi || 203} dpi (current)</option>{/if}
              <option value="203">203 dpi</option><option value="300">300 dpi</option><option value="600">600 dpi</option>
              {#if allowCustomDpi}<option value="custom">Custom…</option>{/if}
            </select>
          </label>
          <label class="field"><span>Grid (mm)</span><input class="input" type="number" min="0.5" step="0.5" bind:value={gridMm} /></label>
        </div>
        {#if allowCustomDpi && (showCustomDpi || ![203, 300, 600].includes(doc.dpi || 203))}
          <label class="field"><span>Custom DPI (72–1200)</span>
            <input class="input" type="number" min="72" max="1200" value={doc.dpi || 203} onchange={(e) => updateDocSize(labelW, labelH, Number(e.currentTarget.value))} />
          </label>
        {/if}
        <label class="checkbox"><input type="checkbox" bind:checked={snapEnabled} /> Snap objects to grid</label>
        <div class="doc-summary">
          <span>Serial <strong>{doc.serial?.start ?? 1} / +{doc.serial?.step ?? 1}</strong></span>
          <span>Code <strong>{doc.code?.pattern ? 'set' : 'off'}</strong></span>
        </div>
        {#if selectedGroup}
          <div class="group-hint">
            <Icon name="layers" size={13} /> {selectedGroup.name} · {selectionElements.length} objects
            <button class="mini-action" title="Ungroup" onclick={() => ungroup(selectedGroup)}><Icon name="unlock" size={12} /></button>
          </div>
        {/if}
      </div>
        {/if}
      </div>
      <div class="right-layers">
        <div class="sidebar-heading">
          <span>Layers</span>
          <div class="row" style="gap:4px">
            {#if selectionElements.length}
              <button class="mini-action" title="Group selection" onclick={createGroup}><Icon name="layers" size={13} /></button>
            {/if}
            <span class="badge">{doc.elements.length}</span>
          </div>
        </div>
        <div class="layer-list">
        {#each groups as group}
          <div class="group-block">
            <div class="group-row" class:active={selectedGroupId === group.id}>
              <button class="group-caret" title={group.collapsed ? 'Expand group' : 'Collapse group'} onclick={() => toggleGroup(group, 'collapsed')}>{group.collapsed ? '▸' : '▾'}</button>
              <button class="group-main" onclick={() => selectGroup(group)} ondblclick={() => { renamingGroupId = group.id; groupNameDraft = group.name }} title={group.name}>
                <Icon name="layers" size={13} />
                <span class="layer-name">{group.name}</span>
                <span class="group-count">{groupMembers(group.id).length}</span>
              </button>
              <div class="layer-actions">
                <button class="mini-action" title={group.hidden ? 'Show group' : 'Hide group'} onclick={() => toggleGroup(group, 'hidden')}>
                  <Icon name={group.hidden ? 'eyeOff' : 'eye'} size={12} />
                </button>
                <button class="mini-action" title={group.locked ? 'Unlock group' : 'Lock group'} onclick={() => toggleGroup(group, 'locked')}>
                  <Icon name={group.locked ? 'lock' : 'unlock'} size={12} />
                </button>
                <button class="mini-action" title="Rename group" onclick={() => { renamingGroupId = group.id; groupNameDraft = group.name }}><Icon name="edit" size={12} /></button>
                <button class="mini-action" title="Ungroup" onclick={() => ungroup(group)}><Icon name="unlock" size={12} /></button>
              </div>
            </div>
            {#if renamingGroupId === group.id}
              <div class="group-rename">
                <input class="input" bind:value={groupNameDraft} use:focusSelect onkeydown={(e) => { if (e.key === 'Enter') renameGroup(group, groupNameDraft); if (e.key === 'Escape') renamingGroupId = '' }} />
                <button class="btn" onclick={() => renameGroup(group, groupNameDraft)}>Save</button>
              </div>
            {/if}
            {#if !group.collapsed}
              {#each layers.filter((e) => e.groupId === group.id) as element}
                <div class="layer-row grouped" class:active={selectedIds.includes(element.id) && !selectedGroupId}>
                  <button class="layer-main" onclick={(event) => selectElement(element.id, event.ctrlKey || event.metaKey || event.shiftKey)} ondblclick={() => openAdvancedEditor(element)} title={element.name || element.type}>
                    <Icon name={layerIcon(element.type, element.shape)} size={14} />
                    <span class="layer-name">{element.name || element.type}</span>
                  </button>
                  <div class="layer-actions">
                    <button class="mini-action" title={element.hidden ? 'Show layer' : 'Hide layer'} onclick={() => toggleHidden(element)}>
                      <Icon name={element.hidden ? 'eyeOff' : 'eye'} size={13} />
                    </button>
                    <button class="mini-action" title={element.locked ? 'Unlock layer' : 'Lock layer'} onclick={() => toggleLocked(element)}>
                      <Icon name={element.locked ? 'lock' : 'unlock'} size={13} />
                    </button>
                  </div>
                </div>
              {/each}
            {/if}
          </div>
        {/each}
        {#each ungroupedLayers as element}
          <div class="layer-row" class:active={selectedIds.includes(element.id) && !selectedGroupId}>
            <button class="layer-main" onclick={(event) => selectElement(element.id, event.ctrlKey || event.metaKey || event.shiftKey)} ondblclick={() => openAdvancedEditor(element)} title={element.name || element.type}>
              <Icon name={layerIcon(element.type, element.shape)} size={14} />
              <span class="layer-name">{element.name || element.type}</span>
            </button>
            <div class="layer-actions">
              <button class="mini-action" title={element.hidden ? 'Show layer' : 'Hide layer'} onclick={() => toggleHidden(element)}>
                <Icon name={element.hidden ? 'eyeOff' : 'eye'} size={13} />
              </button>
              <button class="mini-action" title={element.locked ? 'Unlock layer' : 'Lock layer'} onclick={() => toggleLocked(element)}>
                <Icon name={element.locked ? 'lock' : 'unlock'} size={13} />
              </button>
            </div>
          </div>
        {/each}
        {#if layers.length === 0}
          <div class="small muted layer-empty">No layers yet.</div>
        {/if}
      </div>
      </div>
    </aside>

  </div>

  <div class="editor-statusbar">
    <span>{labelW} × {labelH} mm · {doc.dpi || 203} dpi{#if pages.length > 1} · Page {pageIndex + 1}/{pages.length}{/if}</span>
    {#if dataRows.length > 0}
      <span class="status-record-nav" title="Sample data records">
        <button type="button" title="First record" onclick={() => gotoStatusRecord(0)} disabled={dataRows.length < 2 || dataRowIndex <= 0}>«</button>
        <button type="button" title="Previous record" onclick={() => gotoStatusRecord(dataRowIndex - 1)} disabled={dataRows.length < 2 || dataRowIndex <= 0}>‹</button>
        <span class="status-record-label">Data · {Math.min(dataRowIndex, dataRows.length - 1) + 1}/{dataRows.length}</span>
        <button type="button" title="Next record" onclick={() => gotoStatusRecord(dataRowIndex + 1)} disabled={dataRows.length < 2 || dataRowIndex >= dataRows.length - 1}>›</button>
        <button type="button" title="Last record" onclick={() => gotoStatusRecord(dataRows.length - 1)} disabled={dataRows.length < 2 || dataRowIndex >= dataRows.length - 1}>»</button>
      </span>
    {/if}
    <span>{selected ? `${selected.name || selected.type} · X ${selected.x} · Y ${selected.y} · ${selected.w} × ${selected.h} mm` : `${doc.elements.length} objects · ${selectedGroup ? selectedGroup.name : 'no selection'}`}</span>
    {#if appStatus}<span class="status-app">{appStatus}</span>{/if}
    <span class="status-right">{Math.round(zoom * 100)}% · {showGrid ? 'Grid on' : 'Grid off'} · {snapEnabled ? 'Snap on' : 'Free'}</span>
    {#if agentStatus}<span class="status-agent" class:online={agentStatus === 'Agent connected'}>{agentStatus}</span>{/if}
  </div>

  {#if dataOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) dataOpen = false }}>
      <div class="modal data-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Connector data">
        <header class="modal-head">
          <div>
            <h2>Data source &amp; binding</h2>
            <p class="small muted" style="margin:4px 0 0">Load sample rows from a saved connector to preview and bind fields. Connectors and Print profiles own the production data pipeline.</p>
          </div>
          <button class="icon-btn" onclick={() => (dataOpen = false)}>×</button>
        </header>
        <div class="modal-body">
          <div class="data-source-row">
            <label class="field grow"><span>Saved connector</span>
              <select class="select" value={dataConnectorId} onchange={(event) => selectDataConnector(event.currentTarget.value)}>
                {#if connectors.length === 0}<option value="">No saved connectors</option>{/if}
                {#each connectors as connector}<option value={connector.id}>{connector.name} · {connector.kind}</option>{/each}
              </select>
            </label>
            <button class="btn" onclick={loadData} disabled={dataLoading || !dataConnectorId}>{dataLoading ? 'Loading…' : 'Load data'}</button>
          </div>
          {#if dataError}<div class="error-box">{dataError}</div>{/if}
          {#if connectorsLoaded && connectors.length === 0}
            <div class="empty" style="padding:18px">No saved connectors. Create one under <strong>Connectors</strong> first.</div>
          {/if}
          {#if dataRows.length > 0}
            <div class="data-source-row">
              <label class="field grow"><span>Sample row</span>
                <select class="select" bind:value={dataRowIndex}>
                  {#each dataRows as row, index}<option value={index}>Row {index + 1}{row ? ` — ${Object.values(row).slice(0, 3).join(' / ')}` : ''}</option>{/each}
                </select>
              </label>
              <span class="badge published">{dataRows.length} sample rows</span>
            </div>
            <div class="data-columns">
              {#each dataColumns as column}
                <div class="data-column">
                  <div>
                    <strong>{column.name}</strong>
                    <span class="small muted">{column.type}</span>
                  </div>
                  <div class="row">
                    <button class="btn" disabled={!selected || !['text','richtext','barcode'].includes(selected.type)} onclick={() => bindSelectedField(column.name)}>Bind</button>
                    <button class="btn" disabled={!selected || !['text','richtext','barcode'].includes(selected.type)} onclick={() => insertToken(column.name)}>Token</button>
                  </div>
                </div>
              {/each}
            </div>
            {#if missingDataFields.length}
              <div class="data-warning-list">
                <div class="section-title">Fields missing from the current record</div>
                {#each missingDataFields as warning (warning.elementId + warning.field)}
                  <button type="button" class="data-warning-row" onclick={() => { dataOpen = false; selectElement(warning.elementId) }}>
                    <span><strong>{warning.elementName}</strong> · Field “{warning.field}” not found in current record</span>
                    <span class="small muted">{warning.knownColumn ? 'Bind to an available column' : 'Check the data source or bind another field'}</span>
                  </button>
                {/each}
              </div>
            {/if}
            {#if selected && selected.binding}
              <div class="row">
                <span class="small muted">Selected binding:</span>
                <span class="tag mono">{selected.binding.field}</span>
                <button class="btn" onclick={clearSelectedBinding}>Clear binding</button>
              </div>
            {:else}
              <p class="small muted">Select a text or barcode layer. Bind replaces the whole value; Token appends <span class="mono">{'{'}{'{'}field{'}'}{'}'}</span> to the content.</p>
            {/if}
          {/if}
        </div>
        <footer class="modal-foot">
          <button class="btn" onclick={() => (dataOpen = false)}>Close</button>
        </footer>
      </div>
    </div>
  {/if}

  {#if settingsOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) settingsOpen = false }}>
      <div class="modal settings-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Template setup">
        <header class="modal-head">
          <div>
            <h2>Template setup</h2>
            <p class="small muted" style="margin:4px 0 0">Label size, numbering, code rules and fonts. Changes save with the draft.</p>
          </div>
          <button class="icon-btn" onclick={() => (settingsOpen = false)}>×</button>
        </header>
        <div class="modal-body settings-body">
          <section class="settings-section">
            <div class="section-title">Label</div>
            <div class="grid-2">
              <label class="field"><span>Template name</span><input class="input" value={doc.name || ''} oninput={(e) => updateDocField({ name: e.currentTarget.value })} /></label>
              <label class="field"><span>Size preset</span>
                <select class="select" value={currentSizePreset} onchange={(e) => setSizePreset(e.currentTarget.value)}>
                  <option value="custom">Custom</option>
                  {#each SIZE_PRESETS as preset}<option value={preset.id}>{preset.label}</option>{/each}
                </select>
              </label>
            </div>
            <div class="grid-2">
              <label class="field"><span>Orientation</span>
                <select class="select" value={String(doc.layout?.orientation || 'portrait')} onchange={(e) => setOrientation(e.currentTarget.value as 'portrait' | 'landscape')}>
                  <option value="portrait">Portrait</option><option value="landscape">Landscape</option>
                </select>
              </label>
              <div class="field"><span>Resolution</span><div class="settings-note">{doc.dpi || 203} dpi · set in the Label panel</div></div>
            </div>
          </section>

          <section class="settings-section">
            <div class="section-title">Serial numbering</div>
            <p class="small muted">Use <span class="mono">{'{'}{'{'}serial{'}'}{'}'}</span> in text, barcode and table cells. <span class="mono">{'{'}{'{'}serial:5{'}'}{'}'}</span> pads the number.</p>
            <div class="grid-3">
              <label class="field"><span>Start</span><input class="input" type="number" step="1" value={doc.serial?.start ?? 1} oninput={(e) => updateSerial({ start: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Step</span><input class="input" type="number" step="1" value={doc.serial?.step ?? 1} oninput={(e) => updateSerial({ step: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Padding</span><input class="input" type="number" min="0" max="12" value={doc.serial?.padding ?? 0} oninput={(e) => updateSerial({ padding: Number(e.currentTarget.value) })} /></label>
            </div>
          </section>

          <section class="settings-section">
            <div class="section-title">Code generator</div>
            <p class="small muted">Pattern supports data fields plus <span class="mono">{'{'}{'{'}seq{'}'}{'}'}</span>, <span class="mono">{'{'}{'{'}date:YYMMDD{'}'}{'}'}</span> and <span class="mono">{'{'}{'{'}check{'}'}{'}'}</span>. Use <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> in any element.</p>
            <label class="field"><span>Pattern</span><input class="input mono" placeholder="GTX-&#123;&#123;product&#125;&#125;-&#123;&#123;seq:6&#125;&#125;-&#123;&#123;check&#125;&#125;" value={doc.code?.pattern || ''} oninput={(e) => updateCodeRule({ pattern: e.currentTarget.value })} /></label>
            <div class="grid-3">
              <label class="field"><span>Start</span><input class="input" type="number" step="1" value={doc.code?.start ?? 1} oninput={(e) => updateCodeRule({ start: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Step</span><input class="input" type="number" step="1" value={doc.code?.step ?? 1} oninput={(e) => updateCodeRule({ step: Number(e.currentTarget.value) })} /></label>
              <label class="field"><span>Padding</span><input class="input" type="number" min="0" max="12" value={doc.code?.padding ?? 0} oninput={(e) => updateCodeRule({ padding: Number(e.currentTarget.value) })} /></label>
            </div>
            <label class="field"><span>Preview for the current record</span><input class="input mono" readonly value={codePreview(doc.code?.pattern || '') || '—'} /></label>
            <p class="small muted" style="margin:0">Codes are generated per record during Preview, Export and Print.</p>
          </section>

          <section class="settings-section">
            <div class="section-title">Fonts</div>
            <p class="small muted">Upload TTF/OTF fonts to the server. Fonts are available on the canvas, in server Preview, PDF/SVG export and print jobs. Noto Sans, Liberation Sans/Arial and OpenMono Nerd are bundled.</p>
            <div class="row" style="flex-wrap:wrap">
              <button class="btn" onclick={() => fontInput?.click()} disabled={uploadingFont}>
                <Icon name="text" size={13} /> {uploadingFont ? 'Uploading…' : 'Upload font'}
              </button>
              <input bind:this={fontInput} type="file" accept=".ttf,.otf,.ttc,.otc" hidden onchange={onFontFile} />
              <span class="small muted">{customFonts.length} custom font(s)</span>
            </div>
            {#if fontError}<p class="barcode-error">{fontError}</p>{/if}
            {#if fontMessage}<p class="small" style="color:#047857;margin:0">{fontMessage}</p>{/if}
            {#if customFonts.length}
              <div class="custom-font-list">
                {#each customFonts as font}
                  <div class="custom-font-row">
                    <span class="mono">{font.name}</span>
                    <button class="mini-action" title="Remove font" onclick={() => removeFont(font.name)}><Icon name="trash" size={12} /></button>
                  </div>
                {/each}
              </div>
            {/if}
          </section>
        </div>
        <footer class="modal-foot">
          <button class="btn primary" onclick={() => (settingsOpen = false)}>Done</button>
        </footer>
      </div>
    </div>
  {/if}

  {#if previewOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) closePreview() }}>
      <div class="modal preview-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Label preview">
        <header class="modal-head">
          <div>
            <h2>Preview</h2>
            <p class="small muted" style="margin:4px 0 0">
              {previewDocFor(previewPageIndex).name || 'Label'} · {previewDocFor(previewPageIndex).size?.widthMm || labelW} × {previewDocFor(previewPageIndex).size?.heightMm || labelH} mm · {previewDocFor(previewPageIndex).dpi || 203} dpi{#if previewHasData} · Record {previewIndex + 1} / {previewRows.length}{/if}{#if validationPages.length > 1} · Page {validationPages.findIndex((entry) => entry.index === previewPageIndex) + 1}/{validationPages.length} · {previewPageName(previewPageIndex)}{/if}
            </p>
          </div>
          <button class="icon-btn" onclick={closePreview}>×</button>
        </header>
        <div class="modal-body preview-body">
          {#if previewError}
            <div class="error-box">{previewError}</div>
          {:else if previewLoading && !previewUrl}
            <div class="preview-loading">Rendering label…</div>
          {:else if previewUrl}
            <div class="preview-frame" bind:this={previewFrameEl}>
              <img src={previewUrl} alt="Rendered label preview" />
              {#if previewLoading}<span class="preview-updating">Updating…</span>{/if}
            </div>
          {/if}
          {#if previewHasData && previewRows[previewIndex]}
            <div class="preview-data">
              {#each Object.entries(previewRows[previewIndex]).slice(0, 8) as [key, value]}
                <span><strong>{key}</strong>{String(value ?? '')}</span>
              {/each}
            </div>
          {:else if !previewError}
            <p class="small muted" style="margin:0">No data records loaded. The preview shows the design with unresolved placeholders.</p>
          {/if}
        </div>
        <footer class="modal-foot preview-foot">
          {#if validationPages.length > 1}
            <label class="preview-page-select">Page
              <select class="select" value={previewPageIndex} onchange={(event) => gotoPreviewPage(Number(event.currentTarget.value))} disabled={previewLoading}>
                {#each validationPages as entry (entry.index)}
                  <option value={entry.index}>{entry.index + 1}. {entry.name}</option>
                {/each}
              </select>
            </label>
          {/if}
          {#if previewHasData}
            <div class="preview-nav">
              <button type="button" class="btn" title="First record" onclick={() => gotoPreview(0)} disabled={previewLoading || previewIndex === 0}>«</button>
              <button type="button" class="btn" title="Previous record" onclick={() => stepPreview(-1)} disabled={previewLoading}>‹</button>
              <span>Record {previewIndex + 1} / {previewRows.length}</span>
              <button type="button" class="btn" title="Next record" onclick={() => stepPreview(1)} disabled={previewLoading}>›</button>
              <button type="button" class="btn" title="Last record" onclick={() => gotoPreview(previewRows.length - 1)} disabled={previewLoading || previewIndex === previewRows.length - 1}>»</button>
            </div>
          {/if}
          <button type="button" class="btn primary" onclick={closePreview}>Close</button>
        </footer>
      </div>
    </div>
  {/if}

  {#if richEditorOpen && richEditorElement}
    <RichTextDialog
      element={richEditorElement}
      fonts={fonts}
      dataColumns={dataColumns.map((column) => column.name)}
      onapply={applyRichTextEditor}
      oncancel={() => { richEditorOpen = false; richEditorId = '' }}
    />
  {/if}

  {#if tableEditorOpen && tableEditorElement?.table}
    <TableDialog
      element={tableEditorElement}
      fonts={fonts}
      dataColumns={dataColumns.map((column) => column.name)}
      onapply={applyTableEditor}
      oncancel={() => { tableEditorOpen = false; tableEditorId = '' }}
    />
  {/if}

  {#if helpOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) helpOpen = false }}>
      <div class="modal help-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Designer help">
        <header class="modal-head">
          <div>
            <h2>Designer help</h2>
            <p class="small muted" style="margin:4px 0 0">Shortcuts, settings and features of the web editor.</p>
          </div>
          <button class="icon-btn" onclick={() => (helpOpen = false)}>×</button>
        </header>
        <div class="modal-body help-body">
          <section class="help-section">
            <div class="section-title">Workspace</div>
            <p><strong>Objects</strong> on the left adds text, rich text, barcodes, SVG icons, images, tables and shapes. <strong>Canvas</strong> is in the centre. <strong>Properties / Label</strong> and <strong>Layers</strong> are on the right. Use the panel buttons beside Validate to show or hide the left and right panels. The status bar shows size, DPI, selection, page position, zoom and the latest status message.</p>
            <p><strong>Settings</strong> in the top bar controls which barcode symbologies appear in the inspector and advanced multi-page authoring. <strong>Setup</strong> in the editor toolbar opens template-level label size, numbering, code rules and fonts. Click outside any dialog or press <kbd>Esc</kbd> to close it; click inside to keep it open.</p>
          </section>
          <section class="help-section">
            <div class="section-title">Canvas & selection</div>
            <ul>
              <li><kbd>Drag</kbd> empty canvas to marquee-select.</li>
              <li><kbd>Ctrl</kbd> + click to add/remove from selection. <kbd>Ctrl</kbd><kbd>A</kbd> selects all.</li>
              <li><kbd>Ctrl</kbd><kbd>C</kbd> / <kbd>X</kbd> / <kbd>V</kbd> copy, cut and paste objects or groups.</li>
              <li><kbd>Arrow</kbd> nudges 1 mm, <kbd>Shift</kbd> + arrow 5 mm, <kbd>Alt</kbd> + arrow 0.1 mm.</li>
              <li><kbd>Space</kbd> + drag or middle mouse pans. <kbd>Ctrl</kbd> + wheel zooms. <kbd>Ctrl</kbd><kbd>0</kbd> fits.</li>
              <li><kbd>F11</kbd> toggles maximize. <kbd>F1</kbd> opens help.</li>
              <li><kbd>Delete</kbd> removes the selection. <kbd>Esc</kbd> closes an open dialog first; with no dialog open, <kbd>Esc</kbd> clears the selection.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">Snap & guides</div>
            <p>Snap works live while dragging. It prefers object edges/centres and label edges/centre, then the millimetre grid. Guides appear while dragging. Toggle Grid, Rulers and Snap in the toolbar.</p>
          </section>
          <section class="help-section">
            <div class="section-title">Objects, text & groups</div>
            <ul>
              <li>Double-click a text or barcode layer to focus its inspector field. Double-click rich text or a table to open its editor.</li>
              <li>Rich text keeps formatting per run: bold, italic, underline, colour, size, sub/sup, highlight and alignment.</li>
              <li>Barcode text size/offset and show-human-readable are in the barcode inspector. Choose which barcode formats appear in the Symbology menu under <strong>Settings → Barcode symbologies</strong>; hidden formats stay intact in existing templates.</li>
              <li>Use the toolbar <strong>SVG Icons</strong> button to insert a Tabler icon (outline or filled) as an SVG image element, or <strong>Character</strong> to insert an OpenMono Nerd character or icon as a text element.</li>
              <li>Select several objects, then use Group in the Layers header or contextual toolbar. Double-click a group name or use the edit icon to rename it. The eye and lock icons control visibility and editing.</li>
              <li>Rename an individual object with the Name field in Properties. Layers can be hidden or locked from the Layers list.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">Data preview &amp; binding</div>
            <p>The designer focuses on label design. Data sources are configured under <strong>Connectors</strong> (databases, CSV, JSON, Excel, Microsoft Access, HTTP/REST and sidecars, including table selection and joins). Recurring output recipes and column formats live in <strong>Print profiles</strong>.</p>
            <ol>
              <li><strong>Open binding:</strong> click the editor toolbar <strong>Data</strong> button and choose a saved connector, then click <strong>Load data</strong>.</li>
              <li><strong>Preview samples:</strong> use <strong>Sample row</strong> or the status-bar record arrows to step through the sample rows on the canvas.</li>
              <li><strong>Select the target object first:</strong> click a <strong>text</strong>, <strong>rich text</strong> or <strong>barcode</strong> layer on the canvas or in Layers.</li>
              <li><strong>Bind</strong> replaces the whole object value with the field value (for example <span class="mono">customer</span> → <span class="mono">C-ALPHA</span>). <strong>Token</strong> inserts <span class="mono">{'{'}{'{'}field{'}'}{'}'}</span> so fixed text can stay, for example <span class="mono">Order: {'{'}{'{'}order_no{'}'}{'}'}</span>.</li>
              <li><strong>Clear binding</strong> removes the link. If an object has Bind/Token disabled, select a text/rich text/barcode layer; shapes, images and tables are not bindable this way.</li>
              <li><strong>Table cells:</strong> select the table, open its table editor/properties, and use the per-cell <strong>Bind this cell to a data field</strong> dropdown.</li>
            </ol>
            <p class="small muted">Bind/Token use the current connector sample row on the canvas. Preview, Export and Print use the template; production batches resolve data through Connectors and Print profiles.</p>
          </section>
          <section class="help-section">
            <div class="section-title">Serial numbering & Code generator</div>
            <p>These two features add generated values that the imported data may not contain. Data binding still supplies the source columns; Serial/Code add counters, dates and composite codes on top.</p>
            <p><strong>Serial numbering</strong> is configured in Template setup → Serial numbering. Use <span class="mono">{'{'}{'{'}serial{'}'}{'}'}</span> in text, barcode or table cells. Start/Step/Padding control the sequence; for example Start <span class="mono">1</span>, Step <span class="mono">1</span>, Padding <span class="mono">6</span> gives <span class="mono">000001</span>, <span class="mono">000002</span>, … Use <span class="mono">{'{'}{'{'}serial:5{'}'}{'}'}</span> to override the padding for one token.</p>
            <p><strong>Code generator</strong> is configured in Template setup → Code generator. It builds a composite value from data fields and generated tokens:</p>
            <ul>
              <li><span class="mono">{'{'}{'{'}field{'}'}{'}'}</span> — any field from the current record, for example <span class="mono">{'{'}{'{'}customer{'}'}{'}'}</span>.</li>
              <li><span class="mono">{'{'}{'{'}seq{'}'}{'}'}</span> / <span class="mono">{'{'}{'{'}seq:6{'}'}{'}'}</span> — sequence using Start/Step/Padding.</li>
              <li><span class="mono">{'{'}{'{'}date{'}'}{'}'}</span>, <span class="mono">{'{'}{'{'}date:YYMMDD{'}'}{'}'}</span>, <span class="mono">{'{'}{'{'}time{'}'}{'}'}</span>, <span class="mono">{'{'}{'{'}datetime{'}'}{'}'}</span> — current date/time.</li>
              <li><span class="mono">{'{'}{'{'}check{'}'}{'}'}</span> — weighted mod-10 check digit.</li>
            </ul>
            <p>Use <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> in any text, barcode or table element to place the generated code. Examples:</p>
            <ul>
              <li>Pattern <span class="mono">GTX-{'{'}{'{'}product{'}'}{'}'}-{'{'}{'{'}seq:6{'}'}{'}'}-{'{'}{'{'}check{'}'}{'}'}</span> and barcode data <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> → product barcode with zero-padded sequence and check digit.</li>
              <li>Pattern <span class="mono">{'{'}{'{'}customer{'}'}{'}'}-{'{'}{'{'}date:YYMMDD{'}'}{'}'}-{'{'}{'{'}seq:4{'}'}{'}'}</span> → <span class="mono">C-ALPHA-260315-0001</span>.</li>
            </ul>
            <p><strong>Serial vs Code:</strong> Serial is just a per-record counter. Code can combine data, date, sequence and check digit, and can be reused in several objects through <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span>.</p>
            <p>Both follow the current record index. Canvas/Preview show the current sample record; Export and Print generate values for every record in the batch. <span class="mono">{'{'}{'{'}date{'}'}{'}'}</span>/<span class="mono">{'{'}{'{'}time{'}'}{'}'}</span> use the current system date/time, not a date column in the data; bind the date field directly if you need the imported date.</p>
            <p class="small muted">If a data field is missing from the current row, its token stays as <span class="mono">{'{'}{'{'}field{'}'}{'}'}</span> and can fail barcode validation. Check Data → Preview record and the column list first.</p>
          </section>
          <section class="help-section">
            <div class="section-title">Appearance, Settings &amp; dialogs</div>
            <ul>
                            <li><strong>Settings → Barcode symbologies</strong>: common 1D/2D formats are enabled by default; tick extra formats to show them in the barcode Symbology menu, or use <strong>Common only</strong> to hide less common formats again. The setting is saved as <span class="mono">sld.enabledBarcodes</span>. At least one format must stay enabled. A template that already uses a hidden format still displays and selects its current symbology.</li>
              <li><strong>Settings → Advanced → Multi-page templates</strong>: off by default; turn it on to author several pages in one template.</li>
              <li>All dialogs close when you click outside the dialog (backdrop) or press <kbd>Esc</kbd>, including when focus is inside an input field. Clicking inside the dialog does not close it; the Help dialog itself follows this rule.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">Barcode standards (SATO CL4NX/CL6NX 1D/2D reference)</div>
            <ul>
              <li><strong>1D:</strong> Code 128, Code 39, Code 93, EAN-13/JAN-13, EAN-8/JAN-8, UPC-A, UPC-E, GS1-128, Codabar (NW-7), ITF, ITF-14, Industrial 2 of 5, Matrix 2 of 5, MSI (Mod 10), POSTNET, UPC/EAN Add-on (2 or 5 digits), Bookland/ISBN (ISBN-10/13, prefix 978/979), USPS Intelligent Mail (IMb), GS1 DataBar Omnidirectional, Truncated, Stacked, Stacked Omnidirectional, Limited, Expanded and Expanded Stacked.</li>
              <li><strong>2D:</strong> QR Code, Micro QR, rMQR, Data Matrix (ECC200), GS1 Data Matrix, PDF417, MicroPDF417, MaxiCode, Aztec Code and GS1 QR Code.</li>
              <li><strong>Data rules:</strong> GS1 symbol types expect a GS1 element string using <span class="mono">(AI)value</span> groups, e.g. <span class="mono">(01)09521234543213(17)120508(10)ABCD1234</span>. GS1 DataBar (14-digit GTIN) accepts 13 digits, 14 digits with check digit, or the same with <span class="mono">(01)</span> prefix. POSTNET accepts 5, 6, 9 or 11 digits. USPS IMb accepts a 20-digit tracking code plus optional 5, 9 or 11-digit routing code (spaces/hyphens allowed). UPC/EAN add-ons accept exactly 2 or 5 digits and are scanned only next to a main UPC/EAN symbol. Bookland accepts ISBN-10 (including X check digit) or 12/13-digit EAN starting with 978/979.</li>
              <li><strong>Validation:</strong> the inspector shows invalid data immediately; <strong>Use sample</strong> fills a valid example for the selected format. Validation modal checks barcodes through the same Go renderer used for Preview/Export/Print. <strong>Show human-readable text</strong> and text size/offset work for linear formats; QR/GS1 QR expose Error correction L/M/Q/H. Micro QR defaults to M and rMQR selects its smallest version automatically. Hidden optional formats are still kept intact in templates.</li>
              <li><strong>Canvas and output:</strong> canvas preview uses BWIPP (bwip-js) in the browser; Preview, PDF/PNG/JPEG/SVG export and printing use the shared Go renderer. Composite Symbols (CC-A/CC-B/CC-C) are a separate SATO group and are not included here.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">SVG Icons</div>
            <p>Click <strong>SVG Icons</strong> on the toolbar to search bundled <strong>Tabler Icons 3.60.0</strong> (outline and filled; thousands of icons, search by name/tag/category; offline catalog under <span class="mono">/tabler-icons/catalog.json</span>). Clicking an icon inserts it as an SVG image element on the active page at the centre of the label; move/resize it like any image. The template keeps the original SVG; older agents receive a PNG rasterized copy for compatibility.</p>
          </section>
          <section class="help-section">
            <div class="section-title">Character (OpenMono Nerd)</div>
            <p>Click <strong>Character</strong> on the toolbar to browse bundled <strong>OpenMono Nerd 1.002</strong> (SIL OFL 1.1; includes the OpenMono monospace family plus 10,995 Nerd Fonts 3.5.1 icons with their third-party licenses). OpenMono Nerd covers Latin, Vietnamese, Greek, Cyrillic, box drawing, Braille, arrows and many symbols; CJK text still uses the Noto Sans KR fallback.</p>
            <ul>
              <li><strong>Characters</strong> tab: search or filter by Unicode block and click a glyph to insert it as a text element using the <span class="mono">OpenMono Nerd</span> font. <strong>Nerd Icons</strong> tab: filter by icon set (Material Design Icons, Font Awesome, Codicons, Octicons, Weather Icons, Powerline, etc.) and search by name.</li>
              <li>The font is also available in the Text/Rich text/Table font family menus. It is served as WOFF2 for the canvas and bundled on the server (TTF) for Preview, Export and print.</li>
              <li>Native ZPL/TSPL text uses the printer's built-in font, so text using OpenMono Nerd or a custom font is rasterized for printing to keep preview and print output identical.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">Multi-page templates</div>
            <p>Enable <strong>Settings → Advanced → Multi-page templates</strong> (off by default; saved as <span class="mono">sld.multiPage</span>). Turning it off keeps existing pages and hides page add/delete controls until re-enabled.</p>
            <ul>
              <li><strong>Sheet tabs</strong> appear below the canvas when multi-page is on (or when a template already has more than one page): click to switch page, double-click to rename, <strong>+</strong> adds a blank page after the active page, and the action buttons duplicate, open <strong>Page setup</strong>, move the active page left/right, or delete it (at least one page is always kept).</li>
              <li><strong>Page setup</strong> can rename the page and optionally override template size, DPI and orientation/layout for that page only. Overridden pages show a • on their tab. All pages share the same data records and template-level serial/code rules. Changing template size/DPI in Setup edits the template default when the active page has no override; on an overridden page it edits that page's override. Unchecking override returns the page to template defaults.</li>
              <li><strong>Preview</strong> has a Page selector for multi-page templates and uses each page's own size/DPI/settings. <strong>Validation</strong> checks every page, tags issues/missing fields with the page name, and clicking a warning jumps to the page and selects the element. Data-panel missing-field warnings refer to the active page.</li>
              <li><strong>Export</strong> exposes <strong>Pages</strong> (All pages / Current page) and <strong>Page order</strong> (Record → Pages or Pages → Record). PDF combines all selected pages/records into one document, including mixed page sizes. PNG/JPEG/SVG multi-page or multi-record output is packaged as ZIP. <strong>Print</strong> queues all pages in page order with the same record data. The template schema is <span class="mono">schemaVersion 3</span> with <span class="mono">pages[]</span>; older v2 single-page templates migrate automatically on load/import and all saves/exports write v3.</li>
              <li><strong>Warnings &amp; limits:</strong> Export/Print warn about page overrides, differing page settings and printer-profile DPI mismatches.</li>
            </ul>
          </section>
          <section class="help-section">
            <div class="section-title">Label, data &amp; output</div>
            <ul>
              <li>Set label size, orientation and DPI in the Label panel. DPI accepts 203, 300, 600 or a custom value.</li>
              <li>The top bar opens the template manager (back), save/publish, SVG Icons, Character, Settings, Export, Print and Versions.</li>
              <li>Upload TTF/OTF/TTC/OTC fonts to the server from Template setup → Fonts. Uploaded fonts and the bundled Noto Sans, Liberation Sans/Arial and OpenMono Nerd families are used for canvas, server Preview, PDF/SVG export and print jobs.</li>
              <li>The web designer supports label pages, media layout and orientation. Printer paper, darkness, speed, offsets, media sensor and protocol language/mode belong to the server printer profile / device configuration.</li>
              <li>Server printer profiles support ZPL and TSPL native or full raster, plus full-page raster for SATO SBPL, Datamax DPL and Intermec IPL (exact preview).</li>
              <li>Data sources are managed under <strong>Connectors</strong>: databases, CSV, JSON, Excel, Microsoft Access (<span class="mono">.mdb</span>/<span class="mono">.accdb</span>), HTTP/REST and sidecars, with table/worksheet selection and left joins for static files. <strong>Print profiles</strong> bind a connector query, column formats, template and printer for production output.</li>
              <li>Use <span class="mono">{'{'}{'{'}field{'}'}{'}'}</span> in text, barcode or table cells; bind fields from the Data panel. Use <span class="mono">{'{'}{'{'}serial{'}'}{'}'}</span>, <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> and <span class="mono">{'{'}{'{'}date{'}'}{'}'}</span>; see <strong>Serial numbering &amp; Code generator</strong> above.</li>
              <li>PDF and SVG keep text, shapes, barcodes and tables as vector output. Embedded images remain raster at their source resolution.</li>
              <li>Preview renders the current record/page on the server. Use the arrows (or ←/→) to step records; multi-page templates show a Page selector. Export walks records/pages in the chosen order and scope.</li>
            </ul>
          </section>
        </div>
        <footer class="modal-foot">
          <button class="btn primary" onclick={() => (helpOpen = false)}>Close</button>
        </footer>
      </div>
    </div>
  {/if}

  {#if validationOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) validationOpen = false }}>
      <div class="modal validation-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Validation">
        <header class="modal-head">
          <div>
            <h2>Validation</h2>
            <p class="small muted" style="margin:4px 0 0">
              {validationIssues.length === 0
                ? 'No issues found for the current sample record.'
                : `${validationIssues.length} issue${validationIssues.length === 1 ? '' : 's'} for the current sample record.`}
            </p>
          </div>
          <button class="icon-btn" onclick={() => (validationOpen = false)}><Icon name="x" size={15} /></button>
        </header>
        <div class="modal-body validation-body">
          {#if allMissingDataFields.length}
            <div class="data-warning-list">
              <div class="section-title">Fields missing from the current record</div>
              {#each allMissingDataFields as warning (warning.pageIndex + warning.elementId + warning.field)}
                <button type="button" class="data-warning-row" onclick={() => gotoMissing(warning)}>
                  <span><strong>{warning.pageName ? `${warning.pageName} · ` : ''}{warning.elementName}</strong> · Field “{warning.field}” not found in current record</span>
                  <span class="small muted">{warning.knownColumn ? 'Bind to an available column' : 'Check the data source or bind another field'}</span>
                </button>
              {/each}
            </div>
          {/if}
          {#if validationError}
            <div class="error-box">{validationError}</div>
          {:else if validationIssues.length === 0}
            <div class="empty">No validation issues for this record.</div>
          {:else}
            <div class="validation-list">
              {#each validationIssues as issue, index (issue.pageIndex + issue.elementId + issue.code + index)}
                <button type="button" class="validation-row" class:error={issue.severity === 'error'} onclick={() => gotoIssue(issue)}>
                  <span class="validation-severity">{issue.severity}</span>
                  <span class="validation-text">
                    <strong>{issue.pageName ? `${issue.pageName} · ` : ''}{issue.elementName || issue.code}</strong>
                    <span>{issue.message}</span>
                  </span>
                  <Icon name="chevronRight" size={14} />
                </button>
              {/each}
            </div>
          {/if}
        </div>
        <footer class="modal-foot">
          <button class="btn" onclick={() => refreshValidation()}><Icon name="refresh" size={14} /> Re-check</button>
          <button class="btn primary" onclick={() => (validationOpen = false)}>Close</button>
        </footer>
      </div>
    </div>
  {/if}

  {#if exportOpen}
    <div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) exportOpen = false }}>
      <div class="modal export-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Export design report">
        <header class="modal-head">
          <div>
            <h2>Export design report</h2>
            <p class="small muted" style="margin:4px 0 0">Renders the full media page with the current sample record for review or approval.</p>
          </div>
          <button class="icon-btn" onclick={() => (exportOpen = false)}><Icon name="x" size={15} /></button>
        </header>
        <div class="modal-body">
          <label class="field"><span>Format</span>
            <select class="select" bind:value={exportFormat}>
              <option value="png">PNG image</option>
              <option value="jpeg">JPEG image</option>
              <option value="svg">SVG vector</option>
              <option value="pdf">PDF document</option>
            </select>
          </label>
          <p class="small muted">Output uses the label DPI ({doc.dpi || 203} dpi). For multi-up layouts every cell on the page is included.</p>
          <p class="small muted">PNG/JPEG/PDF are for design reports and approval. The template stored on the server remains the source for production printing.</p>
          {#if exportError}<div class="error-box">{exportError}</div>{/if}
        </div>
        <footer class="modal-foot">
          <button class="btn" onclick={() => (exportOpen = false)}>Cancel</button>
          <button class="btn primary" onclick={downloadExport} disabled={exportBusy}>{exportBusy ? 'Exporting…' : 'Export'}</button>
        </footer>
      </div>
    </div>
  {/if}
</div>

<style>
  .editor-shell { display: flex; flex-direction: column; gap: 6px; height: 100%; min-height: 0; }
  .editor-shell:fullscreen, .editor-shell.fullscreen {
    position: fixed; inset: 0; z-index: 500; height: 100%; width: 100%; overflow: hidden;
    background: var(--bg); padding: 0; gap: 0;
  }
  .editor-shell:fullscreen .editor-toolbar, .editor-shell.fullscreen .editor-toolbar { border-top: 0; border-left: 0; border-right: 0; }
  .editor-shell:fullscreen .editor-statusbar, .editor-shell.fullscreen .editor-statusbar { border-bottom: 0; border-left: 0; border-right: 0; }
  .editor-shell:fullscreen .editor-main, .editor-shell.fullscreen .editor-main { min-height: 0; max-height: none; }
  .editor-shell:fullscreen .editor-left, .editor-shell:fullscreen .editor-right,
  .editor-shell.fullscreen .editor-left, .editor-shell.fullscreen .editor-right { max-height: none; }
  .editor-shell:fullscreen .canvas-wrap, .editor-shell.fullscreen .canvas-wrap { min-height: 0; }
  .editor-toolbar {
    display: flex; flex-direction: column; gap: 4px; flex: 0 0 auto;
    padding: 5px 8px; background: #fff; border: 1px solid var(--line); border-radius: 0;
  }
  .toolbar-row { display: flex; align-items: center; gap: 4px; min-height: 30px; flex-wrap: nowrap; }
  .toolbar-main { display: flex; align-items: center; gap: 4px; flex: 1 1 auto; min-width: 0; overflow-x: auto; scrollbar-width: none; }
  .toolbar-main::-webkit-scrollbar { height: 0; }
  .toolbar-context { border-top: 1px solid #eef2f7; padding-top: 4px; min-height: 38px; }
  .toolbar-primary .toolbar-group { padding-right: 6px; }
  .toolbar-primary .btn { padding: 3px 6px; font-size: 10.5px; height: 26px; min-height: 26px; gap: 4px; }
  .toolbar-primary .badge { height: 16px; padding: 0 5px; border-radius: 999px; font-size: 9px; line-height: 1; margin-inline-end: 0; }
  .toolbar-primary :global(.btn svg), .toolbar-primary :global(.icon-btn svg) { width: 13px; height: 13px; }
  .toolbar-primary .icon-btn { min-width: 26px; width: 26px; height: 26px; min-height: 26px; }
  .toolbar-group { display: inline-flex; align-items: center; gap: 4px; padding-right: 8px; border-right: 1px solid var(--line); }
  .toolbar-group:last-child { border-right: 0; padding-right: 0; }
  .toolbar-right { margin-left: auto; flex: 0 0 auto; gap: 3px; }
  .toolbar-right .btn { padding: 3px 4px; }
  .context-label { display: inline-flex; align-items: center; gap: 5px; min-width: 150px; max-width: 220px; padding-right: 8px; border-right: 1px solid var(--line); color: #475467; }
  .context-label strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11.5px; }
  .context-label .badge { flex: 0 0 auto; }
  .context-hint { font-size: 10.5px; color: var(--muted); white-space: nowrap; }
  .compact-select { width: 125px; padding: 4px 5px; font-size: 11px; height: 28px; }
  .font-size-select { width: 64px; padding-right: 20px; }
  .context-text .select:last-child { width: 78px; }
  .toolbar-context .checkbox { font-size: 11px; }
  .toolbar-context .btn { padding: 4px 7px; font-size: 11px; height: 26px; min-height: 26px; }
  .toolbar-context .icon-btn { height: 26px; min-height: 26px; min-width: 26px; }
  .btn.toggle.active, .btn.active { color: var(--brand); border-color: color-mix(in srgb, var(--brand) 40%, #fff); background: color-mix(in srgb, var(--brand) 8%, #fff); }
  .zoom-label { min-width: 36px; text-align: center; }
  .editor-main {
    display: grid; grid-template-columns: 232px minmax(0, 1fr) 320px;
    gap: 8px; flex: 1; min-height: 0; align-items: stretch;
  }
  .editor-main.no-left { grid-template-columns: minmax(0, 1fr) 320px; }
  .editor-main.no-right { grid-template-columns: 232px minmax(0, 1fr); }
  .editor-main.no-left.no-right { grid-template-columns: minmax(0, 1fr); }
  .editor-main.no-left .editor-left, .editor-main.no-right .editor-right { display: none; }
  .editor-left, .editor-right {
    display: flex; flex-direction: column; min-height: 0; overflow: hidden;
  }
  .object-palette { padding: 8px; overflow: auto; max-height: 46%; border-bottom: 1px solid var(--line); background: #fbfcfe; }
  .palette-group-label { font-size: 9.5px; text-transform: uppercase; letter-spacing: .08em; color: var(--muted); font-weight: 800; margin: 2px 0 6px; }
  .palette-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px; margin-bottom: 9px; }
  .palette-btn {
    display: flex; align-items: center; gap: 5px; min-width: 0; padding: 6px 7px;
    border: 1px solid var(--line); border-radius: 6px; background: #fff; color: #475467;
    font-size: 11.5px; text-align: left; cursor: pointer;
  }
  .palette-btn:hover { border-color: color-mix(in srgb, var(--brand) 28%, var(--line)); background: color-mix(in srgb, var(--brand) 8%, #fff); color: var(--brand); }
  .palette-btn :global(svg) { flex: 0 0 auto; }
  .left-context { flex: 1; min-height: 100px; overflow: auto; padding: 8px 10px 12px; display: flex; flex-direction: column; gap: 7px; }
  .context-object { display: flex; align-items: center; gap: 5px; min-width: 0; }
  .context-object strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11.5px; }
  .context-object .badge { margin-left: auto; }
  .right-properties { flex: 1 1 auto; min-height: 190px; overflow: auto; border-bottom: 1px solid var(--line); }
  .right-properties .inspector-scroll { overflow: visible; }
  .right-layers { flex: 0 1 45%; min-height: 170px; display: flex; flex-direction: column; overflow: hidden; }
  .right-doc-settings { border-top: 0; background: transparent; padding: 2px 10px 12px; }
  .right-doc-settings .field { margin-top: 4px; }
  .editor-statusbar {
    display: flex; align-items: center; gap: 14px; padding: 4px 10px; margin-top: 0; flex: 0 0 auto;
    border: 1px solid var(--line); border-radius: 0; background: #fff;
    font-size: 10px; color: var(--muted); white-space: nowrap; overflow: hidden;
  }
  .editor-statusbar .status-app { color: var(--muted); overflow: hidden; text-overflow: ellipsis; max-width: 260px; }
  .editor-statusbar .status-agent { color: var(--brand); }
  .status-record-nav { display: inline-flex; align-items: center; gap: 2px; }
  .status-record-nav button { width: 18px; height: 18px; padding: 0; border: 0; border-radius: 4px; background: transparent; color: #64748b; font-size: 11px; line-height: 1; }
  .status-record-nav button:hover:not(:disabled) { background: #f1f5f9; color: var(--brand); }
  .status-record-nav button:disabled { opacity: .35; cursor: default; }
  .status-record-label { font-size: 10px; color: var(--muted); white-space: nowrap; }
  .editor-statusbar .status-agent.online { color: #047857; }
  .editor-statusbar .status-right { margin-left: auto; }
  .sidebar-heading {
    display: flex; align-items: center; justify-content: space-between; gap: 6px;
    padding: 8px 10px; font-size: 10px; text-transform: uppercase; letter-spacing: .07em;
    font-weight: 800; color: var(--muted); border-bottom: 1px solid var(--line);
  }
  .layer-list { flex: 1; min-height: 100px; overflow: auto; padding: 5px; }
  .layer-row { display: flex; align-items: center; border-radius: 6px; margin-bottom: 2px; }
  .layer-row.grouped { margin-left: 12px; }
  .group-block { margin-bottom: 4px; }
  .group-row { display: flex; align-items: center; gap: 1px; border-radius: 6px; background: #f8fafc; border: 1px solid #eef2f7; }
  .group-row.active { background: color-mix(in srgb, var(--brand) 9%, #fff); border-color: color-mix(in srgb, var(--brand) 30%, #fff); }
  .group-main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 5px; border: 0; background: transparent; padding: 5px 4px; font-size: 11.5px; color: #475467; text-align: left; }
  .group-row.active .group-main { color: var(--brand); font-weight: 650; }
  .group-caret { border: 0; background: transparent; width: 18px; color: #7b8798; font-size: 11px; padding: 0; }
  .group-count { margin-left: auto; font-size: 9.5px; color: #98a2b3; }
  .group-row .layer-actions { display: inline-flex; opacity: .45; }
  .group-row:hover .layer-actions, .group-row.active .layer-actions { opacity: 1; }
  .group-row:hover .layer-actions, .group-row.active .layer-actions { display: inline-flex; }
  .group-rename { display: flex; gap: 4px; padding: 4px 4px 6px 18px; }
  .group-rename .input { padding: 4px 6px; font-size: 11px; }
  .group-rename .btn { padding: 4px 7px; font-size: 10px; }
  .doc-summary { display: flex; justify-content: space-between; gap: 6px; margin-top: 7px; font-size: 10px; color: var(--muted); }
  .doc-summary strong { color: #475467; }
  .group-hint { display: flex; align-items: center; gap: 4px; margin-top: 7px; padding: 5px 6px; border-radius: 6px; background: color-mix(in srgb, var(--brand) 7%, #fff); color: var(--brand); font-size: 10.5px; }
  .layer-row:hover { background: var(--soft); }
  .layer-row.active { background: color-mix(in srgb, var(--brand) 11%, #fff); }
  .layer-main {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px;
    border: 0; background: transparent; color: #475467; padding: 5px 6px;
    text-align: left; font-size: 11.5px; border-radius: 6px;
  }
  .layer-row.active .layer-main { color: var(--brand); font-weight: 650; }
  .layer-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .layer-actions { display: inline-flex; gap: 1px; padding-right: 3px; opacity: .25; }
  .layer-row:hover .layer-actions, .layer-row.active .layer-actions { opacity: 1; }
  .mini-action {
    border: 0; background: transparent; color: #7b8798; width: 22px; height: 22px;
    border-radius: 5px; display: inline-flex; align-items: center; justify-content: center; padding: 0;
  }
  .mini-action:hover { background: #e8edf3; color: var(--ink); }
  .layer-empty { padding: 12px 8px; }
  .document-settings { border-top: 1px solid var(--line); padding: 8px 10px 10px; background: #fbfcfe; }
  .document-settings .sidebar-heading { padding: 0 0 7px; border: 0; }
  .doc-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; margin-bottom: 6px; }
  .doc-grid .input, .doc-grid .select { padding: 5px 7px; font-size: 11.5px; height: 30px; }
  .right-doc-settings .select { height: 30px; padding: 5px 7px; font-size: 11.5px; }
  .canvas-column { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  .canvas-column > .canvas-wrap { flex: 1 1 auto; }
  .canvas-wrap {
    position: relative; overflow: hidden; border: 1px solid var(--line); border-radius: 0;
    background: #eef2f6; min-height: 0; touch-action: none; user-select: none;
  }
  .sheet-bar {
    display: flex; align-items: center; gap: 6px; flex: 0 0 auto; min-height: 32px;
    padding: 4px 6px; border: 1px solid var(--line); border-top: 0; background: #f8fafc;
  }
  .sheet-tabs { display: flex; align-items: center; gap: 2px; min-width: 0; overflow-x: auto; scrollbar-width: thin; }
  .sheet-tab {
    display: inline-flex; align-items: center; gap: 3px; max-width: 190px; height: 24px; padding: 0 9px;
    border: 1px solid transparent; border-bottom: 2px solid transparent; border-radius: 4px 4px 0 0;
    background: transparent; color: var(--muted); font: inherit; font-size: 11px; white-space: nowrap;
    overflow: hidden; text-overflow: ellipsis; cursor: pointer;
  }
  .sheet-tab:hover { background: #eef2f7; color: var(--ink); }
  .sheet-tab.active {
    color: var(--brand); background: #fff; border-color: var(--line); border-bottom-color: var(--brand);
    font-weight: 700;
  }
  .sheet-override { color: var(--brand); font-size: 12px; line-height: 1; }
  .sheet-add {
    display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px;
    flex: 0 0 auto; border: 1px solid transparent; border-radius: 4px; background: transparent; color: var(--muted);
  }
  .sheet-add:hover { background: #eef2f7; border-color: var(--line); color: var(--brand); }
  .sheet-actions { display: flex; align-items: center; gap: 2px; margin-left: auto; flex: 0 0 auto; }
  .sheet-actions .mini-action:disabled { opacity: .35; cursor: default; }
  .sheet-hint { margin-left: auto; color: var(--muted); font-size: 10px; white-space: nowrap; }
  .sheet-rename { width: 120px; height: 24px; padding: 0 6px; border: 1px solid var(--brand); border-radius: 4px; font: inherit; font-size: 11px; color: var(--ink); background: #fff; outline: none; }
  .canvas-wrap :global(canvas) { position: absolute; inset: 0; display: block; }
  .canvas-wrap :global(.konvajs-content) { position: absolute !important; inset: 0 !important; width: 100% !important; height: 100% !important; }
  .inspector-head {
    display: flex; align-items: center; justify-content: space-between; gap: 8px;
    padding: 10px 12px; border-bottom: 1px solid var(--line);
  }
  .inspector-head .filter-title { margin-bottom: 2px; }
  .inspector-scroll { padding: 10px 12px 14px; overflow: auto; }
  .right-properties .field { gap: 2px; }
  .right-properties .field > span { font-size: 10px; line-height: 1.25; }
  .right-properties .input,
  .right-properties .select {
    height: 26px; min-height: 26px; padding: 0 6px; font-size: 11px; line-height: 1.2;
  }
  .right-properties .select { padding-right: 20px; background-position: right 5px center; background-size: 11px; }
  .right-properties .textarea { min-height: 50px; padding: 5px 7px; font-size: 11px; line-height: 1.35; }
  .right-properties .btn { height: 26px; min-height: 26px; padding: 0 7px; font-size: 10.5px; gap: 4px; }
  .right-properties .checkbox { font-size: 11px; gap: 5px; }
  .right-properties .mini-action { width: 24px; height: 24px; }
  .right-properties .section-title { font-size: 9.5px; }
  .right-properties .inspector-section { padding-top: 8px; margin-top: 8px; gap: 6px; }
  .right-properties .geometry-grid { gap: 5px; }
  .right-properties .geometry-grid .input,
  .right-properties .geometry-grid .select { padding: 0 6px; font-size: 11px; }
  .right-properties .grid-2 { gap: 6px; }
  .right-properties .tag { font-size: 10px; }
  .right-properties .small { font-size: 10.5px; }
  .right-properties .doc-grid .input,
  .right-properties .doc-grid .select { height: 26px; font-size: 11px; padding: 0 6px; }
  .inspector-section { border-top: 1px solid var(--line); padding-top: 10px; margin-top: 10px; display: flex; flex-direction: column; gap: 7px; }
  .inspector-section:first-child { border-top: 0; padding-top: 0; margin-top: 0; }
  .section-title { font-size: 9.5px; text-transform: uppercase; letter-spacing: .08em; color: var(--muted); font-weight: 800; }
  .font-pick { width: 220px; }
  .settings-note { display: flex; align-items: center; min-height: 30px; padding: 0 8px; border: 1px dashed var(--line); border-radius: 6px; color: var(--muted); font-size: 11px; }
  .geometry-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; }
  .geometry-grid .input, .geometry-grid .select { padding: 5px 7px; font-size: 11.5px; }
  .context-shortcuts { margin-top: 10px; display: flex; flex-direction: column; gap: 5px; }
  .context-shortcut { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 10.5px; color: var(--muted); }
  .context-shortcut .keys { display: inline-flex; align-items: center; gap: 3px; flex-wrap: wrap; }
  .context-shortcut .keys kbd { font-size: 9px; padding: 0 3px; }
  .table-column-widths { display: grid; grid-template-columns: repeat(auto-fill, minmax(110px, 1fr)); gap: 6px; }
  .table-editor { display: flex; flex-direction: column; gap: 8px; max-height: 260px; overflow: auto; }
  .table-editor-row { border: 1px solid var(--line); border-radius: 7px; padding: 6px; background: #fff; }
  .table-cell-grid { display: grid; gap: 4px; }
  .table-cell-grid .input { padding: 4px 6px; font-size: 11px; }
  .table-cell-editor { display: flex; flex-direction: column; gap: 2px; min-width: 0; border: 1px solid transparent; border-radius: 5px; padding: 2px; }
  .table-cell-editor.active { border-color: var(--brand); background: #fff; box-shadow: inset 0 0 0 1px var(--brand); }
  .table-cell-editor .input,
  .table-cell-editor .select,
  .table-editor-row .input { background: #fff; }
  .cell-format { border: 1px solid var(--line); border-radius: 7px; padding: 7px; background: #fff; display: flex; flex-direction: column; gap: 6px; }
  .table-cell-tools { display: grid; grid-template-columns: minmax(0,1fr) 44px; gap: 2px; }
  .table-cell-tools .select { padding: 2px 4px; font-size: 10px; height: 22px; }
  .data-modal { width: min(700px, calc(100vw - 32px)); }
  .settings-modal { width: min(760px, calc(100vw - 32px)); }
  .help-modal { width: min(780px, calc(100vw - 32px)); }
  .preview-modal { width: min(940px, calc(100vw - 32px)); }
  .preview-body { gap: 10px; align-items: center; }
  .preview-frame { position: relative; display: grid; place-items: center; width: 100%; min-height: 260px; padding: 16px; border: 1px solid var(--line); border-radius: 8px; background: #eef2f6; }
  .preview-frame img { display: block; max-width: 100%; max-height: 62vh; object-fit: contain; background: #fff; box-shadow: 0 8px 28px rgba(15, 23, 42, .18); }
  .preview-loading { display: grid; place-items: center; width: 100%; min-height: 260px; color: var(--muted); font-size: 12px; }
  .preview-updating { position: absolute; right: 22px; bottom: 20px; padding: 3px 8px; border-radius: 999px; background: rgba(15, 23, 42, .72); color: #fff; font-size: 10px; }
  .preview-data { display: flex; flex-wrap: wrap; gap: 4px; width: 100%; max-height: 68px; overflow: auto; }
  .preview-data span { max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 2px 8px; border-radius: 999px; background: #f1f5f9; color: #64748b; font-size: 10.5px; }
  .preview-data strong { margin-right: 4px; color: #0f172a; }
  .preview-foot { justify-content: space-between; }
  .preview-nav { display: flex; align-items: center; gap: 5px; color: var(--muted); font-size: 11px; }
  .preview-nav .btn { height: 26px; min-height: 26px; padding: 0 8px; }
  .help-body { display: flex; flex-direction: column; gap: 12px; }
  .help-section { border: 1px solid var(--line); border-radius: 9px; padding: 10px; }
  .help-section p, .help-section ul, .help-section ol { margin: 5px 0 0; font-size: 12px; line-height: 1.55; color: #475467; }
  .help-section ul, .help-section ol { padding-left: 20px; }
  .help-section li { margin: 3px 0; }
  .settings-body { display: flex; flex-direction: column; gap: 12px; }
  .settings-section { border: 1px solid var(--line); border-radius: 9px; padding: 10px; display: flex; flex-direction: column; gap: 7px; }
  .grid-2 { display: grid; grid-template-columns: 1fr 1fr; gap: 7px; }
  .grid-3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 7px; }
  .barcode-error { margin: 0; padding: 6px 8px; border-radius: 6px; background: #fff1f2; color: #be123c; font-size: 11px; }
  .custom-font-list { display: flex; flex-direction: column; gap: 3px; }
  .custom-font-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 4px 6px; border: 1px solid var(--line); border-radius: 6px; font-size: 11px; }
  .data-source-row { display: flex; align-items: end; gap: 8px; }
  .data-columns { display: flex; flex-direction: column; gap: 4px; max-height: 260px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; padding: 6px; }
  .data-column { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 4px 6px; border-radius: 6px; }
  .data-column:hover { background: var(--soft); }
  .data-column .btn { padding: 4px 8px; font-size: 11px; }
  .data-warning-list { border: 1px solid #fecdd3; border-radius: 8px; background: #fff7f7; padding: 7px; display: flex; flex-direction: column; gap: 4px; }
  .data-warning-row { display: flex; flex-direction: column; align-items: flex-start; gap: 1px; width: 100%; border: 0; border-radius: 6px; background: transparent; padding: 5px 6px; text-align: left; color: #9f1239; font: inherit; font-size: 11px; cursor: pointer; }
  .data-warning-row:hover { background: #ffe4e6; }
  .data-warning-row span:last-child { color: #be123c; }
  .preview-page-select { display: inline-flex; align-items: center; gap: 6px; font-size: 11px; color: var(--muted); margin-right: auto; }
  .preview-page-select .select { height: 28px; padding: 0 24px 0 8px; font-size: 11px; }
  .preview-foot { flex-wrap: wrap; }
  .validation-btn .badge { margin-left: 2px; }
  .validation-btn .badge.error { background: #fff1f2; color: #be123c; border-color: #fda4af; }
  .validation-btn.has-errors { border-color: #fda4af; color: #be123c; background: #fff7f6; }
  .validation-modal { width: min(620px, calc(100vw - 32px)); }
  .validation-body { min-height: 150px; }
  .validation-list { display: flex; flex-direction: column; gap: 6px; }
  .export-modal { width: min(460px, calc(100vw - 32px)); }
  .validation-row {
    display: flex; align-items: center; gap: 9px; width: 100%; text-align: left;
    border: 1px solid var(--line); border-radius: 8px; background: #fff;
    padding: 8px 10px; cursor: pointer; color: inherit;
  }
  .validation-row:hover { background: #f8fafc; border-color: #cbd5e1; }
  .validation-row.error { border-color: #fda4af; background: #fff7f6; }
  .validation-severity {
    flex: 0 0 auto; text-transform: uppercase; letter-spacing: .05em;
    font-size: 9px; font-weight: 800; border-radius: 4px; padding: 2px 5px;
    background: #fffaeb; color: #b54708; border: 1px solid #fedf89;
  }
  .validation-row.error .validation-severity { background: #fff1f2; color: #be123c; border-color: #fda4af; }
  .validation-text { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1 1 auto; }
  .validation-text strong { font-size: 12px; }
  .validation-text span { font-size: 11.5px; color: var(--muted); }
  kbd {
    border: 1px solid var(--line); border-bottom-width: 2px; border-radius: 4px;
    padding: 1px 4px; font-size: 9.5px; background: #fff; color: #475467; font-family: inherit;
  }
  @media (max-width: 1250px) {
    .editor-main { grid-template-columns: 210px minmax(0, 1fr) 300px; }
  }
  @media (max-width: 1080px) {
    .editor-main { grid-template-columns: 210px minmax(0, 1fr); }
    .editor-left { max-height: 560px; }
    .editor-right { grid-column: 1 / -1; max-height: none; display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
    .right-properties { max-height: 420px; }
    .right-layers { min-height: 220px; }
    .canvas-wrap { min-height: 480px; }
  }
  @media (max-width: 760px) {
    .editor-main { grid-template-columns: 1fr; }
    .editor-left { max-height: 360px; }
    .editor-right { grid-template-columns: 1fr; }
    .toolbar-group { border-right: 0; padding-right: 0; }
    .toolbar-right { margin-left: 0; }
  }
</style>