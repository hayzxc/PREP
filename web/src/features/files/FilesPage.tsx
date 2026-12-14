import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef, useState, type SubmitEvent } from 'react'
import { uploadFile, type UploadTarget } from '@/api/endpoints'
import { queryKeys, useConversations, useTaskList, useUserDirectory } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { UserPicker } from '@/components/UserPicker'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { catchUpLoaded } from '@/features/chat/sync'
import { canAttachToTask } from '@/features/tasks/transitions'
import { formatBytes, formatDateTime } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { toastInfo } from '@/stores/toast'
import { useUploadsStore } from '@/stores/uploads'

type TargetKind = UploadTarget['kind']

const targetLabels: Record<TargetKind, string> = {
  users: 'Pengguna',
  conversation: 'Channel',
  task: 'Tugas',
}

export function FilesPage({ me }: { me: Profile }) {
  const client = useQueryClient()
  const { users } = useUserDirectory()
  const conversations = useConversations()
  const taskScope = me.role === 'head' ? 'division' : 'mine'
  const tasks = useTaskList(taskScope, me.role !== 'admin')
  const sent = useUploadsStore((state) => state.sent)
  const remember = useUploadsStore((state) => state.remember)
  const openFile = useNavStore((state) => state.openFile)
  const fileInput = useRef<HTMLInputElement>(null)

  const kinds: TargetKind[] = me.role === 'admin' ? ['users', 'conversation'] : ['users', 'conversation', 'task']
  const [kind, setKind] = useState<TargetKind>('users')
  const [recipientIds, setRecipientIds] = useState<string[]>([])
  const [conversationId, setConversationId] = useState('')
  const [taskId, setTaskId] = useState('')
  const [body, setBody] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [formError, setFormError] = useState<string | null>(null)

  const recipients = users.filter((user) => user.is_active && user.id !== me.id)
  const channels = (conversations.data ?? []).filter((conversation) => conversation.type !== 'dm')
  const actor = { id: me.id, role: me.role, divisionId: me.division_id }
  const attachableTasks = (tasks.data ?? []).filter((task) => canAttachToTask(actor, task))

  const mutation = useMutation({
    mutationFn: (input: { target: UploadTarget; file: File }) =>
      uploadFile({ target: input.target, file: input.file, body: input.target.kind === 'task' ? '' : body, clientMsgId: crypto.randomUUID() }),
    onSuccess: (result, input) => {
      remember(result.file)
      toastInfo(`${result.file.original_name} terkirim.`)
      setFile(null)
      setBody('')
      if (fileInput.current) {
        fileInput.current.value = ''
      }
      if (input.target.kind === 'task') {
        void client.invalidateQueries({ queryKey: queryKeys.task(input.target.taskId) })
      } else {
        void client.invalidateQueries({ queryKey: queryKeys.conversations })
        void catchUpLoaded(me.id)
      }
    },
  })

  function buildTarget(): UploadTarget | string {
    switch (kind) {
      case 'users':
        return recipientIds.length > 0 ? { kind, userIds: recipientIds } : 'Pilih minimal satu penerima.'
      case 'conversation':
        return conversationId !== '' ? { kind, conversationId } : 'Pilih channel tujuan.'
      case 'task':
        return taskId !== '' ? { kind, taskId } : 'Pilih tugas tujuan.'
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    const target = buildTarget()
    if (typeof target === 'string') {
      setFormError(target)
      return
    }
    if (file === null) {
      setFormError('Pilih file yang akan dikirim.')
      return
    }
    setFormError(null)
    mutation.mutate({ target, file })
  }

  return (
    <div className="grid h-full gap-6 overflow-y-auto p-6 lg:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>Kirim file</CardTitle>
          <CardDescription>File dipindai virus sebelum dikirim. Penerima hanya bisa mengunduh selama aksesnya tidak dicabut.</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="space-y-4" onSubmit={submit}>
            <fieldset className="space-y-2">
              <legend className="text-sm font-medium">Tujuan</legend>
              <div className="flex gap-4">
                {kinds.map((item) => (
                  <label key={item} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="radio"
                      name="upload-target"
                      value={item}
                      checked={kind === item}
                      onChange={() => {
                        setKind(item)
                        setFormError(null)
                      }}
                    />
                    {targetLabels[item]}
                  </label>
                ))}
              </div>
            </fieldset>
            {kind === 'users' ? <UserPicker users={recipients} selected={recipientIds} onChange={setRecipientIds} /> : null}
            {kind === 'conversation' ? (
              <div className="space-y-1.5">
                <Label htmlFor="upload-channel">Channel</Label>
                <NativeSelect
                  id="upload-channel"
                  className="w-full"
                  value={conversationId}
                  onChange={(event) => {
                    setConversationId(event.target.value)
                  }}
                >
                  <NativeSelectOption value="">Pilih channel</NativeSelectOption>
                  {channels.map((conversation) => (
                    <NativeSelectOption key={conversation.id} value={conversation.id}>
                      {conversation.name ?? 'Channel tanpa nama'}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </div>
            ) : null}
            {kind === 'task' ? (
              <div className="space-y-1.5">
                <Label htmlFor="upload-task">Tugas</Label>
                <NativeSelect
                  id="upload-task"
                  className="w-full"
                  value={taskId}
                  onChange={(event) => {
                    setTaskId(event.target.value)
                  }}
                >
                  <NativeSelectOption value="">Pilih tugas</NativeSelectOption>
                  {attachableTasks.map((task) => (
                    <NativeSelectOption key={task.id} value={task.id}>
                      {task.title}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
                <InlineError error={tasks.error} />
              </div>
            ) : null}
            {kind !== 'task' ? (
              <div className="space-y-1.5">
                <Label htmlFor="upload-body">Pesan pendamping (opsional)</Label>
                <Textarea
                  id="upload-body"
                  maxLength={4000}
                  value={body}
                  onChange={(event) => {
                    setBody(event.target.value)
                  }}
                />
              </div>
            ) : null}
            <div className="space-y-1.5">
              <Label htmlFor="upload-file">File</Label>
              <Input
                id="upload-file"
                ref={fileInput}
                type="file"
                onChange={(event) => {
                  setFile(event.target.files?.[0] ?? null)
                }}
              />
              {file ? <p className="text-xs text-muted-foreground">{formatBytes(file.size)}</p> : null}
            </div>
            {formError ? (
              <p role="alert" className="text-sm text-destructive">
                {formError}
              </p>
            ) : null}
            <InlineError error={mutation.error} />
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? 'Mengunggah dan memindai...' : 'Kirim'}
            </Button>
          </form>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Dikirim pada sesi ini</CardTitle>
          <CardDescription>Buka file untuk melihat siapa yang sudah mengunduh atau mencabut akses.</CardDescription>
        </CardHeader>
        <CardContent>
          {sent.length === 0 ? (
            <p className="text-sm text-muted-foreground">Belum ada file yang dikirim pada sesi ini.</p>
          ) : (
            <ul className="divide-y">
              {sent.map((item) => (
                <li key={item.id} className="flex items-center gap-2 py-2 text-sm">
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{item.original_name}</p>
                    <p className="text-xs text-muted-foreground">
                      {formatBytes(item.size_bytes)} - {formatDateTime(item.created_at)}
                    </p>
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      openFile(item.id)
                    }}
                  >
                    Status unduh
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
