import type { Account } from '@/types'

// Provider recovery releases this block only after successful model tests.
// Its storage timestamp is a latch, not an estimated recovery time.
export function isProviderRecoveryBlocked(account: Account | null): boolean {
  return Boolean(
    account?.temp_unschedulable_reason?.startsWith('hybrid health: ') &&
    account.temp_unschedulable_until &&
    new Date(account.temp_unschedulable_until).getTime() > Date.now()
  )
}
