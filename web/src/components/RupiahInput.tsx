import type { ChangeEvent } from 'react'
import { Input } from '@/components/ui/input'
import { formatThousands } from '@/lib/format'

const decimalPart = /(?:,|(?<=,.*|\d{4})\.)\d{0,2}$/

function digitsOf(text: string): string {
  return text.replace(/\D/g, '')
}

function parseRupiah(text: string): number | null {
  const digits = digitsOf(text.trim().replace(decimalPart, ''))
  return digits === '' ? null : Number(digits)
}

function amountText(value: number | null): string {
  return value === null ? '' : formatThousands(value)
}

function caretBefore(text: string, digitsAfter: number, skipSeparator: boolean): number {
  let position = text.length
  for (let left = digitsAfter; left > 0 && position > 0; ) {
    position -= 1
    if (text[position] !== '.') {
      left -= 1
    }
  }
  return !skipSeparator && text[position - 1] === '.' ? position - 1 : position
}

export function RupiahInput({
  id,
  value,
  onValueChange,
}: {
  id: string
  value: number | null
  onValueChange: (value: number | null) => void
}) {
  const currencyId = `${id}-currency`

  function handleChange(event: ChangeEvent<HTMLInputElement>) {
    const input = event.currentTarget
    const parsed = parseRupiah(input.value)
    const accepted = parsed === null || Number.isSafeInteger(parsed)
    const next = accepted ? parsed : value
    const digitsAfter = digitsOf(input.value.slice(input.selectionStart ?? input.value.length)).length
    const deletingForward =
      event.nativeEvent instanceof InputEvent && event.nativeEvent.inputType === 'deleteContentForward'

    const text = amountText(next)
    const caret = caretBefore(text, digitsAfter, deletingForward)
    input.value = text
    input.setSelectionRange(caret, caret)
    if (next !== value) {
      onValueChange(next)
    }
  }

  return (
    <div className="relative">
      <span
        id={currencyId}
        className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-muted-foreground md:text-sm"
      >
        Rp
      </span>
      <Input
        id={id}
        aria-describedby={currencyId}
        inputMode="numeric"
        autoComplete="off"
        className="pl-10 tabular-nums"
        value={amountText(value)}
        onChange={handleChange}
      />
    </div>
  )
}
