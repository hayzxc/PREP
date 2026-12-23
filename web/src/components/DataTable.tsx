import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export interface Column<Row> {
  header: string
  cell: (row: Row) => ReactNode
  kind?: 'lead' | 'number' | 'long'
}

interface DataTableProps<Row> {
  label: string
  columns: Column<Row>[]
  rows: readonly Row[]
  rowKey: (row: Row) => string
  actions?: (row: Row) => ReactNode
  empty: string
}

const cardCell =
  '@max-xl/table:block @max-xl/table:min-h-7 @max-xl/table:py-1 @max-xl/table:pr-0 @max-xl/table:pl-28 @max-xl/table:text-left @max-xl/table:whitespace-normal @max-xl/table:wrap-anywhere @max-xl/table:before:absolute @max-xl/table:before:left-0 @max-xl/table:before:w-26 @max-xl/table:before:text-muted-foreground @max-xl/table:before:content-[attr(data-label)]'

const cellKinds = {
  text: cn('whitespace-nowrap', cardCell, '@max-xl/table:relative'),
  number: cn('text-right whitespace-nowrap tabular-nums', cardCell, '@max-xl/table:relative'),
  long: cn('min-w-48', cardCell, '@max-xl/table:relative'),
  lead: 'font-medium whitespace-nowrap @max-xl/table:block @max-xl/table:p-0 @max-xl/table:min-h-9 @max-xl/table:pr-12 @max-xl/table:pb-2 @max-xl/table:text-base @max-xl/table:font-semibold @max-xl/table:whitespace-normal',
}

export function DataTable<Row>({ label, columns, rows, rowKey, actions, empty }: DataTableProps<Row>) {
  if (rows.length === 0) {
    return <p className="text-sm text-muted-foreground">{empty}</p>
  }
  return (
    <div className="@container/table">
      <div
        role="region"
        aria-label={label}
        tabIndex={0}
        className="overflow-x-auto rounded-2xl bg-card shadow-card focus-visible:-outline-offset-2 in-data-[slot=card]:rounded-none in-data-[slot=card]:shadow-none in-data-[slot=dialog-content]:rounded-lg in-data-[slot=dialog-content]:shadow-none @max-xl/table:overflow-visible @max-xl/table:bg-transparent @max-xl/table:shadow-none"
      >
        <table className="w-full text-sm @max-xl/table:block">
          <thead className="@max-xl/table:hidden">
            <tr className="border-b">
              {columns.map((column) => (
                <th
                  key={column.header}
                  scope="col"
                  className={cn(
                    'h-9 bg-muted px-3 text-left text-xs font-semibold whitespace-nowrap text-muted-foreground',
                    column.kind === 'number' && 'text-right',
                  )}
                >
                  {column.header}
                </th>
              ))}
              {actions ? (
                <th scope="col" className="sticky right-0 h-9 bg-muted px-3 text-right text-xs font-semibold text-muted-foreground">
                  Aksi
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody className="@max-xl/table:block @max-xl/table:space-y-2">
            {rows.map((row) => (
              <tr
                key={rowKey(row)}
                className="group/row not-last:border-b hover:bg-muted @max-xl/table:relative @max-xl/table:block @max-xl/table:rounded-xl @max-xl/table:border @max-xl/table:bg-card @max-xl/table:p-3"
              >
                {columns.map((column) => (
                  <td
                    key={column.header}
                    data-label={column.header}
                    className={cn('h-11 px-3 py-1.5 @max-xl/table:h-auto', cellKinds[column.kind ?? 'text'])}
                  >
                    {column.cell(row)}
                  </td>
                ))}
                {actions ? (
                  <td
                    data-label="Aksi"
                    className="sticky right-0 bg-card px-3 py-1.5 text-right group-hover/row:bg-muted @max-xl/table:absolute @max-xl/table:top-1.5 @max-xl/table:right-1.5 @max-xl/table:bg-transparent @max-xl/table:p-0"
                  >
                    {actions(row)}
                  </td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
