import type { MailScope } from '@/lib/api/queries/mail'

import { useActiveOrganization } from '@/hooks/use-active-organization'

/** A card head's quiet link; the extra block padding keeps a 24px target. */
export const HEAD_LINK =
  'text-muted-foreground hover:text-foreground focus-visible:ring-ring/50 rounded-chip -my-1 flex items-center gap-1 py-1 text-[0.78125rem] font-medium outline-none focus-visible:ring-[0.1875rem] [&_svg]:size-3'

/** An edge-to-edge row inside a card; the card clips its corners. */
export const ROW_LINK =
  'hover:bg-accent/50 focus-visible:ring-ring/50 outline-none focus-visible:ring-[0.1875rem] focus-visible:ring-inset'

const AVATAR_COLORS = ['#2c8bef', '#6d4aff', '#ea4335', '#3693f3', '#f59e0b', '#22c55e']

/** Deterministic per-sender avatar color so each sender keeps the same tint across visits. */
export function avatarColor(seed: string): string {
  let hash = 0
  for (let i = 0; i < seed.length; i++) hash = (hash * 31 + seed.charCodeAt(i)) | 0
  return AVATAR_COLORS[Math.abs(hash) % AVATAR_COLORS.length]
}

/** The scope dashboard mail cards read: every account of the active organization. */
export function useOrgScope(): MailScope | undefined {
  const { organization } = useActiveOrganization()
  return organization ? { organizationId: organization.id } : undefined
}
