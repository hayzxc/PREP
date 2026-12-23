import { QueryClient, useInfiniteQuery, useQuery, type InfiniteData } from '@tanstack/react-query'
import { useMemo } from 'react'
import { ApiError } from './client'
import {
  fetchMe,
  getApproval,
  getFile,
  getTask,
  listApprovals,
  listAuditLogs,
  listAllChannels,
  listConversations,
  listDivisions,
  listNotifications,
  listTasks,
  listUsers,
  type TaskScope,
} from './endpoints'
import type { ApprovalPage, ApprovalScope, AuditPage, NotificationPage, Profile, User } from './schemas'

export const queryKeys = {
  me: ['me'] as const,
  users: ['users'] as const,
  divisions: ['divisions'] as const,
  conversations: ['conversations'] as const,
  adminChannels: ['admin-channels'] as const,
  tasks: ['tasks'] as const,
  taskList: (scope: TaskScope) => ['tasks', 'list', scope] as const,
  task: (id: string) => ['tasks', 'detail', id] as const,
  approvals: ['approvals'] as const,
  approvalList: (scope: ApprovalScope) => ['approvals', 'list', scope] as const,
  approval: (id: string) => ['approvals', 'detail', id] as const,
  file: (id: string) => ['files', id] as const,
  notifications: ['notifications'] as const,
  auditLogs: ['audit-logs'] as const,
}

export function createAppQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        refetchOnWindowFocus: false,
        retry: (failureCount, error) => {
          if (error instanceof ApiError && error.status < 500) {
            return false
          }
          return failureCount < 2
        },
      },
      mutations: { retry: false },
    },
  })
}

async function fetchSession(): Promise<Profile | null> {
  try {
    return await fetchMe()
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null
    }
    throw error
  }
}

export function useMe() {
  return useQuery({ queryKey: queryKeys.me, queryFn: fetchSession, staleTime: Number.POSITIVE_INFINITY })
}

export function useUsers() {
  return useQuery({ queryKey: queryKeys.users, queryFn: () => listUsers() })
}

export function useDivisions() {
  return useQuery({ queryKey: queryKeys.divisions, queryFn: listDivisions })
}

export function useUserDirectory() {
  const users = useUsers()
  const byId = useMemo(() => {
    const map = new Map<string, User>()
    for (const user of users.data ?? []) {
      map.set(user.id, user)
    }
    return map
  }, [users.data])
  const nameOf = useMemo(
    () => (userId: string | null) => {
      if (userId === null) {
        return 'Sistem'
      }
      return byId.get(userId)?.name ?? 'Pengguna tidak dikenal'
    },
    [byId],
  )
  return { users: users.data ?? [], byId, nameOf, query: users }
}

export function useConversations() {
  return useQuery({ queryKey: queryKeys.conversations, queryFn: listConversations })
}

export function useAdminChannels(enabled: boolean) {
  return useQuery({ queryKey: queryKeys.adminChannels, queryFn: listAllChannels, enabled })
}

export function useTaskList(scope: TaskScope, enabled: boolean) {
  return useQuery({ queryKey: queryKeys.taskList(scope), queryFn: () => listTasks(scope), enabled })
}

export function useTask(taskId: string | null) {
  return useQuery({
    staleTime: 0,
    queryKey: queryKeys.task(taskId ?? ''),
    queryFn: () => getTask(taskId ?? ''),
    enabled: taskId !== null,
  })
}

export function useApprovalList(scope: ApprovalScope, enabled = true) {
  return useInfiniteQuery<ApprovalPage, Error, InfiniteData<ApprovalPage>, ReturnType<typeof queryKeys.approvalList>, string | null>({
    queryKey: queryKeys.approvalList(scope),
    queryFn: ({ pageParam }) => listApprovals(scope, pageParam),
    enabled,
    initialPageParam: null,
    getNextPageParam: (lastPage) => lastPage.next_before,
  })
}

export function useApproval(approvalId: string) {
  return useQuery({ queryKey: queryKeys.approval(approvalId), queryFn: () => getApproval(approvalId), staleTime: 0 })
}

export function useFileInfo(fileId: string | null) {
  return useQuery({
    queryKey: queryKeys.file(fileId ?? ''),
    queryFn: () => getFile(fileId ?? ''),
    enabled: fileId !== null,
    staleTime: 0,
  })
}

export function useNotifications() {
  return useInfiniteQuery<NotificationPage, Error, InfiniteData<NotificationPage>, typeof queryKeys.notifications, string | null>({
    queryKey: queryKeys.notifications,
    queryFn: ({ pageParam }) => listNotifications(pageParam),
    initialPageParam: null,
    getNextPageParam: (lastPage) => lastPage.next_before,
  })
}

export function useAuditLogs() {
  return useInfiniteQuery<AuditPage, Error, InfiniteData<AuditPage>, typeof queryKeys.auditLogs, number | null>({
    queryKey: queryKeys.auditLogs,
    queryFn: ({ pageParam }) => listAuditLogs(pageParam),
    initialPageParam: null,
    getNextPageParam: (lastPage) => lastPage.next_before,
  })
}

export * from './hrisQueries'
