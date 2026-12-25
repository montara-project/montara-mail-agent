import type { ISO8601DateString } from '@montara-mail/shared/types/time'

export interface Organization {
  id: string
  name: string
  /** Days synced mail is kept before the daily clean-up; null is off. */
  prune_days: number | null
  created_at: ISO8601DateString
  updated_at: ISO8601DateString
  deleted_at?: ISO8601DateString | null
}

/** Dashboard totals of one organization. */
export interface OrganizationStats {
  unread: number
  spam: number
  accounts: number
}
