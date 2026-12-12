// Extract named SQL parameters (:name) from a query. Ignores PostgreSQL casts
// (::type). Values are bound by the server through the database driver.
export function namedQueryParams(query: string): string[] {
  if (!query) return []
  const found: string[] = []
  const seen = new Set<string>()
  const re = /(^|[^:]):([A-Za-z_][A-Za-z0-9_]*)/g
  for (const match of query.matchAll(re)) {
    const name = match[2]
    if (!name || seen.has(name)) continue
    seen.add(name)
    found.push(name)
  }
  return found
}

export function emptyParams(names: string[], existing: Record<string, string> = {}): Record<string, string> {
  const out: Record<string, string> = {}
  for (const name of names) out[name] = existing[name] ?? ''
  return out
}
