import { apiJson, apiVoid } from './client'
import { API_BASE } from './config'
import {
  approvalDetailSchema,
  approvalPageSchema,
  approvalSchema,
  auditPageSchema,
  conversationListSchema,
  conversationSchema,
  divisionListSchema,
  divisionSchema,
  fileInfoSchema,
  messagePageSchema,
  messageSchema,
  notificationPageSchema,
  profileSchema,
  taskAssigneeSchema,
  taskCommentSchema,
  taskDetailSchema,
  taskListSchema,
  taskSchema,
  toNotificationPage,
  uploadResultSchema,
  userListSchema,
  userSchema,
  type ApprovalDecision,
  type ApprovalScope,
  type Role,
  type TaskPriority,
  type TaskStatus,
} from './schemas'

export const MESSAGE_PAGE_SIZE = 50

export function login(email: string, password: string) {
  return apiJson(profileSchema, { method: 'POST', path: '/auth/login', json: { email, password } })
}

export function logout() {
  return apiVoid({ method: 'POST', path: '/auth/logout' })
}

export function changePassword(currentPassword: string, newPassword: string) {
  return apiVoid({ method: 'POST', path: '/me/password', json: { current_password: currentPassword, new_password: newPassword } })
}

export function fetchMe() {
  return apiJson(profileSchema, { method: 'GET', path: '/me' })
}

export async function listDivisions() {
  const res = await apiJson(divisionListSchema, { method: 'GET', path: '/divisions' })
  return res.items
}

export function createDivision(name: string) {
  return apiJson(divisionSchema, { method: 'POST', path: '/divisions', json: { name } })
}

export function renameDivision(id: string, name: string) {
  return apiJson(divisionSchema, { method: 'PATCH', path: `/divisions/${id}`, json: { name } })
}

export async function listUsers(divisionId?: string) {
  const res = await apiJson(userListSchema, {
    method: 'GET',
    path: '/users',
    query: { division_id: divisionId },
  })
  return res.items
}

export interface CreateUserInput {
  name: string
  email: string
  password: string
  role: Role
  division_id: string | null
}

export function createUser(input: CreateUserInput) {
  return apiJson(userSchema, { method: 'POST', path: '/users', json: input })
}

export interface UpdateUserInput {
  name?: string
  role?: Role
  division_id?: string | null
  is_active?: boolean
}

export function updateUser(id: string, input: UpdateUserInput) {
  return apiJson(userSchema, { method: 'PATCH', path: `/users/${id}`, json: input })
}

export function listAuditLogs(before: number | null) {
  return apiJson(auditPageSchema, {
    method: 'GET',
    path: '/audit-logs',
    query: { before: before === null ? undefined : String(before) },
  })
}

export async function listConversations() {
  const res = await apiJson(conversationListSchema, { method: 'GET', path: '/conversations' })
  return res.items
}

export async function listAllChannels() {
  const res = await apiJson(conversationListSchema, { method: 'GET', path: '/conversations', query: { scope: 'all' } })
  return res.items
}

export function createDirectMessage(userId: string) {
  return apiJson(conversationSchema, {
    method: 'POST',
    path: '/conversations',
    json: { type: 'dm', user_id: userId },
  })
}

export interface CreateChannelInput {
  type: 'division' | 'cross'
  name: string
  member_ids: string[]
  division_id?: string
}

export function createChannel(input: CreateChannelInput) {
  return apiJson(conversationSchema, { method: 'POST', path: '/conversations', json: input })
}

export function addConversationMember(conversationId: string, userId: string) {
  return apiVoid({ method: 'PUT', path: `/conversations/${conversationId}/members/${userId}` })
}

export function removeConversationMember(conversationId: string, userId: string) {
  return apiVoid({ method: 'DELETE', path: `/conversations/${conversationId}/members/${userId}` })
}

export interface MessageQuery {
  before?: number
  after?: number
  limit?: number
}

export function listMessages(conversationId: string, query: MessageQuery) {
  return apiJson(messagePageSchema, {
    method: 'GET',
    path: `/conversations/${conversationId}/messages`,
    query: {
      before: query.before === undefined ? undefined : String(query.before),
      after: query.after === undefined ? undefined : String(query.after),
      limit: String(query.limit ?? MESSAGE_PAGE_SIZE),
    },
  })
}

export interface SendMessageInput {
  client_msg_id: string
  body: string
  reply_to: number | null
}

export function sendMessage(conversationId: string, input: SendMessageInput) {
  return apiJson(messageSchema, {
    method: 'POST',
    path: `/conversations/${conversationId}/messages`,
    json: input,
  })
}

export function markConversationRead(conversationId: string, lastReadMessageId: number) {
  return apiVoid({
    method: 'POST',
    path: `/conversations/${conversationId}/read`,
    json: { last_read_message_id: lastReadMessageId },
  })
}

export type UploadTarget =
  | { kind: 'users'; userIds: string[] }
  | { kind: 'conversation'; conversationId: string }
  | { kind: 'task'; taskId: string }

export interface UploadInput {
  target: UploadTarget
  file: File
  body: string
  clientMsgId: string
}

export function buildUploadForm(input: UploadInput): FormData {
  const form = new FormData()
  const { target } = input
  switch (target.kind) {
    case 'users':
      for (const userId of target.userIds) {
        form.append('recipient_ids', userId)
      }
      break
    case 'conversation':
      form.append('conversation_id', target.conversationId)
      break
    case 'task':
      form.append('task_id', target.taskId)
      break
  }
  if (target.kind !== 'task') {
    form.append('client_msg_id', input.clientMsgId)
    if (input.body.trim() !== '') {
      form.append('body', input.body)
    }
  }
  form.append('file', input.file)
  return form
}

export function uploadFile(input: UploadInput) {
  return apiJson(uploadResultSchema, { method: 'POST', path: '/files', form: buildUploadForm(input) })
}

export function getFile(fileId: string) {
  return apiJson(fileInfoSchema, { method: 'GET', path: `/files/${fileId}` })
}

export function fileDownloadUrl(fileId: string): string {
  return `${API_BASE}/files/${fileId}/download`
}

export function revokeFileRecipient(fileId: string, userId: string) {
  return apiVoid({ method: 'DELETE', path: `/files/${fileId}/recipients/${userId}` })
}

export function revokeFile(fileId: string) {
  return apiVoid({ method: 'DELETE', path: `/files/${fileId}` })
}

export type TaskScope = 'mine' | 'division' | 'all'

export async function listTasks(scope: TaskScope) {
  const res = await apiJson(taskListSchema, { method: 'GET', path: '/tasks', query: { scope } })
  return res.items
}

export interface CreateTaskInput {
  title: string
  description?: string
  priority?: TaskPriority
  due_at?: string
  assignee_ids: string[]
}

export function createTask(input: CreateTaskInput) {
  return apiJson(taskSchema, { method: 'POST', path: '/tasks', json: input })
}

export function getTask(taskId: string) {
  return apiJson(taskDetailSchema, { method: 'GET', path: `/tasks/${taskId}` })
}

export interface UpdateTaskInput {
  title?: string
  description?: string | null
  priority?: TaskPriority
  due_at?: string | null
}

export function updateTask(taskId: string, input: UpdateTaskInput) {
  return apiJson(taskSchema, { method: 'PATCH', path: `/tasks/${taskId}`, json: input })
}

export function setAssigneeStatus(taskId: string, userId: string, status: TaskStatus, note?: string) {
  return apiJson(taskAssigneeSchema, {
    method: 'PATCH',
    path: `/tasks/${taskId}/assignees/${userId}`,
    json: note === undefined ? { status } : { status, note },
  })
}

export function addTaskComment(taskId: string, body: string) {
  return apiJson(taskCommentSchema, { method: 'POST', path: `/tasks/${taskId}/comments`, json: { body } })
}

export function listApprovals(scope: ApprovalScope, before: string | null) {
  return apiJson(approvalPageSchema, { method: 'GET', path: '/approvals', query: { scope, before: before ?? undefined } })
}

export function getApproval(approvalId: string) {
  return apiJson(approvalDetailSchema, { method: 'GET', path: `/approvals/${approvalId}` })
}

export interface CreateApprovalInput {
  title: string
  description?: string
  approver_id?: string
}

export function createApproval(input: CreateApprovalInput) {
  return apiJson(approvalSchema, { method: 'POST', path: '/approvals', json: input })
}

export function decideApproval(approvalId: string, status: ApprovalDecision, note?: string) {
  return apiJson(approvalDetailSchema, { method: 'POST', path: `/approvals/${approvalId}/decision`, json: { status, note } })
}

export function cancelApproval(approvalId: string) {
  return apiJson(approvalDetailSchema, { method: 'POST', path: `/approvals/${approvalId}/cancel` })
}

export async function listNotifications(before: string | null) {
  const raw = await apiJson(notificationPageSchema, {
    method: 'GET',
    path: '/notifications',
    query: { before: before ?? undefined },
  })
  return toNotificationPage(raw)
}

export function markNotificationsRead(ids: string[]) {
  return apiVoid({ method: 'POST', path: '/notifications/read', json: { ids } })
}

export * from './hrisEndpoints'
