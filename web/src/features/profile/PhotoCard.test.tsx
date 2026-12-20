import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { makeProfile, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { preparePhoto } from './photo'
import { PhotoCard } from './PhotoCard'

vi.mock('./photo', async (original) => ({ ...(await original<typeof import('./photo')>()), preparePhoto: vi.fn() }))

beforeEach(() => {
  vi.mocked(preparePhoto).mockResolvedValue(new Blob(['kecil'], { type: 'image/jpeg' }))
})

afterEach(() => {
  setTransportForTest(null)
})

describe('foto profil', () => {
  it('foto yang dipilih diperkecil lalu diunggah', async () => {
    const requests = renderWithApi(<PhotoCard me={makeProfile('staff')} />, { 'POST /me/avatar': { avatar_id: ids.file } })
    expect(screen.queryByRole('button', { name: 'Hapus foto' })).toBeNull()
    await userEvent.upload(screen.getByLabelText('Pilih foto profil'), new File(['asli'], 'saya.png', { type: 'image/png' }))
    await waitFor(() => {
      const sent = requests.find((req) => req.path === '/me/avatar')
      expect(sent?.method).toBe('POST')
      expect(sent?.form?.get('file')).toBeInstanceOf(Blob)
    })
  })

  it('foto yang ada bisa dihapus', async () => {
    const requests = renderWithApi(<PhotoCard me={makeProfile('staff', { avatar_id: ids.file })} />, {})
    await userEvent.click(screen.getByRole('button', { name: 'Hapus foto' }))
    await waitFor(() => {
      expect(requests.map((req) => `${req.method} ${req.path}`)).toContain('DELETE /me/avatar')
    })
  })

  it('berkas selain JPG dan PNG ditolak sebelum diunggah', async () => {
    const actual = await vi.importActual<typeof import('./photo')>('./photo')
    await expect(actual.preparePhoto(new File(['x'], 'a.gif', { type: 'image/gif' }))).rejects.toThrow('Foto harus JPG atau PNG.')
  })
})
