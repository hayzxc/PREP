import { describe, expect, it } from 'vitest'
import { z } from 'zod'
import { ids, makeMessage, makeMessageFile } from '@/test/fixtures'
import {
  approvalSchema,
  auditPageSchema,
  conversationListSchema,
  leaveRequestSchema,
  messageSchema,
  notificationPageSchema,
  parseServerEvent,
  profileSchema,
  taskDetailSchema,
  toNotificationPage,
  userListSchema,
} from './schemas'

describe('validasi skema respons', () => {
  it('menerima profil yang valid', () => {
    const result = profileSchema.safeParse({ id: ids.self, name: 'Sari', email: 'sari@kantor.test', role: 'head', division_id: ids.division })
    expect(result.success).toBe(true)
  })

  it('menolak peran yang tidak dikenal', () => {
    const result = profileSchema.safeParse({ id: ids.self, name: 'Sari', email: 'sari@kantor.test', role: 'root', division_id: null })
    expect(result.success).toBe(false)
  })

  it('menolak id yang bukan UUID', () => {
    const result = profileSchema.safeParse({ id: '42', name: 'Sari', email: 'sari@kantor.test', role: 'staff', division_id: null })
    expect(result.success).toBe(false)
  })

  it('direktori non-admin tidak wajib memuat email', () => {
    const result = userListSchema.safeParse({
      items: [{ id: ids.other, name: 'Budi', role: 'staff', division_id: ids.division, is_active: true }],
    })
    expect(result.success).toBe(true)
  })

  it('mengubah body null dan files null pada pesan menjadi nilai kosong', () => {
    const parsed = messageSchema.parse({
      id: 1024,
      conversation_id: ids.conversation,
      sender_id: ids.other,
      body: null,
      reply_to: null,
      client_msg_id: ids.file,
      files: null,
      revoked_files: 0,
      created_at: '2026-12-14T04:56:00.123456Z',
    })
    expect(parsed.body).toBe('')
    expect(parsed.files).toEqual([])
  })

  it('file di pesan wajib memuat revoked_at berisi waktu atau null', () => {
    const parse = (revokedAt: string | null) =>
      messageSchema.parse(makeMessage(1, { files: [makeMessageFile({ revoked_at: revokedAt })] })).files[0]?.revoked_at
    expect(parse(null)).toBeNull()
    expect(parse('2026-12-15T02:00:00Z')).toBe('2026-12-15T02:00:00Z')
    const withoutField = { id: ids.file, original_name: 'a.pdf', size_bytes: 10 }
    expect(messageSchema.safeParse({ ...makeMessage(1), files: [withoutField] }).success).toBe(false)
  })

  it('pesan wajib memuat revoked_files berupa bilangan bulat tidak negatif', () => {
    expect(messageSchema.parse(makeMessage(1, { revoked_files: 2 })).revoked_files).toBe(2)
    expect(messageSchema.safeParse({ ...makeMessage(1), revoked_files: undefined }).success).toBe(false)
    expect(messageSchema.safeParse(makeMessage(1, { revoked_files: -1 })).success).toBe(false)
  })

  it('menolak pesan dengan waktu bukan RFC 3339', () => {
    const result = messageSchema.safeParse({
      id: 1,
      conversation_id: ids.conversation,
      sender_id: ids.other,
      body: 'x',
      reply_to: null,
      client_msg_id: ids.file,
      files: [],
      revoked_files: 0,
      created_at: '14/12/2026',
    })
    expect(result.success).toBe(false)
  })

  it('membaca daftar percakapan dengan jumlah belum dibaca', () => {
    const result = conversationListSchema.parse({
      items: [
        {
          id: ids.conversation,
          type: 'division',
          name: 'Keuangan',
          division_id: ids.division,
          is_default: true,
          member_ids: [ids.self, ids.other],
          last_read_message_id: null,
          last_message_id: 12,
          unread_count: 3,
          created_at: '2026-12-14T04:56:00Z',
        },
      ],
    })
    expect(result.items[0]?.unread_count).toBe(3)
  })

  it('membaca halaman audit log dengan next_before', () => {
    const page = auditPageSchema.parse({
      items: [
        {
          id: 9,
          actor_id: null,
          action: 'auth.login_failed',
          target_type: 'email',
          target_id: 'x@kantor.test',
          detail: { ip: '127.0.0.1' },
          created_at: '2026-12-14T04:56:00Z',
        },
      ],
      next_before: null,
    })
    expect(page.next_before).toBeNull()
    expect(page.items).toHaveLength(1)
  })

  it('membaca detail tugas beserta komentar, riwayat, dan lampiran', () => {
    const detail = taskDetailSchema.parse({
      id: ids.task,
      division_id: ids.division,
      created_by: ids.self,
      title: 'Rekap',
      description: null,
      priority: 'high',
      due_at: null,
      created_at: '2026-12-14T04:56:00Z',
      assignees: [{ user_id: ids.other, status: 'review', updated_at: '2026-12-14T04:56:00Z' }],
      comments: [],
      history: [
        {
          id: 1,
          assignee_id: ids.other,
          actor_id: ids.self,
          from_status: null,
          to_status: 'assigned',
          note: null,
          created_at: '2026-12-14T04:56:00Z',
        },
      ],
      files: [{ id: ids.file, original_name: 'a.pdf', size_bytes: 10 }],
    })
    expect(detail.assignees[0]?.status).toBe('review')
    expect(detail.files).toHaveLength(1)
  })

  it('membuang notifikasi berjenis tidak dikenal atau payload rusak', () => {
    const raw = notificationPageSchema.parse({
      items: [
        { id: ids.file, type: 'task.assigned', payload: { task_id: ids.task }, read_at: null, created_at: '2026-12-14T04:56:00Z' },
        { id: ids.task, type: 'unknown', payload: {}, read_at: null, created_at: '2026-12-14T04:56:00Z' },
        { id: ids.conversation, type: 'mention', payload: { conversation_id: 'x' }, read_at: null, created_at: '2026-12-14T04:56:00Z' },
      ],
      next_before: ids.file,
    })
    const page = toNotificationPage(raw)
    expect(page.items).toHaveLength(1)
    expect(page.items[0]?.type).toBe('task.assigned')
    expect(page.next_before).toBe(ids.file)
  })
})

describe('notifikasi file.received', () => {
  const parse = (payload: unknown) =>
    toNotificationPage(
      notificationPageSchema.parse({
        items: [{ id: ids.task, type: 'file.received', payload, read_at: null, created_at: '2026-12-14T04:56:00Z' }],
        next_before: null,
      }),
    ).items.map((item) => item.payload)

  it('membaca payload aktif dan payload yang sudah dicabut', () => {
    const active = { file_id: ids.file, sender_id: ids.other, original_name: 'laporan.pdf' }
    expect(parse(active)).toEqual([active])
    expect(parse({ sender_id: ids.other, revoked: true })).toEqual([{ sender_id: ids.other, revoked: true }])
  })

  it('membuang payload tanpa file yang tidak ditandai dicabut', () => {
    expect(parse({ sender_id: ids.other })).toEqual([])
    expect(parse({ sender_id: ids.other, revoked: false })).toEqual([])
  })
})

describe('penyetuju yang dialihkan', () => {
  it('approver_division_id wajib ada pada pengajuan dan cuti', () => {
    for (const field of [approvalSchema.shape.approver_division_id, leaveRequestSchema.shape.approver_division_id]) {
      expect(field.safeParse(null).success).toBe(true)
      expect(field.safeParse(ids.division).success).toBe(true)
      expect(field.safeParse(undefined).success).toBe(false)
    }
  })

  it('notifikasi approval.updated hanya memuat keputusan atau pembatalan', () => {
    const parse = (status: string) =>
      toNotificationPage(
        notificationPageSchema.parse({
          items: [
            {
              id: ids.task,
              type: 'approval.updated',
              payload: { approval_id: ids.file, requester_id: ids.self, actor_id: ids.other, status },
              read_at: null,
              created_at: '2026-12-14T04:56:00Z',
            },
          ],
          next_before: null,
        }),
      ).items
    expect(parse('approved')).toHaveLength(1)
    expect(parse('cancelled')).toHaveLength(1)
    expect(parse('pending')).toEqual([])
  })
})

describe('parseServerEvent', () => {
  it('membaca event file.revoked', () => {
    expect(parseServerEvent({ type: 'file.revoked', data: { file_id: ids.file } })).toEqual({
      type: 'file.revoked',
      data: { file_id: ids.file },
    })
    expect(parseServerEvent({ type: 'file.revoked', data: { sender_id: ids.other, revoked: true } })).toBeNull()
  })

  it('event file.received tetap wajib memuat nama file', () => {
    expect(parseServerEvent({ type: 'file.received', data: { sender_id: ids.other, revoked: true } })).toBeNull()
  })

  it('membaca event presence', () => {
    expect(parseServerEvent({ type: 'presence', data: { user_id: ids.other, online: true } })).toEqual({
      type: 'presence',
      data: { user_id: ids.other, online: true },
    })
  })

  it('membaca event task.updated', () => {
    const event = parseServerEvent({ type: 'task.updated', data: { task_id: ids.task, user_id: ids.other, status: 'review' } })
    expect(event?.type).toBe('task.updated')
  })

  it('membaca event conversation.updated', () => {
    expect(parseServerEvent({ type: 'conversation.updated', data: { conversation_id: ids.conversation } })).toEqual({
      type: 'conversation.updated',
      data: { conversation_id: ids.conversation },
    })
  })

  it('mengabaikan event yang tidak dikenal', () => {
    expect(parseServerEvent({ type: 'reaction.added', data: {} })).toBeNull()
  })

  it('mengabaikan event dengan data rusak', () => {
    expect(parseServerEvent({ type: 'typing', data: { conversation_id: 5 } })).toBeNull()
    expect(parseServerEvent('bukan objek')).toBeNull()
  })
})

describe('zod configuration', () => {
  it('runs without eval so the production CSP needs no unsafe-eval', () => {
    expect(z.config().jitless).toBe(true)
  })
})
