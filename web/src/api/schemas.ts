import { z } from 'zod'

// The production CSP has no 'unsafe-eval'; without this Zod probes `new Function` and triggers a CSP report.
z.config({ jitless: true })

const id = z.uuid()
const timestamp = z.iso.datetime({ offset: true })
const messageId = z.number().int().positive()

function list<T extends z.ZodType>(item: T) {
  return z
    .array(item)
    .nullable()
    .transform((items) => items ?? [])
}

export const roleSchema = z.enum(['admin', 'hr', 'head', 'staff'])
export type Role = z.infer<typeof roleSchema>

export const errorBodySchema = z.object({
  error: z.object({ code: z.string(), message: z.string() }),
})

export const profileSchema = z.object({
  id,
  name: z.string(),
  email: z.string(),
  role: roleSchema,
  division_id: id.nullable(),
  avatar_id: id.nullable().optional(),
})
export type Profile = z.infer<typeof profileSchema>

export const divisionSchema = z.object({ id, name: z.string() })
export type Division = z.infer<typeof divisionSchema>
export const divisionListSchema = z.object({ items: list(divisionSchema) })

export const userSchema = z.object({
  id,
  name: z.string(),
  role: roleSchema,
  division_id: id.nullable(),
  is_active: z.boolean(),
  avatar_id: id.nullable().optional(),
  email: z.string().optional(),
  created_at: timestamp.optional(),
})
export type User = z.infer<typeof userSchema>
export const userListSchema = z.object({ items: list(userSchema) })

export const auditEntrySchema = z.object({
  id: messageId,
  actor_id: id.nullable(),
  action: z.string(),
  target_type: z.string(),
  target_id: z.string(),
  detail: z.unknown(),
  created_at: timestamp,
})
export type AuditEntry = z.infer<typeof auditEntrySchema>
export const auditPageSchema = z.object({
  items: list(auditEntrySchema),
  next_before: messageId.nullable(),
})
export type AuditPage = z.infer<typeof auditPageSchema>

export const conversationTypeSchema = z.enum(['dm', 'division', 'cross'])
export type ConversationType = z.infer<typeof conversationTypeSchema>

export const conversationSchema = z.object({
  id,
  type: conversationTypeSchema,
  name: z.string().nullable(),
  division_id: id.nullable(),
  is_default: z.boolean(),
  member_ids: list(id),
  last_read_message_id: messageId.nullable(),
  last_message_id: z.number().int().nonnegative().nullable(),
  unread_count: z.number().int().nonnegative(),
  created_at: timestamp,
})
export type Conversation = z.infer<typeof conversationSchema>
export const conversationListSchema = z.object({ items: list(conversationSchema) })

export const fileRefSchema = z.object({
  id,
  original_name: z.string(),
  size_bytes: z.number().int().nonnegative(),
})
export type FileRef = z.infer<typeof fileRefSchema>

export const messageFileSchema = fileRefSchema.extend({ revoked_at: timestamp.nullable() })
export type MessageFile = z.infer<typeof messageFileSchema>

export const messageSchema = z.object({
  id: messageId,
  conversation_id: id,
  sender_id: id,
  body: z
    .string()
    .nullable()
    .transform((body) => body ?? ''),
  reply_to: messageId.nullable(),
  client_msg_id: id,
  files: list(messageFileSchema),
  revoked_files: z.number().int().nonnegative(),
  created_at: timestamp,
})
export type Message = z.infer<typeof messageSchema>

export const messagePageSchema = z.object({
  items: list(messageSchema),
  next_before: messageId.nullable().optional(),
})
export type MessagePage = z.infer<typeof messagePageSchema>

export const fileRecipientSchema = z.object({
  user_id: id,
  revoked_at: timestamp.nullable(),
})

export const fileDownloadSchema = z.object({
  user_id: id,
  downloaded_at: timestamp,
})
export type FileDownload = z.infer<typeof fileDownloadSchema>

export const fileInfoSchema = z.object({
  id,
  owner_id: id,
  original_name: z.string(),
  size_bytes: z.number().int().nonnegative(),
  mime_type: z.string(),
  created_at: timestamp,
  revoked_at: timestamp.nullable(),
  recipients: list(fileRecipientSchema).optional(),
  downloads: list(fileDownloadSchema).optional(),
})
export type FileInfo = z.infer<typeof fileInfoSchema>

export const uploadResultSchema = z.object({
  file: fileInfoSchema,
  message_ids: list(messageId).optional(),
})
export type UploadResult = z.infer<typeof uploadResultSchema>

export const taskStatusSchema = z.enum(['assigned', 'in_progress', 'review', 'done', 'cancelled'])
export type TaskStatus = z.infer<typeof taskStatusSchema>

export const taskPrioritySchema = z.enum(['low', 'normal', 'high'])
export type TaskPriority = z.infer<typeof taskPrioritySchema>

export const taskAssigneeSchema = z.object({
  user_id: id,
  name: z.string().optional(),
  status: taskStatusSchema,
  overdue: z.boolean().optional(),
  updated_at: timestamp,
})
export type TaskAssignee = z.infer<typeof taskAssigneeSchema>

export const taskSchema = z.object({
  id,
  division_id: id,
  created_by: id,
  title: z.string(),
  description: z.string().nullable(),
  priority: taskPrioritySchema,
  due_at: timestamp.nullable(),
  created_at: timestamp,
  assignees: list(taskAssigneeSchema),
})
export type Task = z.infer<typeof taskSchema>
export const taskListSchema = z.object({ items: list(taskSchema) })

export const taskCommentSchema = z.object({
  id,
  user_id: id,
  user_name: z.string().optional(),
  body: z.string(),
  created_at: timestamp,
})
export type TaskComment = z.infer<typeof taskCommentSchema>

export const taskHistorySchema = z.object({
  id: messageId,
  assignee_id: id,
  actor_id: id,
  actor_name: z.string().optional(),
  from_status: taskStatusSchema.nullable(),
  to_status: taskStatusSchema,
  note: z.string().nullable(),
  created_at: timestamp,
})
export type TaskHistoryEntry = z.infer<typeof taskHistorySchema>

export const taskDetailSchema = taskSchema.extend({
  comments: list(taskCommentSchema),
  history: list(taskHistorySchema),
  files: list(fileRefSchema),
})
export type TaskDetail = z.infer<typeof taskDetailSchema>

export const approvalStatusSchema = z.enum(['pending', 'approved', 'rejected', 'cancelled'])
export type ApprovalStatus = z.infer<typeof approvalStatusSchema>
export type ApprovalDecision = Extract<ApprovalStatus, 'approved' | 'rejected'>
export type ApprovalScope = 'mine' | 'inbox' | 'decided'

export const approvalSchema = z.object({
  id,
  requester_id: id,
  approver_id: id.nullable(),
  approver_division_id: id.nullable(),
  subject_type: z.string(),
  subject_id: id.nullable(),
  title: z.string(),
  description: z.string().nullable(),
  status: approvalStatusSchema,
  decided_by: id.nullable(),
  decided_at: timestamp.nullable(),
  created_at: timestamp,
})
export type Approval = z.infer<typeof approvalSchema>

export const approvalPageSchema = z.object({ items: list(approvalSchema), next_before: id.nullable() })
export type ApprovalPage = z.infer<typeof approvalPageSchema>

export const approvalDetailSchema = approvalSchema.extend({
  history: list(
    z.object({
      id: messageId,
      actor_id: id,
      actor_name: z.string(),
      from_status: approvalStatusSchema.nullable(),
      to_status: approvalStatusSchema,
      note: z.string().nullable(),
      created_at: timestamp,
    }),
  ),
})

export type ApprovalDetail = z.infer<typeof approvalDetailSchema>

export const mentionPayloadSchema = z.object({
  conversation_id: id,
  message_id: messageId,
  sender_id: id,
})

export const fileReceivedPayloadSchema = z.object({
  file_id: id,
  sender_id: id,
  original_name: z.string(),
})

export const fileNotificationPayloadSchema = z.union([
  fileReceivedPayloadSchema,
  z.object({ sender_id: id, revoked: z.literal(true) }),
])

export const fileRevokedEventSchema = z.object({ file_id: id })

export const taskAssignedPayloadSchema = z.object({ task_id: id })

export const taskUpdatedPayloadSchema = z.object({
  task_id: id,
  user_id: id,
  status: taskStatusSchema,
})

export const approvalRequestedPayloadSchema = z.object({ approval_id: id, requester_id: id })

export const approvalUpdatedPayloadSchema = z.object({
  approval_id: id,
  requester_id: id,
  actor_id: id,
  status: approvalStatusSchema,
})

export const approvalNotificationPayloadSchema = approvalUpdatedPayloadSchema.extend({
  status: approvalStatusSchema.exclude(['pending']),
})

export const rawNotificationSchema = z.object({
  id,
  type: z.string(),
  payload: z.unknown(),
  read_at: timestamp.nullable(),
  created_at: timestamp,
})

export const notificationPageSchema = z.object({
  items: list(rawNotificationSchema),
  next_before: z.union([z.string(), z.number()]).nullable(),
})

export type NotificationContent =
  | { type: 'mention'; payload: z.infer<typeof mentionPayloadSchema> }
  | { type: 'file.received'; payload: z.infer<typeof fileNotificationPayloadSchema> }
  | { type: 'task.assigned'; payload: z.infer<typeof taskAssignedPayloadSchema> }
  | { type: 'task.updated'; payload: z.infer<typeof taskUpdatedPayloadSchema> }
  | { type: 'approval.requested'; payload: z.infer<typeof approvalRequestedPayloadSchema> }
  | { type: 'approval.updated'; payload: z.infer<typeof approvalNotificationPayloadSchema> }

export type AppNotification = NotificationContent & {
  id: string
  read_at: string | null
  created_at: string
}

export interface NotificationPage {
  items: AppNotification[]
  next_before: string | null
}

function parseNotificationContent(type: string, payload: unknown): NotificationContent | null {
  switch (type) {
    case 'mention': {
      const parsed = mentionPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    case 'file.received': {
      const parsed = fileNotificationPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    case 'task.assigned': {
      const parsed = taskAssignedPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    case 'task.updated': {
      const parsed = taskUpdatedPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    case 'approval.requested': {
      const parsed = approvalRequestedPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    case 'approval.updated': {
      const parsed = approvalNotificationPayloadSchema.safeParse(payload)
      return parsed.success ? { type, payload: parsed.data } : null
    }
    default:
      return null
  }
}

export function toNotificationPage(raw: z.infer<typeof notificationPageSchema>): NotificationPage {
  const items: AppNotification[] = []
  for (const row of raw.items) {
    const content = parseNotificationContent(row.type, row.payload)
    if (content) {
      items.push({ ...content, id: row.id, read_at: row.read_at, created_at: row.created_at })
    }
  }
  return {
    items,
    next_before: raw.next_before === null ? null : String(raw.next_before),
  }
}

export const messageReadEventSchema = z.object({
  conversation_id: id,
  user_id: id,
  last_read_message_id: messageId.nullable(),
})

export const typingEventSchema = z.object({ conversation_id: id, user_id: id })

export const presenceEventSchema = z.object({ user_id: id, online: z.boolean() })

export const conversationUpdatedEventSchema = z.object({ conversation_id: id })

export type ServerEvent =
  | { type: 'message.new'; data: Message }
  | { type: 'message.read'; data: z.infer<typeof messageReadEventSchema> }
  | { type: 'typing'; data: z.infer<typeof typingEventSchema> }
  | { type: 'presence'; data: z.infer<typeof presenceEventSchema> }
  | { type: 'conversation.updated'; data: z.infer<typeof conversationUpdatedEventSchema> }
  | { type: 'file.received'; data: z.infer<typeof fileReceivedPayloadSchema> }
  | { type: 'file.revoked'; data: z.infer<typeof fileRevokedEventSchema> }
  | { type: 'task.assigned'; data: z.infer<typeof taskAssignedPayloadSchema> }
  | { type: 'task.updated'; data: z.infer<typeof taskUpdatedPayloadSchema> }
  | { type: 'approval.requested'; data: z.infer<typeof approvalRequestedPayloadSchema> }
  | { type: 'approval.updated'; data: z.infer<typeof approvalUpdatedPayloadSchema> }

const envelopeSchema = z.object({ type: z.string(), data: z.unknown() })

export function parseServerEvent(raw: unknown): ServerEvent | null {
  const envelope = envelopeSchema.safeParse(raw)
  if (!envelope.success) {
    return null
  }
  const { type, data } = envelope.data
  switch (type) {
    case 'message.new': {
      const parsed = messageSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'message.read': {
      const parsed = messageReadEventSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'typing': {
      const parsed = typingEventSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'presence': {
      const parsed = presenceEventSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'conversation.updated': {
      const parsed = conversationUpdatedEventSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'file.received': {
      const parsed = fileReceivedPayloadSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'file.revoked': {
      const parsed = fileRevokedEventSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'task.assigned': {
      const parsed = taskAssignedPayloadSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'task.updated': {
      const parsed = taskUpdatedPayloadSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'approval.requested': {
      const parsed = approvalRequestedPayloadSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    case 'approval.updated': {
      const parsed = approvalUpdatedPayloadSchema.safeParse(data)
      return parsed.success ? { type, data: parsed.data } : null
    }
    default:
      return null
  }
}

export function parseJson(text: string): unknown {
  if (text.trim() === '') {
    return null
  }
  try {
    const value: unknown = JSON.parse(text)
    return value
  } catch {
    return null
  }
}

export * from './hrisSchemas'
