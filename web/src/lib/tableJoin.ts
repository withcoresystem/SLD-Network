// Offline left-join helper for multi-table static sources (Access, Excel,
// JSON table collections). No SQL engine is required for the common case:
// keep every base row and add columns from related tables by matching keys.

export interface DataTable {
  name: string
  rows: Record<string, unknown>[]
}

export interface TableJoinSpec {
  table: string
  leftColumn: string
  rightColumn: string
}

export interface TableJoinConfig {
  baseTable: string
  joins: TableJoinSpec[]
}

export interface JoinedRowsResult {
  rows: Record<string, unknown>[]
  columns: string[]
}

export function tableColumns(rows: Record<string, unknown>[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const row of rows) {
    for (const key of Object.keys(row || {})) {
      if (seen.has(key)) continue
      seen.add(key)
      out.push(key)
    }
  }
  return out
}

export function joinTableLabel(config: TableJoinConfig | null | undefined): string {
  if (!config) return ''
  const joined = config.joins.map((join) => join.table).filter(Boolean)
  return [config.baseTable, ...joined].filter(Boolean).join(' + ')
}

function joinKey(value: unknown): string | null {
  if (value === null || value === undefined) return null
  const text = String(value).trim()
  return text === '' ? null : text
}

function uniqueColumnName(base: string, usedLower: Set<string>): string {
  let name = base
  let suffix = 2
  while (usedLower.has(name.toLowerCase())) {
    name = `${base}_${suffix}`
    suffix += 1
  }
  usedLower.add(name.toLowerCase())
  return name
}

export function validateTableJoin(tables: DataTable[], config: TableJoinConfig): string {
  if (!config.baseTable) return 'Choose a base table.'
  const base = tables.find((table) => table.name === config.baseTable)
  if (!base) return 'Base table was not found.'
  if (!config.joins.length) return 'Add at least one join.'
  const baseColumns = new Set(tableColumns(base.rows))
  const joinedTables = new Set<string>()
  for (const join of config.joins) {
    if (!join.table) return 'Choose a table to join.'
    if (join.table === config.baseTable) return 'A table cannot be joined to itself.'
    if (joinedTables.has(join.table)) return `Table “${join.table}” is joined more than once.`
    joinedTables.add(join.table)
    const right = tables.find((table) => table.name === join.table)
    if (!right) return `Table “${join.table}” was not found.`
    if (!join.leftColumn || !baseColumns.has(join.leftColumn)) return `Choose a column from ${config.baseTable}.`
    const rightColumns = tableColumns(right.rows)
    if (!join.rightColumn || !rightColumns.includes(join.rightColumn)) return `Choose a column from ${join.table}.`
  }
  return ''
}

export function joinTableRows(tables: DataTable[], config: TableJoinConfig): JoinedRowsResult {
  const error = validateTableJoin(tables, config)
  if (error) throw new Error(error)
  const base = tables.find((table) => table.name === config.baseTable)!
  let rows: Record<string, unknown>[] = base.rows.map((row) => ({ ...row }))
  const columns = tableColumns(base.rows)
  const usedNames = new Set(columns.map((column) => column.toLowerCase()))
  for (const join of config.joins) {
    const right = tables.find((table) => table.name === join.table)!
    const rightColumns = tableColumns(right.rows)
    const outputName = new Map<string, string>()
    for (const column of rightColumns) {
      const preferred = usedNames.has(column.toLowerCase()) ? `${join.table}.${column}` : column
      const name = uniqueColumnName(preferred, usedNames)
      outputName.set(column, name)
    }
    const index = new Map<string, Record<string, unknown>[]>()
    for (const rightRow of right.rows) {
      const key = joinKey(rightRow[join.rightColumn])
      if (key === null) continue
      const bucket = index.get(key)
      if (bucket) bucket.push(rightRow)
      else index.set(key, [rightRow])
    }
    const nextRows: Record<string, unknown>[] = []
    for (const leftRow of rows) {
      const key = joinKey(leftRow[join.leftColumn])
      const matches = key === null ? undefined : index.get(key)
      const sources: Array<Record<string, unknown> | null> = matches && matches.length ? matches : [null]
      for (const source of sources) {
        const combined: Record<string, unknown> = { ...leftRow }
        for (const column of rightColumns) {
          const name = outputName.get(column)!
          combined[name] = source ? (source[column] ?? '') : ''
        }
        nextRows.push(combined)
      }
    }
    rows = nextRows
    for (const column of rightColumns) columns.push(outputName.get(column)!)
  }
  return { rows, columns }
}
