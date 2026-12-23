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
  { id: 'ean13', group: '1D', common: true, label: 'EAN-13 / JAN-13', sample: '123456789012', rule: '12 digits (check digit added automatically) or 13 digits with a valid check digit.' },
  { id: 'ean8', group: '1D', common: true, label: 'EAN-8 / JAN-8', sample: '1234567', rule: '7 digits (check digit added automatically) or 8 digits with a valid check digit.' },
  { id: 'upca', group: '1D', common: true, label: 'UPC-A', sample: '012345678905', rule: '12 digits with a valid check digit.' },
  { id: 'upce', group: '1D', common: true, label: 'UPC-E', sample: '04252614', rule: '6 digits (number system 0), 7 digits (number system + 6), or 8 digits with check digit.' },
  { id: 'gs1-128', group: '1D', common: true, label: 'GS1-128 (UCC/EAN-128)', sample: '(01)12345678901231(10)LOT-1', rule: 'GS1 element string: use (AI)value groups or | as an FNC1 separator.' },
  { id: 'gs1databar', group: '1D', common: false, label: 'GS1 DataBar Omnidirectional', sample: '(01)00012345678905', rule: '13 digits or 14 digits with check digit, optionally prefixed with (01).' },
  { id: 'gs1databartruncated', group: '1D', common: false, label: 'GS1 DataBar Truncated', sample: '(01)00012345678905', rule: '13 digits or 14 digits with check digit, optionally prefixed with (01).' },
  { id: 'gs1databarstacked', group: '1D', common: false, label: 'GS1 DataBar Stacked', sample: '(01)00012345678905', rule: '13 digits or 14 digits with check digit; printed as a two-row stacked symbol.' },
  { id: 'gs1databarstackedomni', group: '1D', common: false, label: 'GS1 DataBar Stacked Omnidirectional', sample: '(01)00012345678905', rule: '13 digits or 14 digits with check digit; stacked omnidirectional symbol.' },
  { id: 'gs1databarlimited', group: '1D', common: false, label: 'GS1 DataBar Limited', sample: '(01)00012345678905', rule: 'GTIN starting with 0 or 1; 13 digits or 14 digits with check digit.' },
  { id: 'gs1databarexpanded', group: '1D', common: false, label: 'GS1 DataBar Expanded', sample: '(01)09521234543213(3103)000123', rule: 'GS1 element string with (AI)value groups; supports variable and fixed AIs.' },
  { id: 'gs1databarexpandedstacked', group: '1D', common: false, label: 'GS1 DataBar Expanded Stacked', sample: '(01)09521234543213(3103)000123', rule: 'GS1 element string; automatically stacked in up to four segments per row.' },
  { id: 'code93', group: '1D', common: false, label: 'Code 93', sample: 'SLD-000123', rule: '0-9, A-Z, space, - . $ / + %. Use uppercase.' },
  { id: 'itf', group: '1D', common: false, label: 'ITF (Interleaved 2 of 5)', sample: '123456', rule: 'Digits only, even number of digits.' },
  { id: 'itf14', group: '1D', common: false, label: 'ITF-14 (EAN-14)', sample: '1234567890123', rule: '13 digits (check digit added automatically) or 14 digits with a valid check digit.' },
  { id: 'codabar', group: '1D', common: false, label: 'Codabar (NW-7)', sample: 'A123456A', rule: 'Digits and - $ : / . +; optional A-D start/stop characters are added automatically.' },
  { id: 'industrial2of5', group: '1D', common: false, label: 'Industrial 2 of 5', sample: '123456', rule: 'Digits only; wide/narrow bars, discrete symbol.' },
  { id: 'matrix2of5', group: '1D', common: false, label: 'Matrix 2 of 5', sample: '123456', rule: 'Digits only; SATO Matrix 2 of 5 pattern.' },
  { id: 'msi', group: '1D', common: false, label: 'MSI (Modified Plessey)', sample: '123456', rule: 'Digits only; Mod 10 check digit added automatically.' },
  { id: 'postnet', group: '1D', common: false, label: 'POSTNET', sample: '01234', rule: 'USPS POSTNET: 5, 6, 9 or 11 digits; check digit added automatically.' },
  { id: 'upcaddon', group: '1D', common: false, label: 'UPC/EAN Add-on', sample: '12345', rule: '2 or 5 digits; place next to a main UPC/EAN symbol (scanners need both parts).' },
  { id: 'bookland', group: '1D', common: false, label: 'Bookland (ISBN)', sample: '978-1-56581-231-4', rule: 'ISBN-10 (with X) or 12/13-digit EAN starting with 978 or 979; check digit validated.' },
  { id: 'uspsimb', group: '1D', common: false, label: 'USPS Intelligent Mail (IMb)', sample: '5337977723499454492851135759461', rule: 'USPS Intelligent Mail: 20-digit tracking code plus optional 5, 9 or 11 digit routing code.' },
  { id: 'qr', group: '2D', common: true, label: 'QR Code', sample: 'https://sld.local/o/000123', rule: 'Text or URL, up to about 2,900 bytes.' },
  { id: 'microqr', group: '2D', common: false, label: 'Micro QR Code', sample: '1234', rule: 'Short text or digits; compact Micro QR (default error correction M).' },
  { id: 'rmqr', group: '2D', common: false, label: 'rMQR Code', sample: 'SLD-000123', rule: 'Rectangular Micro QR Code (ISO/IEC 23941); version selected automatically (default M).' },
  { id: 'datamatrix', group: '2D', common: true, label: 'Data Matrix (ECC200)', sample: 'SLD-000123', rule: 'Text, up to about 1,500 bytes.' },
  { id: 'gs1datamatrix', group: '2D', common: false, label: 'GS1 Data Matrix', sample: '(01)09521234543213(17)120508(10)ABCD1234', rule: 'GS1 Data Matrix (ECC200 with FNC1): use (AI)value groups.' },
  { id: 'pdf417', group: '2D', common: false, label: 'PDF417', sample: 'SLD-000123', rule: 'Text, up to about 1,800 bytes.' },
  { id: 'micropdf417', group: '2D', common: false, label: 'MicroPDF417', sample: 'SLD-000123', rule: 'Compact stacked 2D symbol; text up to about 250 bytes.' },
  { id: 'maxicode', group: '2D', common: false, label: 'MaxiCode', sample: 'SLD-000123', rule: 'Mode 4 standard symbol for text or digits (up to about 93 characters).' },
  { id: 'aztec', group: '2D', common: false, label: 'Aztec Code', sample: 'SLD-000123', rule: 'Text, up to about 1,900 bytes.' },
  { id: 'gs1qr', group: '2D', common: false, label: 'GS1 QR Code', sample: '(01)09521234543213(17)120508(10)ABCD1234', rule: 'GS1 QR Code with FNC1: use (AI)value groups.' },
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

function validateGS1ElementString(value: string, name = 'GS1-128'): string | null {
  if (!value.startsWith('(')) {
    return /^[\x20-\x7e]+$/.test(value)
      ? null
      : `${name} supports printable ASCII and | separators only.`
  }
  let i = 0
  let first = true
  while (i < value.length) {
    if (value[i] !== '(') return 'Each GS1 field must start with "(".'
    const end = value.indexOf(')', i)
    if (end < 0) return `${name} has an unterminated application identifier.`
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
  return first ? `${name} data is required.` : null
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

function normalizeBooklandValue(raw: string): { value?: string; error?: string } {
  const s = raw.trim().toUpperCase().replace(/[-\s]+/g, '')
  if (!s) return { error: 'Bookland/ISBN data is required.' }
  if (s.length === 10) {
    if (!/^[0-9]{9}[0-9X]$/.test(s)) return { error: 'ISBN-10 needs 9 digits followed by a check digit or X.' }
    let sum = 0
    for (let i = 0; i < 9; i++) sum += (10 - i) * Number(s[i])
    const last = s[9] === 'X' ? 10 : Number(s[9])
    if ((sum + last) % 11 !== 0) return { error: 'ISBN-10 check digit is invalid.' }
    const body = `978${s.slice(0, 9)}`
    return { value: `${body}${eanCheckDigit(body)}` }
  }
  if (!digitsOnly(s)) return { error: 'Bookland/ISBN needs ISBN-10 or digits only.' }
  if (s.length !== 12 && s.length !== 13) return { error: 'Bookland/ISBN needs ISBN-10 or 12/13 digits.' }
  const body = s.slice(0, 12)
  if (!body.startsWith('978') && !body.startsWith('979')) return { error: 'Bookland/ISBN must start with 978 or 979.' }
  const check = eanCheckDigit(body)
  if (s.length === 13 && Number(s[12]) !== check) return { error: `Bookland/ISBN check digit is invalid; expected ${check}.` }
  return { value: `${body}${check}` }
}

function validateGS1Strict(value: string, name: string): string | null {
  if (!value.startsWith('(')) return `${name} needs a GS1 element string with (AI)value groups, for example (01)09521234543213.`
  return validateGS1ElementString(value, name)
}

function validateUSPSIntelligentMail(value: string): string | null {
  const compact = value.replace(/[\s-]+/g, '')
  if (!digitsOnly(compact)) return 'USPS Intelligent Mail needs digits only (spaces and hyphens are allowed).'
  if (![20, 25, 29, 31].includes(compact.length)) {
    return 'USPS Intelligent Mail needs a 20-digit tracking code plus an optional 5, 9 or 11 digit routing code.'
  }
  if (compact[1] > '4') return 'USPS Intelligent Mail second barcode ID digit must be 0-4.'
  return null
}

// barcodeEncodeData returns the payload passed to the canvas/export encoder.
// Existing symbologies keep their raw value; new SATO symbologies trim input
// and normalize Bookland/ISBN to EAN-13 so preview and export agree.
export function barcodeEncodeData(symbology: string, raw: string): string {
  if (symbology === 'bookland') {
    const result = normalizeBooklandValue(raw)
    return result.value || raw.trim()
  }
  switch (symbology) {
    case 'industrial2of5':
    case 'matrix2of5':
    case 'msi':
    case 'postnet':
    case 'upcaddon':
    case 'uspsimb':
    case 'gs1databartruncated':
    case 'gs1databarstacked':
    case 'gs1databarstackedomni':
    case 'gs1databarexpanded':
    case 'gs1databarexpandedstacked':
    case 'gs1datamatrix':
    case 'microqr':
    case 'rmqr':
    case 'micropdf417':
    case 'maxicode':
    case 'gs1qr':
      return raw.trim()
    default:
      return raw
  }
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
    case 'industrial2of5':
    case 'matrix2of5':
    case 'msi':
      return digitsOnly(value) ? null : 'Digits only.'
    case 'postnet':
      return digitsOnly(value) && [5, 6, 9, 11].includes(value.length)
        ? null
        : 'POSTNET needs 5, 6, 9 or 11 digits.'
    case 'upcaddon':
      return digitsOnly(value) && (value.length === 2 || value.length === 5)
        ? null
        : 'UPC/EAN add-on needs 2 or 5 digits.'
    case 'bookland':
      return normalizeBooklandValue(value).error || null
    case 'uspsimb':
      return validateUSPSIntelligentMail(value)
    case 'gs1databartruncated':
    case 'gs1databarstacked':
    case 'gs1databarstackedomni':
      return validateDataBar(value, false)
    case 'gs1databarexpanded':
    case 'gs1databarexpandedstacked':
      return validateGS1Strict(value, 'GS1 DataBar Expanded')
    case 'qr':
      return utf8Length(value) <= 2953 ? null : 'QR payload is too long (maximum about 2,900 bytes).'
    case 'microqr':
      return utf8Length(value) <= 35 ? null : 'Micro QR payload is too long (maximum about 35 bytes).'
    case 'rmqr':
      return utf8Length(value) <= 150 ? null : 'rMQR payload is too long (maximum about 150 bytes).'
    case 'datamatrix':
      return utf8Length(value) <= 1555 ? null : 'Data Matrix payload is too long (maximum about 1,500 bytes).'
    case 'gs1datamatrix': {
      const err = validateGS1Strict(value, 'GS1 Data Matrix')
      return err || (utf8Length(value) <= 1555 ? null : 'GS1 Data Matrix payload is too long (maximum about 1,500 bytes).')
    }
    case 'pdf417':
      return utf8Length(value) <= 1850 ? null : 'PDF417 payload is too long (maximum about 1,800 bytes).'
    case 'micropdf417':
      return utf8Length(value) <= 250 ? null : 'MicroPDF417 payload is too long (maximum about 250 bytes).'
    case 'maxicode':
      return utf8Length(value) <= 93 ? null : 'MaxiCode payload is too long (maximum about 93 characters).'
    case 'aztec':
      return utf8Length(value) <= 1914 ? null : 'Aztec payload is too long (maximum about 1,900 bytes).'
    case 'gs1qr': {
      const err = validateGS1Strict(value, 'GS1 QR Code')
      return err || (utf8Length(value) <= 2953 ? null : 'GS1 QR Code payload is too long (maximum about 2,900 bytes).')
    }
    default:
      return `Unknown symbology ${symbology}.`
  }
}

export function barcodeIs2D(symbology: string): boolean {
  return barcodeDef(symbology).group === '2D'
}

export function barcodeSupportsErrorCorrection(symbology: string): boolean {
  return symbology === 'qr' || symbology === 'gs1qr'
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
