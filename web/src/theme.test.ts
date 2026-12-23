import { describe, expect, it } from 'vitest'
import css from './index.css?raw'

const HEX = '#[0-9a-f]{6}'
const tokens = new Map(
  [...css.matchAll(new RegExp(`--([a-z0-9-]+): light-dark\\((${HEX}), (${HEX})\\);`, 'g'))].map((match) => [
    match[1] ?? '',
    { terang: match[2] ?? '', gelap: match[3] ?? '' },
  ]),
)

function luminance(hex: string): number {
  const [red = 0, green = 0, blue = 0] = [1, 3, 5]
    .map((start) => Number.parseInt(hex.slice(start, start + 2), 16) / 255)
    .map((value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4))
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue
}

function contrast(first: string, second: string): number {
  const [light = 0, dark = 0] = [luminance(first), luminance(second)].sort((a, b) => b - a)
  return (light + 0.05) / (dark + 0.05)
}

const surfaces = ['background', 'card', 'popover', 'muted', 'secondary']
const statuses = ['success', 'warning', 'info', 'destructive']
const identities = Array.from({ length: 8 }, (_, index) => `identity-${String(index + 1)}`)

const textPairs: [string, string][] = [
  ...surfaces.flatMap((surface): [string, string][] => [
    ['foreground', surface],
    ['muted-foreground', surface],
    ['brand', surface],
  ]),
  ['primary-foreground', 'primary'],
  ['primary-foreground', 'primary-hover'],
  ['primary-foreground', 'art'],
  ['alert-foreground', 'alert'],
  ['accent-foreground', 'accent'],
  ['foreground', 'accent'],
  ['muted-foreground', 'accent'],
  ...statuses.flatMap((status): [string, string][] => [
    [status, `${status}-soft`],
    [status, 'card'],
  ]),
  ['foreground', 'bubble-own'],
  ['foreground', 'bubble-other'],
  ['brand', 'bubble-own'],
  ['brand', 'bubble-other'],
  ['bubble-meta', 'bubble-own'],
  ['bubble-meta', 'bubble-other'],
  ...identities.flatMap((identity): [string, string][] => [
    [`${identity}-foreground`, identity],
    [`${identity}-foreground`, 'bubble-other'],
  ]),
]
const boundaryPairs: [string, string][] = [
  ['input', 'background'],
  ['input', 'card'],
  ['ring', 'background'],
  ['ring', 'card'],
]

function weakPairs(pairs: [string, string][], minimum: number): string[] {
  return pairs.flatMap(([front, back]) =>
    (['terang', 'gelap'] as const).flatMap((mode) => {
      const ratio = contrast(tokens.get(front)?.[mode] ?? '#000000', tokens.get(back)?.[mode] ?? '#000000')
      return ratio < minimum ? [`${front} di ${back} (${mode}): ${ratio.toFixed(2)}`] : []
    }),
  )
}

const sources = import.meta.glob<string>(['./**/*.tsx', '!./**/*.test.tsx'], { query: '?raw', import: 'default', eager: true })
const directColor =
  /(?:^|[\s'"`:])(?:bg|text|border|ring|fill|stroke|from|via|to|outline|divide|shadow|accent|caret|decoration)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white)\b|--color-[a-z]+-\d|#[0-9a-f]{6}\b|\bdark:/

describe('tema', () => {
  it('UI-01: komponen hanya memakai token warna', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(30)
    expect(Object.keys(sources).filter((path) => directColor.test(sources[path] ?? ''))).toEqual([])
  })

  it('UI-02: kontras teks minimal 4,5:1 di mode terang dan gelap', () => {
    expect(weakPairs(textPairs, 4.5)).toEqual([])
  })

  it('UI-02: batas isian dan penanda fokus minimal 3:1 di mode terang dan gelap', () => {
    expect(weakPairs(boundaryPairs, 3)).toEqual([])
  })
})
