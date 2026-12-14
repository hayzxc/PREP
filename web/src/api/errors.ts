import { ApiError, InvalidResponseError, NetworkError } from './client'

const fixedMessages: Record<string, string> = {
  file_too_large: 'Ukuran file melebihi batas yang diizinkan server.',
  scanner_unavailable: 'Pemindai virus sedang tidak tersedia. Coba lagi beberapa saat lagi.',
  rate_limited: 'Terlalu banyak percobaan. Coba lagi nanti.',
  internal_error: 'Terjadi kesalahan pada server. Coba lagi nanti.',
}

const fallbackMessages: Record<string, string> = {
  validation_error: 'Data yang dikirim tidak valid.',
  unauthenticated: 'Sesi Anda berakhir. Silakan masuk kembali.',
  forbidden: 'Anda tidak punya izin untuk aksi ini.',
  not_found: 'Data tidak ditemukan atau Anda tidak punya akses.',
  invalid_transition: 'Status tidak bisa diubah.',
  file_rejected: 'File ditolak: tipe file tidak diizinkan atau terdeteksi virus.',
  method_not_allowed: 'Aksi ini tidak didukung server.',
}

export function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    const fixed = fixedMessages[error.code]
    if (fixed) {
      return fixed
    }
    if (error.code === 'file_rejected' && (!error.fromServer || error.message === 'File ditolak.')) {
      return fallbackMessages.file_rejected ?? error.message
    }
    if (error.fromServer && error.message.trim() !== '') {
      return error.message
    }
    return fallbackMessages[error.code] ?? 'Terjadi kesalahan. Coba lagi.'
  }
  if (error instanceof NetworkError) {
    return error.message
  }
  if (error instanceof InvalidResponseError) {
    return 'Respons server tidak dikenali. Muat ulang halaman atau hubungi admin.'
  }
  return 'Terjadi kesalahan. Coba lagi.'
}

export function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403
}

export function isNotFound(error: unknown): boolean {
  return error instanceof ApiError && error.status === 404
}
