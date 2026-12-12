import type { TemplateElementStyle as LabelStyle, TextRun } from './types'

export interface DeltaOp {
  insert: string
  attributes?: Record<string, unknown>
}

export interface Delta {
  ops: DeltaOp[]
}

export interface RichContent {
  runs: TextRun[]
  text: string
}

const BULLET_RE = /^•\s+/
const NUMBER_RE = /^\d+\.\s+/

export function runsFromText(text: string, style: LabelStyle = {}): TextRun[] {
  if (!text) return []
  return [
    {
      text,
      fontFamily: style.fontFamily,
      fontSizePt: style.fontSizePt,
      color: style.color,
      bold: style.bold || undefined,
      italic: style.italic || undefined,
      underline: style.underline || undefined,
      strikethrough: style.strikethrough || undefined,
      highlight: typeof style.highlight === 'string' ? style.highlight : undefined,
    },
  ]
}

function splitLines(runs: TextRun[]): TextRun[][] {
  const lines: TextRun[][] = [[]]
  for (const run of runs) {
    const parts = (run.text ?? '').split('\n')
    parts.forEach((part, index) => {
      if (part) lines[lines.length - 1].push({ ...run, text: part })
      if (index < parts.length - 1) lines.push([])
    })
  }
  return lines
}

function lineText(line: TextRun[]): string {
  return line.map((run) => run.text).join('')
}

function stripPrefix(line: TextRun[], length: number) {
  let remaining = length
  while (remaining > 0 && line.length > 0) {
    const first = line[0]
    const take = Math.min(remaining, first.text.length)
    first.text = first.text.slice(take)
    remaining -= take
    if (!first.text) line.shift()
  }
}

function inlineAttributes(run: TextRun): Record<string, unknown> | undefined {
  const attrs: Record<string, unknown> = {}
  if (run.bold) attrs.bold = true
  if (run.italic) attrs.italic = true
  if (run.underline) attrs.underline = true
  if (run.strikethrough) attrs.strike = true
  if (run.subscript) attrs.script = 'sub'
  else if (run.superscript) attrs.script = 'super'
  if (run.color) attrs.color = run.color
  if (run.highlight) attrs.background = run.highlight
  if (run.fontFamily) attrs.font = run.fontFamily
  if (run.fontSizePt && run.fontSizePt > 0) attrs.size = `${run.fontSizePt}pt`
  return Object.keys(attrs).length > 0 ? attrs : undefined
}

/**
 * Converts the stored runs into a Quill Delta. Bullet/number prefixes are
 * turned into Quill list attributes so the editor shows real lists.
 */
export function runsToDelta(runs: TextRun[]): Delta {
  const ops: DeltaOp[] = []
  const lines = splitLines(runs)
  for (const line of lines) {
    const copy = line.map((run) => ({ ...run }))
    const text = lineText(copy)
    let list: 'bullet' | 'ordered' | undefined
    const bullet = text.match(BULLET_RE)
    const number = text.match(NUMBER_RE)
    if (bullet) {
      list = 'bullet'
      stripPrefix(copy, bullet[0].length)
    } else if (number) {
      list = 'ordered'
      stripPrefix(copy, number[0].length)
    }
    for (const run of copy) {
      if (!run.text) continue
      ops.push({ insert: run.text, attributes: inlineAttributes(run) })
    }
    ops.push({
      insert: '\n',
      attributes: list ? { list } : undefined,
    })
  }
  return { ops }
}

function parseSize(value: unknown): number | undefined {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value !== 'string') return undefined
  const text = value.trim().toLowerCase()
  const amount = Number.parseFloat(text)
  if (!Number.isFinite(amount) || amount <= 0) return undefined
  if (text.endsWith('px')) return Math.round((amount * 72) / 96 * 10) / 10
  return Math.round(amount * 10) / 10
}

export function normalizeColor(value: unknown): string {
  if (typeof value !== 'string') return ''
  const text = value.trim()
  if (!text) return ''
  if (text.startsWith('#')) return text
  const rgb = text.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)/i)
  if (!rgb) return ''
  const hex = (part: string) => Number(part).toString(16).padStart(2, '0')
  return `#${hex(rgb[1])}${hex(rgb[2])}${hex(rgb[3])}`
}

function cleanFont(value: unknown): string {
  if (typeof value !== 'string') return ''
  return value.replace(/^["']|["']$/g, '').trim()
}

function runFromAttrs(text: string, attrs: Record<string, unknown> | undefined): TextRun {
  const run: TextRun = { text }
  if (!attrs) return run
  if (attrs.bold) run.bold = true
  if (attrs.italic) run.italic = true
  if (attrs.underline) run.underline = true
  if (attrs.strike) run.strikethrough = true
  if (attrs.script === 'sub') run.subscript = true
  else if (attrs.script === 'super') run.superscript = true
  const color = normalizeColor(attrs.color)
  if (color) run.color = color
  const highlight = normalizeColor(attrs.background)
  if (highlight) run.highlight = highlight
  const font = cleanFont(attrs.font)
  if (font) run.fontFamily = font
  const size = parseSize(attrs.size)
  if (size) run.fontSizePt = size
  return run
}

function sameStyle(a: TextRun, b: TextRun): boolean {
  return (
    a.bold === b.bold &&
    a.italic === b.italic &&
    a.underline === b.underline &&
    a.strikethrough === b.strikethrough &&
    a.subscript === b.subscript &&
    a.superscript === b.superscript &&
    a.color === b.color &&
    a.highlight === b.highlight &&
    a.fontFamily === b.fontFamily &&
    a.fontSizePt === b.fontSizePt
  )
}

function pushRun(out: TextRun[], run: TextRun) {
  if (!run.text) return
  const last = out[out.length - 1]
  if (last && sameStyle(last, run)) {
    last.text += run.text
    return
  }
  out.push(run)
}

/**
 * Converts a Quill Delta into stored runs. List attributes become literal
 * `• ` / `1. ` prefixes so the Go renderer and printer code stay simple.
 */
export function deltaToRuns(delta: Delta): RichContent {
  const runs: TextRun[] = []
  let line: TextRun[] = []
  let ordered = 0

  const flush = (list?: unknown) => {
    if (list === 'ordered') {
      ordered += 1
      line.unshift({ text: `${ordered}. ` })
    } else if (list === 'bullet') {
      ordered = 0
      line.unshift({ text: '• ' })
    } else {
      ordered = 0
    }
    for (const run of line) pushRun(runs, run)
    pushRun(runs, { text: '\n' })
    line = []
  }

  for (const op of delta.ops ?? []) {
    if (typeof op.insert !== 'string' || op.insert.length === 0) continue
    const attrs = op.attributes ?? {}
    const list = attrs.list
    let start = 0
    while (start < op.insert.length) {
      const newline = op.insert.indexOf('\n', start)
      if (newline === -1) {
        pushRun(line, runFromAttrs(op.insert.slice(start), attrs))
        break
      }
      if (newline > start) {
        pushRun(line, runFromAttrs(op.insert.slice(start, newline), attrs))
      }
      flush(list)
      start = newline + 1
    }
  }
  if (line.length > 0) {
    for (const run of line) pushRun(runs, run)
  }
  // Remove the trailing newline and any empty sentinel runs.
  if (runs.length > 0 && runs[runs.length - 1].text.endsWith('\n')) {
    runs[runs.length - 1].text = runs[runs.length - 1].text.replace(/\n+$/, '')
    if (!runs[runs.length - 1].text) runs.pop()
  }
  const text = runs.map((run) => run.text).join('')
  return { runs, text }
}
