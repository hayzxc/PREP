import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ids } from '@/test/fixtures'
import { MessageBody } from './MessageBody'

const names: Record<string, string> = { [ids.other]: 'Budi', [ids.self]: 'Sari' }
const nameOf = (userId: string) => names[userId] ?? 'Pengguna tidak dikenal'

describe('MessageBody', () => {
  it('menampilkan mention sebagai nama', () => {
    const { container } = render(<MessageBody body={`Halo <@${ids.other}>!`} nameOf={nameOf} selfId={ids.self} />)
    expect(container.textContent).toBe('Halo @Budi!')
    expect(screen.getByText('@Budi').getAttribute('data-mention')).toBe(ids.other)
  })

  it('merender HTML di isi pesan sebagai teks, bukan elemen', () => {
    const body = `<img src=x onerror="alert(1)"><script>alert(2)</script><b>tebal</b> <@${ids.other}>`
    const { container } = render(<MessageBody body={body} nameOf={nameOf} selfId={ids.self} />)
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('b')).toBeNull()
    expect(container.textContent).toBe('<img src=x onerror="alert(1)"><script>alert(2)</script><b>tebal</b> @Budi')
  })

  it('nama pengguna yang berisi HTML juga tampil sebagai teks', () => {
    const { container } = render(<MessageBody body={`<@${ids.third}>`} nameOf={() => '<i>Jahil</i>'} selfId={ids.self} />)
    expect(container.querySelector('i')).toBeNull()
    expect(container.textContent).toBe('@<i>Jahil</i>')
  })

  it('mention yang tidak dikenal tetap aman', () => {
    const { container } = render(<MessageBody body={`<@${ids.third}>`} nameOf={nameOf} selfId={ids.self} />)
    expect(container.textContent).toBe('@Pengguna tidak dikenal')
  })
})
