import type { EditorDoc, LayerGroup, TemplateDoc, TemplateElement, TemplatePage } from './types'

export const TEMPLATE_SCHEMA_VERSION = 3
export const MAX_PAGES = 50

export interface PageSettings {
  size: { widthMm: number; heightMm: number }
  dpi: number
  layout: Record<string, unknown>
}

function newId(prefix: string): string {
  return `${prefix}_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
}

export function newPageId(): string {
  return newId('pg')
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
}

function normalizeSize(value: unknown, fallback: { widthMm: number; heightMm: number }): { widthMm: number; heightMm: number } {
  const raw = asRecord(value)
  const width = Number(raw.widthMm)
  const height = Number(raw.heightMm)
  return {
    widthMm: Number.isFinite(width) && width > 0 ? Math.round(width * 100) / 100 : fallback.widthMm,
    heightMm: Number.isFinite(height) && height > 0 ? Math.round(height * 100) / 100 : fallback.heightMm,
  }
}

function normalizeDpi(value: unknown, fallback = 203): number {
  const dpi = Number(value)
  return Number.isFinite(dpi) && dpi >= 72 && dpi <= 1200 ? Math.round(dpi) : fallback
}

export function normalizeLayout(layout: unknown, size: { widthMm: number; heightMm: number }): Record<string, unknown> {
  const source = asRecord(layout)
  const orientation = typeof source.orientation === 'string' && source.orientation
    ? source.orientation
    : size.widthMm >= size.heightMm ? 'landscape' : 'portrait'
  const margin = asRecord(source.margin)
  const numberOr = (value: unknown, fallback: number) => {
    const parsed = Number(value)
    return Number.isFinite(parsed) ? parsed : fallback
  }
  return {
    ...source,
    media: typeof source.media === 'string' && source.media ? source.media : 'label',
    orientation,
    mediaWidthMm: numberOr(source.mediaWidthMm, size.widthMm) > 0 ? numberOr(source.mediaWidthMm, size.widthMm) : size.widthMm,
    mediaHeightMm: numberOr(source.mediaHeightMm, size.heightMm) > 0 ? numberOr(source.mediaHeightMm, size.heightMm) : size.heightMm,
    columns: Math.max(1, Math.floor(numberOr(source.columns, 1))),
    rows: Math.max(1, Math.floor(numberOr(source.rows, 1))),
    gapXMm: Math.max(0, numberOr(source.gapXMm, 0)),
    gapYMm: Math.max(0, numberOr(source.gapYMm, 0)),
    margin: {
      top: Math.max(0, numberOr(margin.top, 0)),
      right: Math.max(0, numberOr(margin.right, 0)),
      bottom: Math.max(0, numberOr(margin.bottom, 0)),
      left: Math.max(0, numberOr(margin.left, 0)),
    },
  }
}

function normalizePage(raw: unknown, index: number, docSize: { widthMm: number; heightMm: number }, usedIds: Set<string>): TemplatePage {
  const source = asRecord(raw)
  let id = typeof source.id === 'string' && source.id.trim() ? source.id.trim() : newPageId()
  if (usedIds.has(id)) id = newPageId()
  usedIds.add(id)
  const rawSize = asRecord(source.size)
  const hasSize = Number(rawSize.widthMm) > 0 && Number(rawSize.heightMm) > 0
  const size = hasSize ? normalizeSize(source.size, docSize) : undefined
  const rawDpi = Number(source.dpi)
  const dpi = Number.isFinite(rawDpi) && rawDpi >= 72 && rawDpi <= 1200 ? Math.round(rawDpi) : undefined
  const layout = source.layout && typeof source.layout === 'object' && !Array.isArray(source.layout)
    ? normalizeLayout(source.layout, size ?? docSize)
    : undefined
  const page: TemplatePage = {
    ...source,
    id,
    name: typeof source.name === 'string' && source.name.trim() ? source.name : `Page ${index + 1}`,
    elements: Array.isArray(source.elements) ? source.elements as TemplateElement[] : [],
    groups: Array.isArray(source.groups) ? source.groups as LayerGroup[] : [],
  }
  if (size) page.size = size
  else delete page.size
  if (dpi !== undefined) page.dpi = dpi
  else delete page.dpi
  if (layout) page.layout = layout
  else delete page.layout
  return page
}

// One schema version for every template: single-page templates simply have one
// entry in `pages`. Legacy v2 documents are migrated on load and saved as v3.
export function normalizeTemplateDoc(raw: unknown): TemplateDoc {
  const source = asRecord(raw)
  const fallbackSize = { widthMm: 100, heightMm: 100 }
  const size = normalizeSize(source.size, fallbackSize)
  const dpi = normalizeDpi(source.dpi, 203)
  const layout = normalizeLayout(source.layout, size)
  let pagesRaw: unknown[]
  if (Array.isArray(source.pages) && source.pages.length) {
    pagesRaw = source.pages
  } else if (Array.isArray(source.elements)) {
    pagesRaw = [{ id: 'pg_page_1', name: 'Page 1', elements: source.elements, groups: source.groups || [] }]
  } else {
    pagesRaw = [{ id: 'pg_page_1', name: 'Page 1', elements: [], groups: [] }]
  }
  const usedIds = new Set<string>()
  const pages = pagesRaw.map((page, index) => normalizePage(page, index, size, usedIds))
  const out: TemplateDoc = {
    ...source,
    schemaVersion: TEMPLATE_SCHEMA_VERSION,
    id: typeof source.id === 'string' && source.id ? source.id : `tpl_${Date.now().toString(36)}`,
    name: typeof source.name === 'string' && source.name.trim() ? source.name : 'Untitled',
    version: Number.isFinite(Number(source.version)) && Number(source.version) > 0 ? Number(source.version) : 1,
    size,
    dpi,
    layout,
    pages,
  }
  delete (out as Record<string, unknown>).elements
  delete (out as Record<string, unknown>).groups
  return out
}

export function hasPageOverrides(page: TemplatePage): boolean {
  return Boolean(page.size || page.layout || (page.dpi !== undefined && page.dpi !== null))
}

export function pageLabel(page: TemplatePage, index: number): string {
  const name = typeof page.name === 'string' ? page.name.trim() : ''
  return name || `Page ${index + 1}`
}

export function effectivePageSettings(doc: TemplateDoc, page: TemplatePage): PageSettings {
  const size = page.size ? normalizeSize(page.size, doc.size) : normalizeSize(doc.size, { widthMm: 100, heightMm: 100 })
  const dpi = page.dpi !== undefined ? normalizeDpi(page.dpi, doc.dpi || 203) : normalizeDpi(doc.dpi, 203)
  const sourceLayout = asRecord(page.layout || doc.layout)
  const layout = normalizeLayout(sourceLayout, size)
  if (!page.layout && page.size && (!sourceLayout.media || sourceLayout.media === 'label')) {
    layout.mediaWidthMm = size.widthMm
    layout.mediaHeightMm = size.heightMm
  }
  return { size, dpi, layout }
}

export function editorDocForPage(doc: TemplateDoc, pageIndex: number): EditorDoc {
  const index = Math.max(0, Math.min(doc.pages.length - 1, pageIndex))
  const page = doc.pages[index] || doc.pages[0]
  const settings = effectivePageSettings(doc, page)
  const { pages: _pages, ...base } = doc
  return {
    ...base,
    size: { ...settings.size },
    dpi: settings.dpi,
    layout: settings.layout,
    elements: page.elements || [],
    groups: page.groups || [],
  }
}

export function mergePageEdit(doc: TemplateDoc, pageIndex: number, next: EditorDoc): TemplateDoc {
  const index = Math.max(0, Math.min(doc.pages.length - 1, pageIndex))
  const currentPage = doc.pages[index] || doc.pages[0]
  const previous = effectivePageSettings(doc, currentPage)
  const clone = JSON.parse(JSON.stringify(doc)) as TemplateDoc
  const page = clone.pages[index]
  page.elements = JSON.parse(JSON.stringify(next.elements || [])) as TemplateElement[]
  page.groups = JSON.parse(JSON.stringify(next.groups || [])) as LayerGroup[]

  clone.name = next.name
  if (next.id !== undefined) clone.id = next.id
  if (next.version !== undefined) clone.version = next.version
  if (next.metadata !== undefined) clone.metadata = JSON.parse(JSON.stringify(next.metadata))
  else delete clone.metadata
  if (next.serial !== undefined) clone.serial = JSON.parse(JSON.stringify(next.serial))
  else delete clone.serial
  if (next.code !== undefined) clone.code = JSON.parse(JSON.stringify(next.code))
  else delete clone.code

  const nextSize = normalizeSize(next.size, previous.size)
  const nextDpi = normalizeDpi(next.dpi, previous.dpi)
  const nextLayout = normalizeLayout(next.layout, nextSize)
  const changed = JSON.stringify(previous.size) !== JSON.stringify(nextSize) ||
    previous.dpi !== nextDpi ||
    JSON.stringify(previous.layout) !== JSON.stringify(nextLayout)
  if (changed) {
    if (hasPageOverrides(currentPage)) {
      page.size = nextSize
      page.dpi = nextDpi
      page.layout = nextLayout
    } else {
      clone.size = nextSize
      clone.dpi = nextDpi
      clone.layout = nextLayout
    }
  }
  return clone
}

export function uniquePageName(doc: TemplateDoc, base: string): string {
  const existing = new Set(doc.pages.map((page) => (page.name || '').trim().toLowerCase()))
  const clean = base.trim() || 'Page'
  if (!existing.has(clean.toLowerCase())) return clean
  let n = 2
  while (existing.has(`${clean} ${n}`.toLowerCase())) n += 1
  return `${clean} ${n}`
}

export function createBlankPage(doc: TemplateDoc, name?: string): TemplatePage {
  return {
    id: newPageId(),
    name: name || uniquePageName(doc, `Page ${doc.pages.length + 1}`),
    elements: [],
    groups: [],
  }
}

export function duplicatePageData(doc: TemplateDoc, pageIndex: number): TemplatePage {
  const source = doc.pages[Math.max(0, Math.min(doc.pages.length - 1, pageIndex))]
  const copy = JSON.parse(JSON.stringify(source)) as TemplatePage
  copy.id = newPageId()
  copy.name = uniquePageName(doc, `${pageLabel(source, pageIndex)} copy`)
  const groupMap = new Map<string, string>()
  for (const group of copy.groups || []) {
    const nextId = newId('grp')
    groupMap.set(group.id, nextId)
    group.id = nextId
  }
  for (const element of copy.elements || []) {
    element.id = newId('el')
    if (element.groupId && groupMap.has(element.groupId)) element.groupId = groupMap.get(element.groupId)
    else if (element.groupId) delete element.groupId
  }
  return copy
}

export function pageSettingsSnapshot(doc: TemplateDoc, pageIndex: number): { override: boolean; name: string; widthMm: number; heightMm: number; dpi: number; orientation: string } {
  const index = Math.max(0, Math.min(doc.pages.length - 1, pageIndex))
  const page = doc.pages[index]
  const settings = effectivePageSettings(doc, page)
  return {
    override: hasPageOverrides(page),
    name: pageLabel(page, index),
    widthMm: settings.size.widthMm,
    heightMm: settings.size.heightMm,
    dpi: settings.dpi,
    orientation: String(settings.layout.orientation || (settings.size.widthMm >= settings.size.heightMm ? 'landscape' : 'portrait')),
  }
}

export function applyPageSettings(
  doc: TemplateDoc,
  pageIndex: number,
  draft: { override: boolean; name: string; widthMm: number; heightMm: number; dpi: number; orientation: string },
): TemplateDoc {
  const index = Math.max(0, Math.min(doc.pages.length - 1, pageIndex))
  const clone = JSON.parse(JSON.stringify(doc)) as TemplateDoc
  const page = clone.pages[index]
  page.name = draft.name.trim() || `Page ${index + 1}`
  if (draft.override) {
    let size = normalizeSize(draft, clone.size)
    const orientation = draft.orientation === 'portrait' || draft.orientation === 'landscape'
      ? draft.orientation
      : (size.widthMm >= size.heightMm ? 'landscape' : 'portrait')
    if ((orientation === 'landscape' && size.widthMm < size.heightMm) ||
        (orientation === 'portrait' && size.widthMm > size.heightMm)) {
      size = { widthMm: size.heightMm, heightMm: size.widthMm }
    }
    const dpi = normalizeDpi(draft.dpi, clone.dpi || 203)
    page.size = size
    page.dpi = dpi
    page.layout = normalizeLayout(
      { ...(page.layout || clone.layout || {}), orientation, mediaWidthMm: size.widthMm, mediaHeightMm: size.heightMm },
      size,
    )
  } else {
    delete page.size
    delete page.dpi
    delete page.layout
  }
  return clone
}

export function pagesDiffer(doc: TemplateDoc): boolean {
  if (doc.pages.length < 2) return false
  const first = effectivePageSettings(doc, doc.pages[0])
  return doc.pages.some((page) => {
    const settings = effectivePageSettings(doc, page)
    return JSON.stringify(first.size) !== JSON.stringify(settings.size) ||
      first.dpi !== settings.dpi ||
      JSON.stringify(first.layout) !== JSON.stringify(settings.layout)
  })
}

export function pageOverrideLines(doc: TemplateDoc): string[] {
  const lines: string[] = []
  doc.pages.forEach((page, index) => {
    if (!hasPageOverrides(page)) return
    const settings = effectivePageSettings(doc, page)
    const layout = settings.layout
    const orientation = typeof layout.orientation === 'string' ? layout.orientation : ''
    lines.push(`${pageLabel(page, index)}: ${settings.size.widthMm} × ${settings.size.heightMm} mm, ${settings.dpi} dpi${orientation ? `, ${orientation}` : ''}`)
  })
  return lines
}
