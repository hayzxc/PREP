import { useMutation, useQueryClient } from '@tanstack/react-query'
import { PencilIcon } from 'lucide-react'
import { useState, type SubmitEvent } from 'react'
import { createDivision, renameDivision } from '@/api/endpoints'
import { queryKeys, useDivisions } from '@/api/queries'
import type { Division } from '@/api/schemas'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { RowActions } from '@/components/RowActions'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toastInfo } from '@/stores/toast'

const columns: Column<Division>[] = [{ header: 'Nama divisi', cell: (division) => division.name, kind: 'lead' }]

export function DivisionsPanel() {
  const client = useQueryClient()
  const divisions = useDivisions()
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<Division | null>(null)
  const create = useMutation({
    mutationFn: () => createDivision(name.trim()),
    onSuccess: (division) => {
      setName('')
      toastInfo(`Divisi ${division.name} dibuat.`)
      void client.invalidateQueries({ queryKey: queryKeys.divisions })
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    create.mutate()
  }

  return (
    <div className="space-y-4">
      <form className="flex max-w-md items-end gap-2" onSubmit={submit}>
        <div className="flex-1 space-y-1.5">
          <Label htmlFor="division-name">Divisi baru</Label>
          <Input
            id="division-name"
            value={name}
            maxLength={100}
            required
            onChange={(event) => {
              setName(event.target.value)
            }}
          />
        </div>
        <Button type="submit" disabled={create.isPending || name.trim() === ''}>
          Tambah
        </Button>
      </form>
      <InlineError error={create.error} />
      {divisions.isPending ? <p className="text-sm text-muted-foreground">Memuat divisi...</p> : null}
      {divisions.isError ? <ErrorNotice error={divisions.error} onRetry={() => void divisions.refetch()} /> : null}
      {divisions.data ? (
        <DataTable
          label="Divisi"
          columns={columns}
          rows={divisions.data}
          rowKey={(row) => row.id}
          actions={(row) => (
            <RowActions
              name={row.name}
              actions={[
                {
                  label: 'Ubah nama',
                  icon: PencilIcon,
                  onSelect: () => {
                    setEditing(row)
                  },
                },
              ]}
            />
          )}
          empty="Belum ada divisi."
        />
      ) : null}
      {editing ? (
        <RenameDivisionDialog
          division={editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      ) : null}
    </div>
  )
}

function RenameDivisionDialog({ division, onClose }: { division: Division; onClose: () => void }) {
  const client = useQueryClient()
  const [name, setName] = useState(division.name)
  const rename = useMutation({
    mutationFn: () => renameDivision(division.id, name.trim()),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: queryKeys.divisions })
      void client.invalidateQueries({ queryKey: queryKeys.conversations })
      onClose()
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    rename.mutate()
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
          <DialogTitle>Ubah nama divisi</DialogTitle>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <div className="space-y-1.5">
            <Label htmlFor="rename-division">Nama</Label>
            <Input
              id="rename-division"
              value={name}
              maxLength={100}
              required
              onChange={(event) => {
                setName(event.target.value)
              }}
            />
          </div>
          <InlineError error={rename.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={rename.isPending || name.trim() === ''}>
              Simpan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
