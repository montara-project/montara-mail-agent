import type { Models } from '@/lib/api/models'

import { DEFAULT_PAGE_SIZE, pageSize } from '@/components/block/mail/mail-list'
import { MAIL_LABELS } from '@/components/layout/mail/mail-panel'
import { nonEmptyString } from '@/lib/search-params'

export type MailSearch = {
  account?: string
  folder?: string
  label?: (typeof MAIL_LABELS)[number]['id']
  mail?: string
  /** 1-based page of the list. */
  page?: number
  /** Mails per page; absent means the default (DEFAULT_PAGE_SIZE). */
  limit?: number
  /** Search term over sender and subject. */
  q?: string
  /** The AI assistant pane is open. */
  agent?: boolean
  /** The email attached to the assistant's next questions. */
  about?: string
}

export function parseMailSearch(search: Record<string, unknown>): MailSearch {
  const parsedLimit = pageSize(search.limit)
  const isAgentOpen =
    search.agent === true || search.agent === 1 || search.agent === '1' || search.agent === 'true'
  const parsedPage =
    Number.isInteger(search.page) && Number(search.page) > 1 ? Number(search.page) : undefined

  return {
    account: nonEmptyString(search.account),
    folder: nonEmptyString(search.folder),
    label: MAIL_LABELS.find((item) => item.id === search.label)?.id,
    mail: nonEmptyString(search.mail),
    page: parsedPage,
    limit: parsedLimit === DEFAULT_PAGE_SIZE ? undefined : parsedLimit,
    q: nonEmptyString(search.q),
    agent: isAgentOpen ? true : undefined,
    about: nonEmptyString(search.about),
  }
}

/**
 * Picks the next or previous mail for J/K keyboard stepping:
 * - `j` with nothing open picks the first mail; at the end it returns undefined.
 * - `k` with nothing open or at the first item returns undefined.
 */
export function nextMailByKey(
  mails: Models.Mail[],
  currentMailId: string | undefined,
  key: 'j' | 'k'
): Models.Mail | undefined {
  if (!mails.length) return undefined
  const index = mails.findIndex((item) => item.id === currentMailId)
  if (key === 'j') {
    return index === -1 ? mails[0] : mails[index + 1]
  }
  if (index <= 0) return undefined
  return mails[index - 1]
}

export function isEditableOrModalOpen(target: HTMLElement | null): boolean {
  if (target && (target.closest('input, textarea, select') || target.isContentEditable)) {
    return true
  }
  return Boolean(
    document.querySelector(
      '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"], [data-slot="sheet-content"][data-state="open"]'
    )
  )
}
