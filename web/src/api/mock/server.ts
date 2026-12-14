import type { ApiRequest, ApiResponse, Transport } from '../client'
import {
  profileSchema,
  taskPrioritySchema,
  taskStatusSchema,
  userListSchema,
  type Conversation,
  type FileDownload,
  type FileInfo,
  type FileRef,
  type Message,
  type Profile,
  type Task,
  type TaskComment,
  type TaskHistoryEntry,
  type User,
} from '../schemas'
import { availableActions, isHeadOfTask } from '@/features/tasks/transitions'
import type { SocketLike } from '@/realtime/connection'

interface MockConversation {
  id: string
  type: Conversation['type']
  name: string | null
  division_id: string | null
  is_default: boolean
  members: Map<string, number | null>
  created_at: string
}

interface MockFile {
  info: FileInfo
  content: Blob
  recipients: Map<string, string | null>
  downloads: FileDownload[]
}

interface MockTask {
  task: Task
  comments: TaskComment[]
  history: TaskHistoryEntry[]
  files: string[]
}

interface MockNotification {
  id: string
  type: string
  payload: unknown
  read_at: string | null
  created_at: string
}

interface MockState {
  me: Profile
  users: User[]
  conversations: Map<string, MockConversation>
  messages: Message[]
  nextMessageId: number
  nextHistoryId: number
  files: Map<string, MockFile>
  tasks: Map<string, MockTask>
  notifications: MockNotification[]
}

const MAX_UPLOAD_BYTES = 100 * 1024 * 1024
const MAX_BODY = 4000

let state: MockState | null = null
let seeding: Promise<MockState | ApiResponse> | null = null
const sockets = new Set<MockSocket>()

function now(): string {
  return new Date().toISOString()
}

function minutesAgo(minutes: number): string {
  return new Date(Date.now() - minutes * 60000).toISOString()
}

function ok(body: unknown, status = 200): ApiResponse {
  return { status, body }
}

function fail(status: number, code: string, message: string): ApiResponse {
  return { status, body: { error: { code, message } } }
}

const notFound = () => fail(404, 'not_found', 'Data tidak ditemukan.')
const forbidden = () => fail(403, 'forbidden', 'Anda tidak punya izin untuk aksi ini.')
const invalid = (message: string) => fail(400, 'validation_error', message)

function emit(type: string, data: unknown): void {
  const payload = JSON.stringify({ type, data })
  for (const socket of sockets) {
    socket.deliver(payload)
  }
}

function nameOf(s: MockState, userId: string): string {
  return s.users.find((user) => user.id === userId)?.name ?? 'Pengguna'
}

function dmKey(a: string, b: string): string {
  return [a, b].sort().join(':')
}

function findDm(s: MockState, a: string, b: string): MockConversation | undefined {
  const key = dmKey(a, b)
  for (const conv of s.conversations.values()) {
    if (conv.type === 'dm' && dmKey(...twoMembers(conv)) === key) {
      return conv
    }
  }
  return undefined
}

function twoMembers(conv: MockConversation): [string, string] {
  const ids = [...conv.members.keys()]
  return [ids[0] ?? '', ids[1] ?? ids[0] ?? '']
}

function ensureDm(s: MockState, a: string, b: string): MockConversation {
  const existing = findDm(s, a, b)
  if (existing) {
    return existing
  }
  const conv: MockConversation = {
    id: crypto.randomUUID(),
    type: 'dm',
    name: null,
    division_id: null,
    is_default: false,
    members: new Map([
      [a, null],
      [b, null],
    ]),
    created_at: now(),
  }
  s.conversations.set(conv.id, conv)
  return conv
}

function postMessage(
  s: MockState,
  conv: MockConversation,
  senderId: string,
  body: string,
  replyTo: number | null,
  clientMsgId: string,
  files: FileRef[],
): { message: Message; created: boolean } {
  const existing = s.messages.find(
    (m) => m.sender_id === senderId && m.conversation_id === conv.id && m.client_msg_id === clientMsgId,
  )
  if (existing) {
    return { message: existing, created: false }
  }
  const message: Message = {
    id: s.nextMessageId,
    conversation_id: conv.id,
    sender_id: senderId,
    body,
    reply_to: replyTo,
    client_msg_id: clientMsgId,
    files,
    created_at: now(),
  }
  s.nextMessageId += 1
  s.messages.push(message)
  return { message, created: true }
}

function conversationView(s: MockState, conv: MockConversation): Conversation {
  const lastRead = conv.members.get(s.me.id) ?? null
  const inConv = s.messages.filter((m) => m.conversation_id === conv.id)
  const last = inConv.at(-1)
  return {
    id: conv.id,
    type: conv.type,
    name: conv.name,
    division_id: conv.division_id,
    is_default: conv.is_default,
    member_ids: [...conv.members.keys()],
    last_read_message_id: lastRead,
    last_message_id: last ? last.id : null,
    unread_count: inConv.filter((m) => m.sender_id !== s.me.id && m.id > (lastRead ?? 0)).length,
    created_at: conv.created_at,
  }
}

function addNotification(s: MockState, type: string, payload: unknown): void {
  s.notifications.unshift({ id: crypto.randomUUID(), type, payload, read_at: null, created_at: now() })
}

async function seed(real: Transport): Promise<MockState | ApiResponse> {
  const meRes = await real({ method: 'GET', path: '/me' })
  if (meRes.status !== 200) {
    return meRes
  }
  const usersRes = await real({ method: 'GET', path: '/users' })
  if (usersRes.status !== 200) {
    return usersRes
  }
  const me = profileSchema.safeParse(meRes.body)
  const users = userListSchema.safeParse(usersRes.body)
  if (!me.success || !users.success) {
    return fail(500, 'internal_error', 'Mock tidak bisa membaca /me atau /users.')
  }
  const s: MockState = {
    me: me.data,
    users: users.data.items,
    conversations: new Map(),
    messages: [],
    nextMessageId: 1000,
    nextHistoryId: 1,
    files: new Map(),
    tasks: new Map(),
    notifications: [],
  }
  const self = s.me
  const others = s.users.filter((user) => user.id !== self.id && user.is_active)

  if (self.division_id !== null) {
    const divisionId = self.division_id
    const members = s.users.filter((user) => user.division_id === divisionId && user.is_active)
    const channel: MockConversation = {
      id: crypto.randomUUID(),
      type: 'division',
      name: 'Channel divisi',
      division_id: divisionId,
      is_default: true,
      members: new Map(members.map((user) => [user.id, null])),
      created_at: minutesAgo(600),
    }
    s.conversations.set(channel.id, channel)
    const speaker = members.find((user) => user.id !== self.id)
    if (speaker) {
      postMessage(s, channel, speaker.id, 'Selamat pagi semua. Rapat mingguan jam 10.', null, crypto.randomUUID(), [])
      postMessage(s, channel, speaker.id, `Mohon <@${self.id}> siapkan ringkasan.`, null, crypto.randomUUID(), [])
    }
  }

  const cross: MockConversation = {
    id: crypto.randomUUID(),
    type: 'cross',
    name: 'Koordinasi antar divisi',
    division_id: null,
    is_default: false,
    members: new Map([self.id, ...others.slice(0, 4).map((user) => user.id)].map((id) => [id, null])),
    created_at: minutesAgo(500),
  }
  s.conversations.set(cross.id, cross)

  const partner = others[0]
  if (partner) {
    const dm = ensureDm(s, self.id, partner.id)
    const first = postMessage(s, dm, partner.id, 'Halo, sudah lihat laporan kemarin?', null, crypto.randomUUID(), [])
    postMessage(s, dm, self.id, 'Sudah, nanti saya kirim revisinya.', first.message.id, crypto.randomUUID(), [])
    postMessage(s, dm, partner.id, 'Contoh teks dengan tanda <b>HTML</b> tetap tampil sebagai teks.', null, crypto.randomUUID(), [])
    dm.members.set(self.id, first.message.id)

    const fileId = crypto.randomUUID()
    const content = new Blob(['Isi file contoh dari mock.\n'], { type: 'text/plain' })
    s.files.set(fileId, {
      info: {
        id: fileId,
        owner_id: self.id,
        original_name: 'laporan-mingguan.txt',
        size_bytes: content.size,
        mime_type: 'text/plain',
        created_at: minutesAgo(30),
        revoked_at: null,
      },
      content,
      recipients: new Map([[partner.id, null]]),
      downloads: [{ user_id: partner.id, downloaded_at: minutesAgo(10) }],
    })
    postMessage(s, dm, self.id, 'Ini laporannya.', null, crypto.randomUUID(), [
      { id: fileId, original_name: 'laporan-mingguan.txt', size_bytes: content.size },
    ])
  }

  if (self.division_id !== null) {
    const divisionId = self.division_id
    const staff = s.users.filter((user) => user.role === 'staff' && user.division_id === divisionId && user.is_active)
    const head = s.users.find((user) => user.role === 'head' && user.division_id === divisionId)
    const creator = self.role === 'head' ? self.id : (head?.id ?? self.id)
    const assignees = self.role === 'staff' ? [self.id] : staff.slice(0, 2).map((user) => user.id)
    if (assignees.length > 0) {
      const overdue = createMockTask(s, creator, divisionId, {
        title: 'Rekap inventaris bulanan',
        description: 'Cocokkan daftar barang dengan catatan gudang.',
        priority: 'high',
        due_at: minutesAgo(60 * 24),
        assignee_ids: assignees,
      })
      const later = createMockTask(s, creator, divisionId, {
        title: 'Siapkan materi rapat',
        description: null,
        priority: 'normal',
        due_at: new Date(Date.now() + 3 * 86400000).toISOString(),
        assignee_ids: assignees,
      })
      for (const assignee of later.task.assignees) {
        assignee.status = 'review'
        assignee.updated_at = minutesAgo(5)
        later.history.push({
          id: s.nextHistoryId++,
          assignee_id: assignee.user_id,
          actor_id: assignee.user_id,
          actor_name: nameOf(s, assignee.user_id),
          from_status: 'in_progress',
          to_status: 'review',
          note: null,
          created_at: minutesAgo(5),
        })
      }
      addNotification(s, 'task.assigned', { task_id: overdue.task.id })
    }
  }

  const mention = s.messages.find((m) => m.body.includes(`<@${self.id}>`))
  if (mention) {
    addNotification(s, 'mention', {
      conversation_id: mention.conversation_id,
      message_id: mention.id,
      sender_id: mention.sender_id,
    })
  }
  return s
}

interface NewTask {
  title: string
  description: string | null
  priority: Task['priority']
  due_at: string | null
  assignee_ids: string[]
}

function createMockTask(s: MockState, creatorId: string, divisionId: string, input: NewTask): MockTask {
  const createdAt = now()
  const entry: MockTask = {
    task: {
      id: crypto.randomUUID(),
      division_id: divisionId,
      created_by: creatorId,
      title: input.title,
      description: input.description,
      priority: input.priority,
      due_at: input.due_at,
      created_at: createdAt,
      assignees: input.assignee_ids.map((userId) => ({
        user_id: userId,
        name: nameOf(s, userId),
        status: 'assigned',
        updated_at: createdAt,
      })),
    },
    comments: [],
    history: input.assignee_ids.map((userId) => ({
      id: s.nextHistoryId++,
      assignee_id: userId,
      actor_id: creatorId,
      actor_name: nameOf(s, creatorId),
      from_status: null,
      to_status: 'assigned',
      note: null,
      created_at: createdAt,
    })),
    files: [],
  }
  s.tasks.set(entry.task.id, entry)
  return entry
}

async function getState(real: Transport): Promise<MockState | ApiResponse> {
  if (state) {
    return state
  }
  seeding ??= seed(real)
  const result = await seeding
  seeding = null
  if ('me' in result) {
    state = result
  }
  return result
}

export function resetMockState(): void {
  state = null
  seeding = null
}

function readRecord(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return {}
  }
  return Object.fromEntries(Object.entries(value))
}

function readString(record: Record<string, unknown>, key: string): string | undefined {
  const value = record[key]
  return typeof value === 'string' ? value : undefined
}

function readStringArray(record: Record<string, unknown>, key: string): string[] {
  const value = record[key]
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []
}

function canSeeTask(s: MockState, entry: MockTask): boolean {
  if (s.me.role === 'head') {
    return entry.task.division_id === s.me.division_id
  }
  if (s.me.role === 'staff') {
    return entry.task.assignees.some((assignee) => assignee.user_id === s.me.id)
  }
  return false
}

function canSeeFile(s: MockState, file: MockFile): boolean {
  if (file.info.owner_id === s.me.id) {
    return true
  }
  if (file.info.revoked_at !== null) {
    return false
  }
  if (file.recipients.has(s.me.id) && file.recipients.get(s.me.id) === null) {
    return true
  }
  const inChannel = s.messages.some((m) => {
    const conv = s.conversations.get(m.conversation_id)
    return conv !== undefined && conv.type !== 'dm' && conv.members.has(s.me.id) && m.files.some((f) => f.id === file.info.id)
  })
  if (inChannel) {
    return true
  }
  return [...s.tasks.values()].some((entry) => entry.files.includes(file.info.id) && canSeeTask(s, entry))
}

function canManageMembers(s: MockState, conv: MockConversation): boolean {
  if (conv.type === 'dm' || conv.is_default) {
    return false
  }
  if (s.me.role === 'admin') {
    return true
  }
  return s.me.role === 'head' && conv.type === 'division' && conv.division_id === s.me.division_id
}

function scheduleReply(s: MockState, conv: MockConversation): void {
  const partnerId = [...conv.members.keys()].find((id) => id !== s.me.id)
  if (partnerId === undefined) {
    return
  }
  window.setTimeout(() => {
    emit('typing', { conversation_id: conv.id, user_id: partnerId })
  }, 600)
  window.setTimeout(() => {
    const { message } = postMessage(s, conv, partnerId, 'Baik, pesan diterima. (balasan simulasi)', null, crypto.randomUUID(), [])
    emit('message.new', message)
  }, 2200)
}

function handleConversations(s: MockState, req: ApiRequest, parts: string[]): ApiResponse {
  const [, convId, sub, memberId] = parts
  if (convId === undefined) {
    if (req.method === 'GET') {
      const items = [...s.conversations.values()]
        .filter((conv) => conv.members.has(s.me.id))
        .map((conv) => conversationView(s, conv))
        .sort((a, b) => (b.last_message_id ?? 0) - (a.last_message_id ?? 0))
      return ok({ items })
    }
    if (req.method === 'POST') {
      return createConversation(s, readRecord(req.json))
    }
    return fail(405, 'method_not_allowed', 'Metode tidak didukung.')
  }
  const conv = s.conversations.get(convId)
  if (!conv) {
    return notFound()
  }
  if (sub === 'members' && memberId !== undefined) {
    if (!canManageMembers(s, conv)) {
      return conv.members.has(s.me.id) ? forbidden() : notFound()
    }
    if (req.method === 'PUT') {
      const user = s.users.find((item) => item.id === memberId && item.is_active)
      if (!user) {
        return invalid('User tidak ditemukan atau tidak aktif.')
      }
      if (conv.type === 'division' && user.division_id !== conv.division_id) {
        return invalid('Anggota channel divisi harus dari divisi itu.')
      }
      if (!conv.members.has(memberId)) {
        conv.members.set(memberId, null)
      }
      return ok(null, 204)
    }
    if (req.method === 'DELETE') {
      conv.members.delete(memberId)
      return ok(null, 204)
    }
  }
  if (!conv.members.has(s.me.id)) {
    return notFound()
  }
  if (sub === 'messages' && req.method === 'GET') {
    return listMessages(s, conv, req.query ?? {})
  }
  if (sub === 'messages' && req.method === 'POST') {
    const body = readRecord(req.json)
    const text = readString(body, 'body') ?? ''
    const clientMsgId = readString(body, 'client_msg_id')
    const replyTo = body.reply_to
    if (clientMsgId === undefined) {
      return invalid('client_msg_id wajib diisi.')
    }
    if (text.trim() === '') {
      return invalid('Pesan tidak boleh kosong.')
    }
    if (text.length > MAX_BODY) {
      return invalid('Pesan maksimal 4000 karakter.')
    }
    let replyId: number | null = null
    if (typeof replyTo === 'number') {
      if (!s.messages.some((m) => m.id === replyTo && m.conversation_id === conv.id)) {
        return invalid('Pesan yang dibalas tidak ada di percakapan ini.')
      }
      replyId = replyTo
    }
    const { message, created } = postMessage(s, conv, s.me.id, text, replyId, clientMsgId, [])
    if (created) {
      emit('message.new', message)
      if (conv.type === 'dm') {
        scheduleReply(s, conv)
      }
    }
    return ok(message, created ? 201 : 200)
  }
  if (sub === 'read' && req.method === 'POST') {
    const value = readRecord(req.json).last_read_message_id
    if (typeof value !== 'number') {
      return invalid('last_read_message_id wajib diisi.')
    }
    const current = conv.members.get(s.me.id) ?? 0
    const next = Math.max(current, value)
    conv.members.set(s.me.id, next)
    const data = { conversation_id: conv.id, user_id: s.me.id, last_read_message_id: next }
    emit('message.read', data)
    return ok(data)
  }
  return notFound()
}

function createConversation(s: MockState, body: Record<string, unknown>): ApiResponse {
  const type = readString(body, 'type')
  if (type === 'dm') {
    const userId = readString(body, 'user_id')
    const other = s.users.find((user) => user.id === userId && user.is_active)
    if (!other || other.id === s.me.id) {
      return invalid('Pilih user aktif lain.')
    }
    const existing = findDm(s, s.me.id, other.id)
    const conv = existing ?? ensureDm(s, s.me.id, other.id)
    return ok(conversationView(s, conv), existing ? 200 : 201)
  }
  if (type !== 'division' && type !== 'cross') {
    return invalid('Tipe percakapan tidak dikenal.')
  }
  const name = readString(body, 'name')?.trim() ?? ''
  if (name === '') {
    return invalid('Nama channel wajib diisi.')
  }
  if (s.me.role === 'staff') {
    return forbidden()
  }
  if (type === 'division' && s.me.division_id === null) {
    return invalid('Channel divisi hanya bisa dibuat untuk divisi tertentu.')
  }
  const memberIds = readStringArray(body, 'member_ids')
  for (const id of memberIds) {
    const user = s.users.find((item) => item.id === id && item.is_active)
    if (!user) {
      return invalid('Anggota harus user aktif.')
    }
    if (type === 'division' && user.division_id !== s.me.division_id) {
      return invalid('Anggota channel divisi harus dari divisi itu.')
    }
  }
  const members = new Set(memberIds)
  if (s.me.role === 'head') {
    members.add(s.me.id)
  }
  const conv: MockConversation = {
    id: crypto.randomUUID(),
    type,
    name,
    division_id: type === 'division' ? s.me.division_id : null,
    is_default: false,
    members: new Map([...members].map((id) => [id, null])),
    created_at: now(),
  }
  s.conversations.set(conv.id, conv)
  return ok(conversationView(s, conv), 201)
}

function listMessages(s: MockState, conv: MockConversation, query: Record<string, string | undefined>): ApiResponse {
  const limit = Math.min(50, Number(query.limit ?? '50') || 50)
  const all = s.messages.filter((m) => m.conversation_id === conv.id)
  if (query.after !== undefined) {
    const after = Number(query.after)
    return ok({ items: all.filter((m) => m.id > after).slice(0, limit), next_before: null })
  }
  const before = query.before === undefined ? Number.POSITIVE_INFINITY : Number(query.before)
  const older = all.filter((m) => m.id < before)
  const page = older.slice(Math.max(0, older.length - limit))
  const first = page[0]
  return ok({ items: [...page].reverse(), next_before: older.length > limit && first ? first.id : null })
}

function fileView(s: MockState, file: MockFile): FileInfo {
  if (file.info.owner_id !== s.me.id) {
    return file.info
  }
  return {
    ...file.info,
    recipients: [...file.recipients.entries()].map(([userId, revokedAt]) => ({ user_id: userId, revoked_at: revokedAt })),
    downloads: [...file.downloads],
  }
}

function handleFiles(s: MockState, req: ApiRequest, parts: string[]): ApiResponse {
  const [, fileId, sub, userId] = parts
  if (fileId === undefined) {
    if (req.method === 'POST' && req.form) {
      return upload(s, req.form)
    }
    return fail(405, 'method_not_allowed', 'Metode tidak didukung.')
  }
  const file = s.files.get(fileId)
  if (!file || !canSeeFile(s, file)) {
    return notFound()
  }
  if (req.method === 'GET' && sub === undefined) {
    return ok(fileView(s, file))
  }
  if (req.method === 'DELETE') {
    if (file.info.owner_id !== s.me.id) {
      return forbidden()
    }
    if (sub === 'recipients' && userId !== undefined) {
      if (!file.recipients.has(userId)) {
        return notFound()
      }
      file.recipients.set(userId, now())
      return ok(null, 204)
    }
    if (sub === undefined) {
      file.info = { ...file.info, revoked_at: now() }
      return ok(null, 204)
    }
  }
  return notFound()
}

function upload(s: MockState, form: FormData): ApiResponse {
  const recipientIds = form.getAll('recipient_ids').filter((value): value is string => typeof value === 'string')
  const conversationId = form.get('conversation_id')
  const taskId = form.get('task_id')
  const body = form.get('body')
  const clientMsgIdValue = form.get('client_msg_id')
  const clientMsgId = typeof clientMsgIdValue === 'string' ? clientMsgIdValue : null
  const file = form.get('file')
  const targets = [recipientIds.length > 0, typeof conversationId === 'string', typeof taskId === 'string']
  if (targets.filter(Boolean).length !== 1) {
    return invalid('Isi tepat satu tujuan: recipient_ids, conversation_id, atau task_id.')
  }
  if (!(file instanceof File)) {
    return invalid('File wajib diisi.')
  }
  if (typeof taskId !== 'string' && clientMsgId === null) {
    return invalid('client_msg_id wajib untuk kiriman ke user atau channel.')
  }
  const lower = file.name.toLowerCase()
  if (file.size > MAX_UPLOAD_BYTES) {
    return fail(413, 'file_too_large', 'Ukuran file melebihi batas.')
  }
  if (lower.includes('eicar') || lower.endsWith('.exe')) {
    return fail(422, 'file_rejected', 'File ditolak.')
  }
  if (lower.includes('scanner-down')) {
    return fail(503, 'scanner_unavailable', 'Pemindai virus tidak bisa dihubungi. Coba lagi nanti.')
  }
  const info: FileInfo = {
    id: crypto.randomUUID(),
    owner_id: s.me.id,
    original_name: file.name,
    size_bytes: file.size,
    mime_type: file.type || 'application/octet-stream',
    created_at: now(),
    revoked_at: null,
  }
  const ref: FileRef = { id: info.id, original_name: info.original_name, size_bytes: info.size_bytes }
  const text = typeof body === 'string' ? body : ''
  const messageIds: number[] = []
  const entry: MockFile = { info, content: file, recipients: new Map(), downloads: [] }

  if (recipientIds.length > 0) {
    for (const id of recipientIds) {
      if (id === s.me.id || !s.users.some((user) => user.id === id && user.is_active)) {
        return invalid('Penerima harus user aktif selain Anda.')
      }
    }
    s.files.set(info.id, entry)
    for (const id of recipientIds) {
      entry.recipients.set(id, null)
      const conv = ensureDm(s, s.me.id, id)
      const { message } = postMessage(s, conv, s.me.id, text, null, clientMsgId ?? crypto.randomUUID(), [ref])
      messageIds.push(message.id)
      emit('message.new', message)
    }
  } else if (typeof conversationId === 'string') {
    const conv = s.conversations.get(conversationId)
    if (!conv?.members.has(s.me.id)) {
      return notFound()
    }
    if (conv.type === 'dm') {
      return invalid('conversation_id harus channel. Untuk DM, pakai recipient_ids.')
    }
    s.files.set(info.id, entry)
    const { message } = postMessage(s, conv, s.me.id, text, null, clientMsgId ?? crypto.randomUUID(), [ref])
    messageIds.push(message.id)
    emit('message.new', message)
  } else if (typeof taskId === 'string') {
    const task = s.tasks.get(taskId)
    if (!task || !canSeeTask(s, task)) {
      return notFound()
    }
    if (text !== '') {
      return invalid('Teks pendamping hanya untuk kiriman ke user atau channel.')
    }
    s.files.set(info.id, entry)
    task.files.push(info.id)
  }
  return ok({ file: fileView(s, entry), message_ids: messageIds }, 201)
}

function taskView(entry: MockTask): Task {
  return { ...entry.task, assignees: entry.task.assignees.map((assignee) => ({ ...assignee })) }
}

function handleTasks(s: MockState, req: ApiRequest, parts: string[]): ApiResponse {
  const [, taskId, sub, userId] = parts
  if (taskId === undefined) {
    if (req.method === 'GET') {
      const scope = req.query?.scope
      if (scope !== 'mine' && scope !== 'division') {
        return invalid('Parameter scope harus mine atau division.')
      }
      if (s.me.role === 'admin' || (scope === 'division' && s.me.role !== 'head')) {
        return forbidden()
      }
      const items = [...s.tasks.values()]
        .filter((entry) =>
          scope === 'division'
            ? entry.task.division_id === s.me.division_id
            : entry.task.assignees.some((assignee) => assignee.user_id === s.me.id),
        )
        .map(taskView)
      return ok({ items })
    }
    if (req.method === 'POST') {
      return createTask(s, readRecord(req.json))
    }
    return fail(405, 'method_not_allowed', 'Metode tidak didukung.')
  }
  const entry = s.tasks.get(taskId)
  if (!entry || !canSeeTask(s, entry)) {
    return notFound()
  }
  const actor = { id: s.me.id, role: s.me.role, divisionId: s.me.division_id }
  if (sub === undefined && req.method === 'GET') {
    return ok({
      ...taskView(entry),
      comments: entry.comments,
      history: entry.history,
      files: entry.files.flatMap((id) => {
        const file = s.files.get(id)
        return file ? [{ id, original_name: file.info.original_name, size_bytes: file.info.size_bytes }] : []
      }),
    })
  }
  if (sub === undefined && req.method === 'PATCH') {
    if (!isHeadOfTask(actor, entry.task)) {
      return forbidden()
    }
    const body = readRecord(req.json)
    const title = readString(body, 'title')
    if (title !== undefined) {
      if (title.trim() === '') {
        return invalid('Judul wajib diisi.')
      }
      entry.task.title = title.trim()
    }
    if ('description' in body) {
      entry.task.description = readString(body, 'description') ?? null
    }
    const priority = taskPrioritySchema.safeParse(body.priority)
    if (priority.success) {
      entry.task.priority = priority.data
    }
    if ('due_at' in body) {
      entry.task.due_at = readString(body, 'due_at') ?? null
    }
    return ok(taskView(entry))
  }
  if (sub === 'assignees' && userId !== undefined && req.method === 'PATCH') {
    const body = readRecord(req.json)
    const status = taskStatusSchema.safeParse(body.status)
    const note = readString(body, 'note')?.trim()
    const assignee = entry.task.assignees.find((item) => item.user_id === userId)
    if (!assignee) {
      return notFound()
    }
    if (!status.success) {
      return invalid('Status tidak dikenal.')
    }
    const action = availableActions(actor, entry.task, assignee).find((item) => item.to === status.data)
    if (!action) {
      return actor.role === 'staff' || actor.role === 'head'
        ? fail(409, 'invalid_transition', 'Status tidak bisa diubah.')
        : forbidden()
    }
    if (action.needsNote && (note === undefined || note === '')) {
      return invalid('Catatan revisi wajib diisi.')
    }
    const from = assignee.status
    assignee.status = status.data
    assignee.updated_at = now()
    entry.history.push({
      id: s.nextHistoryId++,
      assignee_id: userId,
      actor_id: s.me.id,
      actor_name: s.me.name,
      from_status: from,
      to_status: status.data,
      note: note === undefined || note === '' ? null : note,
      created_at: now(),
    })
    emit('task.updated', { task_id: entry.task.id, user_id: userId, status: status.data })
    return ok({ ...assignee })
  }
  if (sub === 'comments' && req.method === 'POST') {
    const text = readString(readRecord(req.json), 'body')?.trim() ?? ''
    if (text === '') {
      return invalid('Komentar tidak boleh kosong.')
    }
    const comment: TaskComment = {
      id: crypto.randomUUID(),
      user_id: s.me.id,
      user_name: s.me.name,
      body: text,
      created_at: now(),
    }
    entry.comments.push(comment)
    return ok(comment, 201)
  }
  return notFound()
}

function createTask(s: MockState, body: Record<string, unknown>): ApiResponse {
  if (s.me.role !== 'head' || s.me.division_id === null) {
    return forbidden()
  }
  const divisionId = s.me.division_id
  const title = readString(body, 'title')?.trim() ?? ''
  if (title === '') {
    return invalid('Judul wajib diisi.')
  }
  const assigneeIds = readStringArray(body, 'assignee_ids')
  if (assigneeIds.length === 0) {
    return invalid('Pilih minimal satu penerima.')
  }
  for (const id of assigneeIds) {
    const user = s.users.find((item) => item.id === id)
    if (user?.role !== 'staff' || !user.is_active || user.division_id !== divisionId) {
      return invalid('Penerima harus staff aktif di divisi Anda.')
    }
  }
  const priority = taskPrioritySchema.safeParse(body.priority)
  const entry = createMockTask(s, s.me.id, divisionId, {
    title,
    description: readString(body, 'description') ?? null,
    priority: priority.success ? priority.data : 'normal',
    due_at: readString(body, 'due_at') ?? null,
    assignee_ids: assigneeIds,
  })
  return ok(taskView(entry), 201)
}

function handleNotifications(s: MockState, req: ApiRequest, parts: string[]): ApiResponse {
  const pageSize = 20
  if (parts.length === 1 && req.method === 'GET') {
    const before = req.query?.before
    const start = before === undefined ? 0 : s.notifications.findIndex((item) => item.id === before) + 1
    const items = s.notifications.slice(start, start + pageSize)
    const last = items.at(-1)
    const hasMore = start + pageSize < s.notifications.length
    return ok({ items, next_before: hasMore && last ? last.id : null })
  }
  if (parts[1] === 'read' && req.method === 'POST') {
    const ids = new Set(readStringArray(readRecord(req.json), 'ids'))
    for (const item of s.notifications) {
      if (ids.has(item.id) && item.read_at === null) {
        item.read_at = now()
      }
    }
    return ok(null, 204)
  }
  return notFound()
}

export async function handleMockRequest(req: ApiRequest, real: Transport): Promise<ApiResponse> {
  const loaded = await getState(real)
  if (!('me' in loaded)) {
    return loaded
  }
  const parts = req.path.split('/').filter((part) => part !== '')
  await new Promise((resolve) => setTimeout(resolve, 120))
  switch (parts[0]) {
    case 'conversations':
      return handleConversations(loaded, req, parts)
    case 'files':
      return handleFiles(loaded, req, parts)
    case 'tasks':
      return handleTasks(loaded, req, parts)
    case 'notifications':
      return handleNotifications(loaded, req, parts)
    default:
      return notFound()
  }
}

export async function downloadMockFile(fileId: string, real: Transport): Promise<{ blob: Blob; name: string } | ApiResponse> {
  const loaded = await getState(real)
  if (!('me' in loaded)) {
    return loaded
  }
  const file = loaded.files.get(fileId)
  if (!file || !canSeeFile(loaded, file)) {
    return notFound()
  }
  file.downloads.push({ user_id: loaded.me.id, downloaded_at: now() })
  return { blob: file.content, name: file.info.original_name }
}

export class MockSocket implements SocketLike {
  onopen: ((event: Event) => void) | null = null
  onclose: ((event: CloseEvent) => void) | null = null
  onmessage: ((event: MessageEvent) => void) | null = null
  onerror: ((event: Event) => void) | null = null
  readyState = 0

  constructor() {
    sockets.add(this)
    window.setTimeout(() => {
      if (this.readyState !== 0) {
        return
      }
      this.readyState = 1
      this.onopen?.(new Event('open'))
      const loaded = state
      if (loaded) {
        for (const user of loaded.users.slice(0, 3)) {
          if (user.id !== loaded.me.id) {
            this.deliver(JSON.stringify({ type: 'presence', data: { user_id: user.id, online: true } }))
          }
        }
      }
    }, 80)
  }

  deliver(payload: string): void {
    if (this.readyState === 1) {
      this.onmessage?.(new MessageEvent('message', { data: payload }))
    }
  }

  readonly sent: string[] = []

  send(data: string): void {
    this.sent.push(data)
  }

  close(): void {
    if (this.readyState === 3) {
      return
    }
    this.readyState = 3
    sockets.delete(this)
    window.setTimeout(() => {
      this.onclose?.(new CloseEvent('close', { code: 1000 }))
    }, 0)
  }
}
