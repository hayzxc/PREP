import { describe, expect, it } from 'vitest'
import { ids } from '@/test/fixtures'
import { recipientStatuses } from './FileDialog'

describe('FILE-06: Pengirim bisa melihat siapa yang sudah mengunduh', () => {
  it('menghitung status unduh per penerima', () => {
    const statuses = recipientStatuses({
      id: ids.file,
      owner_id: ids.self,
      original_name: 'laporan.pdf',
      size_bytes: 10,
      mime_type: 'application/pdf',
      created_at: '2026-12-14T04:00:00Z',
      revoked_at: null,
      recipients: [
        { user_id: ids.other, revoked_at: null },
        { user_id: ids.third, revoked_at: '2026-12-14T06:00:00Z' },
      ],
      downloads: [
        { user_id: ids.other, downloaded_at: '2026-12-14T05:00:00Z' },
        { user_id: ids.other, downloaded_at: '2026-12-14T05:30:00Z' },
      ],
    })
    expect(statuses).toEqual([
      { userId: ids.other, revokedAt: null, downloadCount: 2, lastDownloadedAt: '2026-12-14T05:30:00Z' },
      { userId: ids.third, revokedAt: '2026-12-14T06:00:00Z', downloadCount: 0, lastDownloadedAt: null },
    ])
  })
})
