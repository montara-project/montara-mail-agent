import z from 'zod'

/** What the clean-up starts at when it is turned on. */
export const DEFAULT_PRUNE_DAYS = 90
/** The API's limit, ten years. */
const MAX_PRUNE_DAYS = 3650

/** `inherit` is for a mailbox only: it follows its organization. */
const PRUNE_MODES = ['inherit', 'off', 'custom'] as const

export const MailPruneSchema = z
  .object({ mode: z.enum(PRUNE_MODES), days: z.string().trim() })
  .refine(
    ({ mode, days }) =>
      mode !== 'custom' ||
      (/^\d+$/.test(days) && Number(days) >= 1 && Number(days) <= MAX_PRUNE_DAYS),
    { path: ['days'], error: `Enter a whole number of days from 1 to ${MAX_PRUNE_DAYS}.` }
  )

export type MailPruneDto = z.infer<typeof MailPruneSchema>

/** The API's body: null leaves it to the organization, or turns the organization's off. */
export type MailPruneBody = { prune_days: number | null }
