// Microsoft Access (.mdb / .accdb) static-data reader for the browser.
// mdb-reader is MIT licensed; its browser entry expects a global Buffer.

export interface AccessTable {
  name: string
  rows: Record<string, unknown>[]
}

export class AccessPasswordRequiredError extends Error {
  constructor(message = 'Access database password is required') {
    super(message)
    this.name = 'AccessPasswordRequiredError'
  }
}

interface AccessReader {
  getTableNames(options?: { normalTables?: boolean; systemTables?: boolean; linkedTables?: boolean }): string[]
  getTable(name: string): {
    getData(options?: { ignoreCorruptValues?: boolean }): Record<string, unknown>[]
  }
}

type AccessReaderCtor = new (buffer: unknown, options?: { password?: string }) => AccessReader

let readerModulePromise: Promise<{ Reader: AccessReaderCtor; Buffer: { from(data: ArrayBuffer): unknown } }> | null = null

async function loadReader() {
  if (!readerModulePromise) {
    readerModulePromise = (async () => {
      const [bufferModule, processModule] = await Promise.all([import('buffer'), import('process')])
      const BufferCtor = bufferModule.Buffer
      ;(globalThis as unknown as { Buffer?: typeof BufferCtor }).Buffer = BufferCtor
      ;(globalThis as unknown as { process?: unknown }).process = processModule.default || processModule
      const module = await import('mdb-reader/browser')
      const Reader = (module.default || (module as unknown as { MDBReader?: AccessReaderCtor }).MDBReader) as AccessReaderCtor
      if (!Reader) throw new Error('mdb-reader browser entry is unavailable')
      return { Reader, Buffer: BufferCtor }
    })().catch((error) => {
      readerModulePromise = null
      throw error
    })
  }
  return readerModulePromise
}

export async function readAccessTables(fileData: ArrayBuffer, password?: string): Promise<AccessTable[]> {
  const { Reader, Buffer: BufferCtor } = await loadReader()
  let reader: AccessReader
  try {
    reader = new Reader(BufferCtor.from(fileData), password ? { password } : {})
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    if (/wrong password/i.test(message)) throw new AccessPasswordRequiredError(message)
    throw error
  }
  const tables: AccessTable[] = []
  for (const name of reader.getTableNames()) {
    const rows = reader.getTable(name).getData({ ignoreCorruptValues: true })
    tables.push({ name, rows: Array.isArray(rows) ? rows : [] })
  }
  return tables
}
