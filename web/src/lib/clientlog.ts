import { api } from './api'

type LogLevel = 'info' | 'warn' | 'error'

function safeContext(value: unknown): unknown {
  if (value === undefined) return undefined
  try {
    return JSON.parse(JSON.stringify(value))
  } catch {
    return String(value)
  }
}

export function clientLog(level: LogLevel, message: string, context?: unknown, stack?: string) {
  const safe = safeContext(context)
  if (level === 'error') console.error('[SLD]', message, safe, stack || '')
  else if (level === 'warn') console.warn('[SLD]', message, safe)
  else console.info('[SLD]', message, safe)
  void api.clientLog({
    level,
    message,
    context: safe,
    stack: stack || (context instanceof Error ? context.stack : undefined),
    route: window.location.pathname,
    at: new Date().toISOString(),
  }).catch(() => {})
}
