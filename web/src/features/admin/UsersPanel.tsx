import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { createUser, updateUser } from '@/api/endpoints'
import { queryKeys, useDivisions, useUsers } from '@/api/queries'
import { roleSchema, type Division, type Role, type User } from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDateTime, roleLabels } from '@/lib/format'
import { toastInfo } from '@/stores/toast'
import { buildUserPatch, placementError } from './userPatch'

type Editing = { mode: 'create' } | { mode: 'edit'; user: User }

export function UsersPanel({ selfId }: { selfId: string }) {
  const users = useUsers()
  const divisions = useDivisions()
  const [editing, setEditing] = useState<Editing | null>(null)
  const divisionName = (id: string | null) =>
    id === null ? '-' : (divisions.data?.find((division) => division.id === id)?.name ?? 'Tidak dikenal')

  return (
    <div className="space-y-4">
      <Button
        onClick={() => {
          setEditing({ mode: 'create' })
        }}
      >
        Buat akun
      </Button>
      {users.isError ? (
        <ErrorNotice error={users.error} onRetry={() => void users.refetch()} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Nama</TableHead>
              <TableHead>Email</TableHead>
              <TableHead>Peran</TableHead>
              <TableHead>Divisi</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Dibuat</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(users.data ?? []).map((user) => (
              <TableRow key={user.id}>
                <TableCell>{user.name}</TableCell>
                <TableCell>{user.email ?? '-'}</TableCell>
                <TableCell>{roleLabels[user.role]}</TableCell>
                <TableCell>{divisionName(user.division_id)}</TableCell>
                <TableCell>
                  {user.is_active ? <Badge variant="secondary">Aktif</Badge> : <Badge variant="destructive">Nonaktif</Badge>}
                </TableCell>
                <TableCell>{user.created_at ? formatDateTime(user.created_at) : '-'}</TableCell>
                <TableCell className="text-right">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setEditing({ mode: 'edit', user })
                    }}
                  >
                    Ubah
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {editing ? (
        <UserDialog
          editing={editing}
          selfId={selfId}
          divisions={divisions.data ?? []}
          onClose={() => {
            setEditing(null)
          }}
        />
      ) : null}
    </div>
  )
}

interface UserDialogProps {
  editing: Editing
  selfId: string
  divisions: Division[]
  onClose: () => void
}

function UserDialog({ editing, selfId, divisions, onClose }: UserDialogProps) {
  const client = useQueryClient()
  const original = editing.mode === 'edit' ? editing.user : null
  const isSelf = original?.id === selfId
  const [name, setName] = useState(original?.name ?? '')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<Role>(original?.role ?? 'staff')
  const [divisionId, setDivisionId] = useState<string | null>(original?.division_id ?? divisions[0]?.id ?? null)
  const [isActive, setIsActive] = useState(original?.is_active ?? true)
  const [formError, setFormError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: async () => {
      const division = role === 'admin' ? null : divisionId
      if (original === null) {
        return createUser({ name: name.trim(), email: email.trim(), password, role, division_id: division })
      }
      return updateUser(original.id, buildUserPatch(original, { name, role, divisionId: division, isActive }))
    },
    onSuccess: (user) => {
      toastInfo(original === null ? `Akun ${user.name} dibuat.` : `Akun ${user.name} diperbarui.`)
      void client.invalidateQueries({ queryKey: queryKeys.users })
      onClose()
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    const problem = placementError(role, role === 'admin' ? null : divisionId)
    if (problem) {
      setFormError(problem)
      return
    }
    if (original === null && (password.length < 8 || password.length > 128)) {
      setFormError('Password harus 8 sampai 128 karakter.')
      return
    }
    if (original !== null && Object.keys(buildUserPatch(original, { name, role, divisionId, isActive })).length === 0) {
      onClose()
      return
    }
    setFormError(null)
    mutation.mutate()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{original === null ? 'Buat akun' : `Ubah akun ${original.name}`}</DialogTitle>
          {isSelf ? (
            <DialogDescription>Anda tidak bisa mengubah peran atau menonaktifkan akun sendiri.</DialogDescription>
          ) : null}
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <div className="space-y-1.5">
            <Label htmlFor="user-name">Nama</Label>
            <Input
              id="user-name"
              required
              maxLength={100}
              value={name}
              onChange={(event) => {
                setName(event.target.value)
              }}
            />
          </div>
          {original === null ? (
            <>
              <div className="space-y-1.5">
                <Label htmlFor="user-email">Email</Label>
                <Input
                  id="user-email"
                  type="email"
                  required
                  value={email}
                  onChange={(event) => {
                    setEmail(event.target.value)
                  }}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="user-password">Password awal</Label>
                <Input
                  id="user-password"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={8}
                  maxLength={128}
                  value={password}
                  onChange={(event) => {
                    setPassword(event.target.value)
                  }}
                />
              </div>
            </>
          ) : null}
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="user-role">Peran</Label>
              <NativeSelect
                id="user-role"
                className="w-full"
                value={role}
                disabled={isSelf}
                onChange={(event) => {
                  const parsed = roleSchema.safeParse(event.target.value)
                  if (parsed.success) {
                    setRole(parsed.data)
                  }
                }}
              >
                {roleSchema.options.map((option) => (
                  <NativeSelectOption key={option} value={option}>
                    {roleLabels[option]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="user-division">Divisi</Label>
              <NativeSelect
                id="user-division"
                className="w-full"
                value={role === 'admin' ? '' : (divisionId ?? '')}
                disabled={role === 'admin'}
                onChange={(event) => {
                  setDivisionId(event.target.value === '' ? null : event.target.value)
                }}
              >
                <NativeSelectOption value="">{role === 'admin' ? 'Tanpa divisi' : 'Pilih divisi'}</NativeSelectOption>
                {divisions.map((division) => (
                  <NativeSelectOption key={division.id} value={division.id}>
                    {division.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          </div>
          {original !== null ? (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={isActive}
                disabled={isSelf}
                onCheckedChange={(checked) => {
                  setIsActive(checked === true)
                }}
              />
              Akun aktif
            </label>
          ) : null}
          {formError ? (
            <p role="alert" className="text-sm text-destructive">
              {formError}
            </p>
          ) : null}
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              Simpan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
