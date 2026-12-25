import type { ISO8601DateString } from '@montara-mail/shared/types/time'

import type { MailFolder } from './mail'

export type EmailProvider =
  | 'gmail'
  | 'outlook'
  | 'yahoo'
  | 'icloud'
  | 'lark'
  | 'zoho'
  | 'proton'
  | 'imap'

/** A mailbox connected over IMAP; the password never leaves the server. */
export interface EmailAccount {
  id: string
  created_at: ISO8601DateString
  updated_at: ISO8601DateString
  organization_id: string
  provider: EmailProvider
  label: string
  email: string
  imap_host: string
  imap_port: number
  username: string
  /** Where forwards are sent from; 465 is TLS, 587 STARTTLS. */
  smtp_host: string
  smtp_port: number
  /** Last successful sync; null until the first one finishes. */
  synced_at: ISO8601DateString | null
  /** Why the last sync failed; null when it succeeded. */
  sync_error: string | null
  /** Overrides the organization's clean-up: null follows it, 0 never cleans up. */
  prune_days: number | null
  /** Unread inbox mail. */
  unread: number
  spam: number
  /** Every mail of each folder, read or not; a folder with none is left out. */
  folder_counts: Partial<Record<MailFolder, number>>
}
