import { expect, it } from 'vitest'
import { identityClass, identityTextClass } from './identity'

const uuids = Array.from({ length: 64 }, (_, index) => `0193c1a2-7b3c-7000-8000-${index.toString(16).padStart(12, '0')}`)

it('warna identitas selalu sama untuk ID yang sama', () => {
  for (const id of uuids) {
    expect(identityClass(id)).toBe(identityClass(id))
    expect(identityClass(id).endsWith(identityTextClass(id))).toBe(true)
  }
})

it('warna identitas tersebar ke semua pilihan', () => {
  expect(new Set(uuids.map(identityClass)).size).toBe(8)
})
