import { describe, expect, it } from 'vitest'
import { ids } from '@/test/fixtures'
import { activeMentionQuery, bodyToPlainText, encodeMentions, mentionsUser, parseBody } from './mention'

describe('parseBody', () => {
  it('memisahkan teks dan mention', () => {
    expect(parseBody(`Halo <@${ids.other}>, cek ya`)).toEqual([
      { kind: 'text', text: 'Halo ' },
      { kind: 'mention', userId: ids.other },
      { kind: 'text', text: ', cek ya' },
    ])
  })

  it('membiarkan pola yang bukan UUID sebagai teks', () => {
    expect(parseBody('<@admin> dan <@123>')).toEqual([{ kind: 'text', text: '<@admin> dan <@123>' }])
  })

  it('membiarkan HTML sebagai teks biasa', () => {
    expect(parseBody('<img src=x onerror=alert(1)>')).toEqual([{ kind: 'text', text: '<img src=x onerror=alert(1)>' }])
  })

  it('mendeteksi mention untuk user tertentu', () => {
    expect(mentionsUser(`<@${ids.self}>`, ids.self)).toBe(true)
    expect(mentionsUser(`<@${ids.other}>`, ids.self)).toBe(false)
  })

  it('mengubah body menjadi teks polos dengan nama', () => {
    expect(bodyToPlainText(`Tolong <@${ids.other}>`, () => 'Budi')).toBe('Tolong @Budi')
  })
})

describe('encodeMentions', () => {
  it('mengubah @Nama yang dipilih menjadi <@USER_ID>', () => {
    expect(encodeMentions('Halo @Budi Santoso dan @Ani', [
      { userId: ids.other, name: 'Budi Santoso' },
      { userId: ids.third, name: 'Ani' },
    ])).toBe(`Halo <@${ids.other}> dan <@${ids.third}>`)
  })

  it('nama yang lebih panjang diproses lebih dulu', () => {
    expect(encodeMentions('@Budi Santoso', [
      { userId: ids.third, name: 'Budi' },
      { userId: ids.other, name: 'Budi Santoso' },
    ])).toBe(`<@${ids.other}>`)
  })

  it('teks tanpa mention tidak berubah', () => {
    expect(encodeMentions('email saya a@b.test', [])).toBe('email saya a@b.test')
  })
})

describe('activeMentionQuery', () => {
  it('membaca kata setelah @ di posisi kursor', () => {
    expect(activeMentionQuery('halo @bu')).toBe('bu')
    expect(activeMentionQuery('@')).toBe('')
  })

  it('tidak aktif untuk alamat email atau setelah spasi', () => {
    expect(activeMentionQuery('a@b')).toBeNull()
    expect(activeMentionQuery('@budi ')).toBeNull()
  })
})
