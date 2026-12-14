export interface BackoffOptions {
  baseMs: number
  maxMs: number
  random: () => number
}

export const defaultBackoff: BackoffOptions = {
  baseMs: 1000,
  maxMs: 30000,
  random: Math.random,
}

export function backoffDelay(attempt: number, options: BackoffOptions = defaultBackoff): number {
  const exponent = Math.max(0, Math.min(attempt, 30))
  const ceiling = Math.min(options.maxMs, options.baseMs * 2 ** exponent)
  const half = ceiling / 2
  return Math.round(half + options.random() * half)
}
