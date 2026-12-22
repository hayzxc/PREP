import type { Message, MessageFile, UploadResult } from '@/api/schemas'

export const ids = {
  self: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
  other: '9b2f4c1e-3d5a-4e6b-8c7d-1a2b3c4d5e6f',
  third: '1f0e2d3c-4b5a-4968-8776-655443322110',
  conversation: '3fa85f64-5717-4562-b3fc-2c963f66afa6',
  otherConversation: '6ba7b810-9dad-41d1-80b4-00c04fd430c8',
  division: 'a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d',
  otherDivision: 'b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c5d6e',
  task: 'c3d4e5f6-a7b8-4c9d-8e1f-2a3b4c5d6e7f',
  file: 'd4e5f6a7-b8c9-4d0e-9f2a-3b4c5d6e7f80',
}

export function makeMessageFile(overrides: Partial<MessageFile> = {}): MessageFile {
  return { id: ids.file, original_name: 'laporan.pdf', size_bytes: 2048, revoked_at: null, ...overrides }
}

export function makeUploadResult(): UploadResult {
  return {
    file: {
      id: ids.file,
      owner_id: ids.self,
      original_name: 'laporan.pdf',
      size_bytes: 3,
      mime_type: 'application/pdf',
      created_at: '2026-12-14T04:00:00Z',
      revoked_at: null,
    },
    message_ids: [1, 2],
  }
}

export function makeMessage(id: number, overrides: Partial<Message> = {}): Message {
  return {
    id,
    conversation_id: ids.conversation,
    sender_id: ids.other,
    body: `pesan ${String(id)}`,
    reply_to: null,
    client_msg_id: crypto.randomUUID(),
    files: [],
    revoked_files: 0,
    created_at: '2026-12-14T04:56:00Z',
    ...overrides,
  }
}
