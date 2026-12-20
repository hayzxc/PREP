import { useLeaveBalance } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'

export function LeaveBalanceText() {
  const balance = useLeaveBalance()
  if (balance.isPending) {
    return <p className="text-sm text-muted-foreground">Memuat jatah cuti...</p>
  }
  if (balance.isError) {
    return <ErrorNotice error={balance.error} onRetry={() => void balance.refetch()} />
  }
  return (
    <p className="text-sm text-muted-foreground">
      Sisa cuti {balance.data.year}: {balance.data.remaining_days} dari {balance.data.total_days} hari
    </p>
  )
}
