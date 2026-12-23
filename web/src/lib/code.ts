export interface CodeRuleSettings {
  pattern?: string
  start?: number
  step?: number
  padding?: number
}

const CHECK_MARKER = '\u0000SLD_CHECK\u0000'

function lookup(record: Record<string, unknown>, name: string): string | undefined {
  if (Object.prototype.hasOwnProperty.call(record, name)) {
    const value = record[name]
    return value === null || value === undefined ? '' : String(value)
  }
  const lower = name.toLowerCase()
  for (const key of Object.keys(record)) {
    if (key.toLowerCase() === lower) {
      const value = record[key]
      return value === null || value === undefined ? '' : String(value)
    }
  }
  return undefined
}

function padNumber(value: number, width: number): string {
  const text = String(Math.trunc(value))
  const pad = Math.max(0, Math.min(12, Math.trunc(width || 0)))
  return text.length < pad ? '0'.repeat(pad - text.length) + text : text
}

function formatWhen(format: string, fallback: string): string {
  const now = new Date()
  return (format || fallback)
    .replace(/YYYY/g, String(now.getFullYear()))
    .replace(/YY/g, String(now.getFullYear()).slice(-2))
    .replace(/DD/g, String(now.getDate()).padStart(2, '0'))
    .replace(/MM/g, String(now.getMonth() + 1).padStart(2, '0'))
    .replace(/HH/g, String(now.getHours()).padStart(2, '0'))
    .replace(/mm/g, String(now.getMinutes()).padStart(2, '0'))
    .replace(/ss/g, String(now.getSeconds()).padStart(2, '0'))
}

function checkDigit(value: string): string {
  let sum = 0
  let weight = 3
  let digits = 0
  for (let i = value.length - 1; i >= 0; i -= 1) {
    const code = value.charCodeAt(i)
    if (code < 48 || code > 57) continue
    sum += (code - 48) * weight
    weight = weight === 3 ? 1 : 3
    digits += 1
  }
  if (digits === 0) {
    for (const char of value) sum += char.charCodeAt(0)
  }
  return String((10 - (sum % 10)) % 10)
}

export function resolveCodePattern(
  pattern: string,
  record: Record<string, unknown>,
  index: number,
  settings: CodeRuleSettings = {},
): string {
  if (!pattern.trim()) return ''
  let start = Number(settings.start ?? 1)
  let step = Number(settings.step ?? 1)
  let padding = Number(settings.padding ?? 0)
  if (!Number.isFinite(start)) start = 1
  if (!Number.isFinite(step) || step === 0) step = 1
  if (!Number.isFinite(padding)) padding = 0

  const withMarker = pattern.replace(/\{\{\s*check(?::[^{}]+)?\s*\}\}/g, CHECK_MARKER)
  const resolved = withMarker.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (match, token) => {
    const name = String(token).trim()
    const direct = lookup(record, name)
    if (direct !== undefined) return direct
    const separator = name.search(/[:,]/)
    const key = (separator >= 0 ? name.slice(0, separator) : name).trim().toLowerCase()
    const arg = separator >= 0 ? name.slice(separator + 1).trim() : ''
    if (key === 'seq' || key === 'serial' || key === 'serialno') {
      let width = padding
      if (arg !== '' && Number.isFinite(Number(arg))) width = Number(arg)
      return padNumber(start + (index || 0) * step, width)
    }
    if (key === 'date' || key === 'today') return formatWhen(arg, 'YYYY-MM-DD')
    if (key === 'time') return formatWhen(arg, 'HH:mm:ss')
    if (key === 'datetime' || key === 'now') return formatWhen(arg, 'YYYY-MM-DD HH:mm:ss')
    return match
  })
  return resolved.includes(CHECK_MARKER) ? resolved.replaceAll(CHECK_MARKER, checkDigit(resolved)) : resolved
}
