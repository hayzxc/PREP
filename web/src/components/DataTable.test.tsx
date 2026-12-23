import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PencilIcon, Trash2Icon } from 'lucide-react'
import { describe, expect, it, vi } from 'vitest'
import { DataTable, type Column } from './DataTable'
import { RowActions } from './RowActions'

interface Item {
  id: string
  name: string
  stock: number
}

const columns: Column<Item>[] = [
  { header: 'Nama', cell: (item) => item.name, kind: 'lead' },
  { header: 'Stok', cell: (item) => item.stock, kind: 'number' },
]
const items: Item[] = [
  { id: 'a', name: 'Meja', stock: 4 },
  { id: 'b', name: 'Kursi', stock: 9 },
]

function show(rows: Item[]) {
  render(
    <DataTable
      label="Barang"
      columns={columns}
      rows={rows}
      rowKey={(item) => item.id}
      actions={(item) => <button type="button">Ubah {item.name}</button>}
      empty="Belum ada barang."
    />,
  )
}

describe('tabel data', () => {
  it('UI-11: di layar sempit, tabel menjadi kartu dengan label tiap kolom', () => {
    show(items)
    expect(screen.getAllByRole('columnheader').map((header) => header.textContent)).toEqual(['Nama', 'Stok', 'Aksi'])
    for (const row of screen.getAllByRole('row').slice(1)) {
      expect(within(row).getAllByRole('cell').map((cell) => cell.dataset.label)).toEqual(['Nama', 'Stok', 'Aksi'])
    }
  })

  it('punya nama dan bisa digeser dengan keyboard', () => {
    show(items)
    expect(screen.getByRole('region', { name: 'Barang' }).tabIndex).toBe(0)
  })

  it('daftar kosong menampilkan keterangan, bukan tabel kosong', () => {
    show([])
    expect(screen.getByText('Belum ada barang.')).toBeTruthy()
    expect(screen.queryByRole('table')).toBeNull()
  })
})

describe('menu aksi baris', () => {
  it('mengumpulkan semua aksi dalam satu menu dan menjalankan yang dipilih', async () => {
    const edit = vi.fn()
    const remove = vi.fn()
    render(
      <RowActions
        name="Meja"
        actions={[
          { label: 'Ubah', icon: PencilIcon, onSelect: edit },
          { label: 'Hapus', icon: Trash2Icon, onSelect: remove },
        ]}
      />,
    )
    expect(screen.getAllByRole('button')).toHaveLength(1)
    await userEvent.click(screen.getByRole('button', { name: 'Aksi untuk Meja' }))
    expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Ubah', 'Hapus'])
    await userEvent.click(screen.getByRole('menuitem', { name: 'Hapus' }))
    expect(remove).toHaveBeenCalledOnce()
    expect(edit).not.toHaveBeenCalled()
  })
})
