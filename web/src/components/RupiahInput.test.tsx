import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { Label } from '@/components/ui/label'
import { RupiahInput } from './RupiahInput'

function show(initial: number | null) {
  const onChange = vi.fn<(value: number | null) => void>()
  function Form() {
    const [value, setValue] = useState(initial)
    return (
      <>
        <Label htmlFor="amount">Gaji</Label>
        <RupiahInput
          id="amount"
          value={value}
          onValueChange={(next) => {
            onChange(next)
            setValue(next)
          }}
        />
      </>
    )
  }
  render(<Form />)
  return { input: screen.getByLabelText<HTMLInputElement>('Gaji'), onChange }
}

describe('UI-12: isian nominal rupiah', () => {
  it('menampilkan Rp dan titik ribuan untuk nilai yang sudah ada', () => {
    const { input } = show(7_500_000)
    expect(input.value).toBe('7.500.000')
    expect(screen.getByText('Rp')).toBeTruthy()
  })

  it('titik ribuan muncul saat mengetik dan nilainya tetap angka', async () => {
    const { input, onChange } = show(null)
    await userEvent.type(input, '7500000')
    expect(input.value).toBe('7.500.000')
    expect(onChange).toHaveBeenLastCalledWith(7_500_000)
  })

  it('huruf dan tanda minus tidak ikut masuk', async () => {
    const { input } = show(null)
    await userEvent.type(input, '-1a2b3c4')
    expect(input.value).toBe('1.234')
  })

  it('isian kosong berbeda dari nol', async () => {
    const { input, onChange } = show(5)
    await userEvent.clear(input)
    expect(input.value).toBe('')
    expect(onChange).toHaveBeenLastCalledWith(null)
    await userEvent.type(input, '0')
    expect(input.value).toBe('0')
    expect(onChange).toHaveBeenLastCalledWith(0)
  })

  it.each([
    ['Rp 7.500.000', 7_500_000],
    ['Rp7.500.000,00', 7_500_000],
    ['7,500,000', 7_500_000],
    ['7,500,000.00', 7_500_000],
    ['7500000.00', 7_500_000],
  ])('tempelan "%s" dibaca sebagai rupiah utuh', async (text, amount) => {
    const { input, onChange } = show(null)
    await userEvent.click(input)
    await userEvent.paste(text)
    expect(onChange).toHaveBeenLastCalledWith(amount)
    expect(input.value).toBe('7.500.000')
  })

  it('angka yang terlalu panjang untuk disimpan tepat tidak diterima', () => {
    const { input, onChange } = show(1_000)
    fireEvent.change(input, { target: { value: '99999999999999999999' } })
    expect(input.value).toBe('1.000')
    expect(onChange).not.toHaveBeenCalled()
  })

  it('kursor tetap di tempatnya saat angka di tengah diubah', async () => {
    const { input } = show(1_234_567)
    await userEvent.type(input, '9', { initialSelectionStart: 3, initialSelectionEnd: 3 })
    expect(input.value).toBe('12.934.567')
    expect(input.selectionStart).toBe(4)
  })

  it('huruf di tengah tidak memindahkan kursor', async () => {
    const { input } = show(1_234_567)
    await userEvent.type(input, 'x', { initialSelectionStart: 3, initialSelectionEnd: 3 })
    expect(input.value).toBe('1.234.567')
    expect(input.selectionStart).toBe(3)
  })

  it('Backspace dan Delete melewati titik ribuan', async () => {
    const { input } = show(1_234_567)
    await userEvent.type(input, '{Backspace}{Backspace}', { initialSelectionStart: 6, initialSelectionEnd: 6 })
    expect(input.value).toBe('123.567')
    input.setSelectionRange(3, 3)
    await userEvent.keyboard('{Delete}{Delete}')
    expect(input.value).toBe('12.367')
  })
})
