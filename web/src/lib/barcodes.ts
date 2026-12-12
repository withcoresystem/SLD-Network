import type { BarcodeSymbology, BarcodeSpec } from './types'

export type BarcodeGroup = '1D' | '2D'

export interface BarcodeDef {
  id: BarcodeSymbology
  label: string
  group: BarcodeGroup
  common: boolean
  rule: string
  sample: string
}

export const BARCODE_DEFS: BarcodeDef[] = [
  { id: 'code128', group: '1D', common: true, label: 'Code 128', sample: 'SLD-000123', rule: 'Printable ASCII, variable length.' },
  { id: 'code39', group: '1D', common: true, label: 'Code 39', sample: 'SLD-000123', rule: '0-9, A-Z, space, - . $ / + %. Use uppercase; * is reserved.' },
  { id: 'ean13', group: '1D', common: true, label: 'EAN-13', sample: '123456789012', rule: '12 digits (check digit added automatically) or 13 digits with a valid check digit.' },
  { id: 'ean8', group: '1D', common: true, label: 'EAN-8', sample: '1234567', rule: '7 digits (check digit added automatically) or 8 digits with a valid check digit.' },
  { id: 'upca', group: '1D', common: true, label: 'UPC-A', sample: '012345678905', rule: '12 digits with a valid check digit.' },
  { id: 'upce', group: '1D', common: true, label: 'UPC-E', sample: '04252614', rule: '6 digits (number system 0), 7 digits (number system + 6), or 8 digits with check digit.' },
  { id: 'gs1-128', group: '1D', common: true, label: 'GS1-128', sample: '(01)12345678901231(10)LOT-1', rule: 'GS1 element string: use (AI)value groups or | as an FNC1 separator.' },
  { id: 'gs1databar', group: '1D', common: false, label: 'GS1 DataBar', sample: '(01)00012345678905', rule: '13 digits or 14 digits with check digit, optionally prefixed with (01).' },
  { id: 'gs1databarlimited', group: '1D', common: false, label: 'GS1 DataBar Limited', sample: '(01)00012345678905', rule: 'GTIN starting with 0 or 1; 13 digits or 14 digits with check digit.' },
  { id: 'code93', group: '1D', common: false, label: 'Code 93', sample: 'SLD-000123', rule: '0-9, A-Z, space, - . $ / + %. Use uppercase.' },
  { id: 'itf', group: '1D', common: false, label: 'ITF (Interleaved 2 of 5)', sample: '123456', rule: 'Digits only, even number of digits.' },
  { id: 'itf14', group: '1D', common: false, label: 'ITF-14 (EAN-14)', sample: '1234567890123', rule: '13 digits (check digit added automatically) or 14 digits with a valid check digit.' },
  { id: 'codabar', group: '1D', common: false, label: 'Codabar', sample: 'A123456A', rule: 'Digits and - $ : / . +; optional A-D start/stop characters are added automatically.' },
  { id: 'qr', group: '2D', common: true, label: 'QR Code', sample: 'https://sld.local/o/000123', rule: 'Text or URL, up to about 2,900 bytes.' },
  { id: 'datamatrix', group: '2D', common: true, label: 'Data Matrix', sample: 'SLD-000123', rule: 'Text, up to about 1,500 bytes.' },
  { id: 'pdf417', group: '2D', common: false, label: 'PDF417', sample: 'SLD-000123', rule: 'Text, up to about 1,800 bytes.' },
  { id: 'aztec', group: '2D', common: false, label: 'Aztec', sample: 'SLD-000123', rule: 'Text, up to about 1,900 bytes.' },
]

export const DEFAULT_BARCODE_IDS = BARCODE_DEFS.filter((def) => def.common).map((def) => def.id)

export function barcodeDef(id: string): BarcodeDef {
  return BARCODE_DEFS.find((def) => def.id === id) ?? BARCODE_DEFS[0]
}

export function barcodeSample(id: string): string {
  return barcodeDef(id).sample
}

function digitsOnly(value: string): boolean {
  return /^[0-9]+$/.test(value)
}

function eanCheckDigit(body: string): number {
  let sum = 0
  for (let i = 0; i < body.length; i++) {
    const digit = Number(body[body.length - 1 - i])
    sum += digit * (i % 2 === 0 ? 3 : 1)
  }
  return (10 - (sum % 10)) % 10
}

function expandUPCE(numberSystem: string, body: string): string {
  const d = body
  switch (d[5]) {
    case '0':
    case '1':
    case '2':
      return numberSystem + d.slice(0, 2) + d[5] + '0000' + d.slice(2, 5)
    case '3':
      return numberSystem + d.slice(0, 3) + '00000' + d.slice(3, 5)
    case '4':
      return numberSystem + d.slice(0, 4) + '00000' + d.slice(4, 5)
    default:
      return numberSystem + d.slice(0, 5) + '0000' + d[5]
  }
}

function validateUPCE(value: string): string | null {
  if (!digitsOnly(value)) return 'UPC-E must contain digits only.'
  if (value.length !== 6 && value.length !== 7 && value.length !== 8) {
    return 'UPC-E needs 6, 7 or 8 digits.'
  }
  let numberSystem = '0'
  let body = value
  let provided = ''
  if (value.length === 7) {
    numberSystem = value[0]
    body = value.slice(1)
  } else if (value.length === 8) {
    numberSystem = value[0]
    body = value.slice(1, 7)
    provided = value[7]
  }
  if (numberSystem !== '0' && numberSystem !== '1') {
    return 'UPC-E number system must be 0 or 1.'
  }
  const expected = eanCheckDigit(expandUPCE(numberSystem, body))
  if (provided && Number(provided) !== expected) {
    return `UPC-E check digit is invalid; expected ${expected}.`
  }
  return null
}

function gs1AIFixed(ai: string): number {
  if (ai.length === 2) {
    if (ai === '00') return 18
    if (ai === '01' || ai === '02' || ai === '03') return 14
    if (ai === '04') return 16
    if (/^1[1-9]$/.test(ai)) return 6
    if (ai === '20') return 2
  }
  if (ai.length === 3) {
    if (/^41[0-7]$/.test(ai)) return 13
    if (/^71[0-5]$/.test(ai)) return 20
  }
  if (ai.length === 4) {
    if (/^3[1-6]\d\d$/.test(ai)) return 6
    if (['422', '424', '425', '426'].includes(ai)) return 3
    if (ai === '4307') return 2
    if (ai === '7001') return 13
    if (ai === '7003') return 10
    if (ai === '8001') return 14
    if (ai === '8005') return 6
    if (['8006', '8017', '8018', '8026'].includes(ai)) return 18
    if (ai === '8011') return 12
    if (ai === '8111') return 4
  }
  return 0
}

function validateGS1ElementString(value: string): string | null {
  if (!value.startsWith('(')) {
    return /^[\x20-\x7e]+$/.test(value)
      ? null
      : 'GS1-128 supports printable ASCII and | separators only.'
  }
  let i = 0
  let first = true
  while (i < value.length) {
    if (value[i] !== '(') return 'Each GS1 field must start with "(".'
    const end = value.indexOf(')', i)
    if (end < 0) return 'GS1-128 has an unterminated application identifier.'
    const ai = value.slice(i + 1, end)
    if (!/^\d{2,4}$/.test(ai)) return `Application identifier ${ai} is invalid.`
    i = end + 1
    const next = value.indexOf('(', i)
    const field = next < 0 ? value.slice(i) : value.slice(i, next)
    if (!field) return `(${ai}) has no value.`
    i = next < 0 ? value.length : next
    const fixed = gs1AIFixed(ai)
    if (fixed > 0 && field.length !== fixed) {
      return `(${ai}) needs ${fixed} characters.`
    }
    first = false
  }
  return first ? 'GS1-128 data is required.' : null
}

function validateDataBar(value: string, limited: boolean): string | null {
  let raw = value.trim()
  if (raw.startsWith('(')) {
    const end = raw.indexOf(')')
    if (end < 0) return 'GS1 DataBar has an unterminated application identifier.'
    if (raw.slice(1, end) !== '01') return 'GS1 DataBar supports application identifier (01) only.'
    raw = raw.slice(end + 1)
  }
  if (!digitsOnly(raw)) return 'GS1 DataBar must contain digits only.'
  if (raw.length !== 13 && raw.length !== 14) {
    return 'GS1 DataBar needs 13 digits or 14 digits with a check digit.'
  }
  const body = raw.slice(0, 13)
  const expected = eanCheckDigit(body)
  if (raw.length === 14 && Number(raw[13]) !== expected) {
    return `GS1 DataBar check digit is invalid; expected ${expected}.`
  }
  if (limited && !/^[01]/.test(body)) {
    return 'GS1 DataBar Limited needs a value from 0 to 1999999999999 (first digit 0 or 1).'
  }
  return null
}

function validateGTIN(value: string, bodyLength: number, name: string): string | null {
  if (!digitsOnly(value)) return `${name} must contain digits only.`
  if (value.length === bodyLength) return null
  if (value.length === bodyLength + 1) {
    const expected = eanCheckDigit(value.slice(0, bodyLength))
    return Number(value[bodyLength]) === expected
      ? null
      : `${name} check digit is invalid; expected ${expected}.`
  }
  return `${name} needs ${bodyLength} digits, or ${bodyLength + 1} digits including the check digit.`
}

function utf8Length(value: string): number {
  return new TextEncoder().encode(value).length
}

export function validateBarcodeData(symbology: string, raw: string): string | null {
  const value = raw.trim()
  if (!value) return 'Barcode data is required.'
  switch (symbology) {
    case 'code128':
      return /^[\x20-\x7e]+$/.test(value) ? null : 'Code 128 supports printable ASCII only.'
    case 'code39':
    case 'code93':
      return /^[0-9A-Z \-.$/+%]+$/.test(value)
        ? null
        : 'Use 0-9, A-Z, space, - . $ / + %; do not use * and use uppercase letters.'
    case 'ean13':
      return validateGTIN(value, 12, 'EAN-13')
    case 'ean8':
      return validateGTIN(value, 7, 'EAN-8')
    case 'upca':
      return validateGTIN(value, 11, 'UPC-A')
    case 'upce':
      return validateUPCE(value)
    case 'gs1-128':
      return validateGS1ElementString(value)
    case 'gs1databar':
      return validateDataBar(value, false)
    case 'gs1databarlimited':
      return validateDataBar(value, true)
    case 'itf':
      return digitsOnly(value) && value.length % 2 === 0
        ? null
        : 'ITF needs digits only and an even number of digits.'
    case 'itf14':
      return validateGTIN(value, 13, 'ITF-14')
    case 'codabar': {
      const upper = value.toUpperCase()
      const body = upper.replace(/^[A-D]/, '').replace(/[A-D]$/, '')
      if (!body) {
        return 'Codabar needs data between optional A-D start/stop characters.'
      }
      return /^[0-9\-$:/.+]+$/.test(body)
        ? null
        : 'Codabar accepts digits and - $ : / . + between optional A-D start/stop.'
    }
    case 'qr':
      return utf8Length(value) <= 2953 ? null : 'QR payload is too long (maximum about 2,900 bytes).'
    case 'datamatrix':
      return utf8Length(value) <= 1555 ? null : 'Data Matrix payload is too long (maximum about 1,500 bytes).'
    case 'pdf417':
      return utf8Length(value) <= 1850 ? null : 'PDF417 payload is too long (maximum about 1,800 bytes).'
    case 'aztec':
      return utf8Length(value) <= 1914 ? null : 'Aztec payload is too long (maximum about 1,900 bytes).'
    default:
      return `Unknown symbology ${symbology}.`
  }
}

export function barcodeIs2D(symbology: string): boolean {
  return barcodeDef(symbology).group === '2D'
}

export function barcodeSupportsErrorCorrection(symbology: string): boolean {
  return symbology === 'qr'
}

// barcodeDisplayData returns the value that scanners normally transmit. The
// server normalizes check digits and GS1 framing; this helper is only used for
// showing users what will be encoded, not for changing the stored value.
export function barcodeDisplayData(spec: BarcodeSpec): string {
  return (spec.data || '').trim()
}

export function normalizeBarcodeInput(symbology: string, raw: string): string {
  const value = raw.trim()
  switch (symbology) {
    case 'code39':
    case 'code93':
    case 'codabar':
      return value.toUpperCase()
    case 'gs1databarlimited':
    case 'gs1databar': {
      const end = value.indexOf(')')
      return value.startsWith('(') && end > 0 ? value.slice(end + 1) : value
    }
    default:
      return value
  }
}
