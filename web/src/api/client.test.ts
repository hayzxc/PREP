import { afterEach, describe, expect, it, vi } from 'vitest'
import { ids } from '@/test/fixtures'
import { apiJson, ApiError, InvalidResponseError, setTransportForTest, setUnauthenticatedHandler, type ApiResponse } from './client'
import { buildUploadForm, fetchMe, login } from './endpoints'
import { describeError } from './errors'
import { profileSchema } from './schemas'

function respondWith(response: ApiResponse) {
  setTransportForTest(() => Promise.resolve(response))
}

afterEach(() => {
  setTransportForTest(null)
  setUnauthenticatedHandler(null)
})

describe('klien API', () => {
  it('memvalidasi respons sukses', async () => {
    respondWith({ status: 200, body: { id: ids.self, name: 'Sari', email: 's@k.test', role: 'staff', division_id: ids.division } })
    const profile = await fetchMe()
    expect(profile.name).toBe('Sari')
  })

  it('menolak respons sukses yang bentuknya salah', async () => {
    respondWith({ status: 200, body: { id: ids.self } })
    await expect(apiJson(profileSchema, { method: 'GET', path: '/me' })).rejects.toBeInstanceOf(InvalidResponseError)
  })

  it('membaca format error {error:{code,message}}', async () => {
    respondWith({ status: 409, body: { error: { code: 'invalid_transition', message: 'Status tidak bisa diubah.' } } })
    const error = await fetchMe().catch((caught: unknown) => caught)
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 409, code: 'invalid_transition', fromServer: true })
  })

  it('memberi kode dari status HTTP saat body error bukan JSON', async () => {
    respondWith({ status: 413, body: null })
    const error = await fetchMe().catch((caught: unknown) => caught)
    expect(error).toMatchObject({ status: 413, code: 'file_too_large', fromServer: false })
  })

  it('memanggil penanganan 401 untuk request bersesi', async () => {
    const handler = vi.fn()
    setUnauthenticatedHandler(handler)
    respondWith({ status: 401, body: { error: { code: 'unauthenticated', message: 'Silakan masuk terlebih dahulu.' } } })
    await expect(fetchMe()).rejects.toBeInstanceOf(ApiError)
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('tidak memanggil penanganan 401 saat login gagal', async () => {
    const handler = vi.fn()
    setUnauthenticatedHandler(handler)
    respondWith({ status: 401, body: { error: { code: 'unauthenticated', message: 'Email atau password salah.' } } })
    await expect(login('a@k.test', 'salah')).rejects.toBeInstanceOf(ApiError)
    expect(handler).not.toHaveBeenCalled()
  })
})

describe('pesan error berbahasa Indonesia', () => {
  it('413 file terlalu besar', () => {
    expect(describeError(new ApiError(413, 'file_too_large', 'Ukuran file melebihi batas.', true))).toBe(
      'Ukuran file melebihi batas yang diizinkan server.',
    )
  })

  it('422 file ditolak', () => {
    expect(describeError(new ApiError(422, 'file_rejected', 'File ditolak.', true))).toBe(
      'File ditolak: tipe file tidak diizinkan atau terdeteksi virus.',
    )
  })

  it('422 memakai alasan spesifik dari server bila ada', () => {
    expect(describeError(new ApiError(422, 'file_rejected', 'Terdeteksi virus.', true))).toBe('Terdeteksi virus.')
  })

  it('503 pemindai tidak tersedia', () => {
    expect(describeError(new ApiError(503, 'scanner_unavailable', 'x', false))).toBe(
      'Pemindai virus sedang tidak tersedia. Coba lagi beberapa saat lagi.',
    )
  })

  it('403 tanpa pesan server memakai teks bawaan', () => {
    expect(describeError(new ApiError(403, 'forbidden', '', false))).toBe('Anda tidak punya izin untuk aksi ini.')
  })
})

describe('buildUploadForm', () => {
  const file = new File(['isi'], 'laporan.pdf', { type: 'application/pdf' })

  it('mengirim field tujuan sebelum file', () => {
    const form = buildUploadForm({
      target: { kind: 'users', userIds: [ids.other, ids.third] },
      file,
      body: 'Mohon dicek',
      clientMsgId: ids.file,
    })
    const keys = [...form.keys()]
    expect(keys).toEqual(['recipient_ids', 'recipient_ids', 'client_msg_id', 'body', 'file'])
    expect(form.getAll('recipient_ids')).toEqual([ids.other, ids.third])
  })

  it('lampiran tugas tidak membawa client_msg_id atau body', () => {
    const form = buildUploadForm({ target: { kind: 'task', taskId: ids.task }, file, body: 'abaikan', clientMsgId: ids.file })
    expect([...form.keys()]).toEqual(['task_id', 'file'])
  })

  it('kiriman ke channel memakai conversation_id', () => {
    const form = buildUploadForm({
      target: { kind: 'conversation', conversationId: ids.conversation },
      file,
      body: '',
      clientMsgId: ids.file,
    })
    expect([...form.keys()]).toEqual(['conversation_id', 'client_msg_id', 'file'])
  })
})
