import { describe, expect, it } from 'vitest'
import { backoffDelay } from './backoff'

const fixed = (value: number) => ({ baseMs: 1000, maxMs: 30000, random: () => value })

describe('backoffDelay', () => {
  it('jeda membesar dua kali lipat tiap percobaan', () => {
    const delays = [0, 1, 2, 3, 4].map((attempt) => backoffDelay(attempt, fixed(1)))
    expect(delays).toEqual([1000, 2000, 4000, 8000, 16000])
  })

  it('jeda tidak melewati batas maksimum', () => {
    expect(backoffDelay(10, fixed(1))).toBe(30000)
    expect(backoffDelay(1000, fixed(1))).toBe(30000)
  })

  it('jitter berada di antara setengah dan penuh nilai jeda', () => {
    expect(backoffDelay(3, fixed(0))).toBe(4000)
    expect(backoffDelay(3, fixed(0.5))).toBe(6000)
    expect(backoffDelay(3, fixed(0.999))).toBeLessThanOrEqual(8000)
  })
})
