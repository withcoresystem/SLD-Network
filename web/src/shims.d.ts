declare module 'process' {
  const process: {
    browser?: boolean
    env?: Record<string, string | undefined>
    version?: string
    nextTick?: (callback: (...args: unknown[]) => void, ...args: unknown[]) => void
    [key: string]: unknown
  }
  export default process
}
