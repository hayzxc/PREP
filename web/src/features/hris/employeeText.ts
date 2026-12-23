import { formatCurrency } from '@/lib/format'

export function amountText(amount: number | null | undefined): string {
  return amount === undefined || amount === null ? '-' : formatCurrency(amount)
}

export function bankAccountText({ bank_name, bank_account }: { bank_name?: string | null; bank_account?: string | null }): string {
  return bank_name || bank_account ? `${bank_name ?? '-'} · ${bank_account ?? '-'}` : '-'
}
