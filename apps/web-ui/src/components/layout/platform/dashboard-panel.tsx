import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '@montara-mail/shared/ui/sidebar'
import { Link, useLocation } from '@tanstack/react-router'
import {
  ArrowLeft,
  Bookmark,
  Inbox,
  LayoutDashboard,
  SlidersHorizontal,
  Sparkles,
  ShieldAlert,
  UserRound,
} from 'lucide-react'

import TokenUsageCard from '@/components/block/settings/billing/token-usage-card'
import { useMailAccounts } from '@/components/layout/mail/mail-panel'
import OrganizationSwitcher from '@/components/layout/organization/organization-switcher'
import { SOON_BUTTON } from '@/data/sidebar-menu'
import { COMMUNITY } from '@/lib/constants/edition'

const WORKSPACE_ITEMS = [
  { title: 'Dashboard', icon: LayoutDashboard, url: '/dashboard' },
  { title: 'Account', icon: UserRound, url: '/account' },
  { title: 'Control Center', icon: SlidersHorizontal, url: '/settings' },
]

const SHORTCUT_ITEMS = [
  { title: 'Unified inbox', icon: Inbox, folder: 'inbox' },
  // The server has no filter for starred mail yet, so it has no folder to open.
  { title: 'Saved messages', icon: Bookmark, folder: undefined },
  { title: 'Spam & blocked', icon: ShieldAlert, folder: 'spam' },
] as const

/** Second panel of the sidebar-09 shell on the Dashboard and Account pages. */
export default function DashboardPanel() {
  const pathname = useLocation().pathname
  // The org-wide counts the shortcut rows carry, same source as the Mail panel.
  const { data: accounts } = useMailAccounts()
  const counts = {
    inbox: (accounts ?? []).reduce((sum, item) => sum + item.unread, 0),
    spam: (accounts ?? []).reduce((sum, item) => sum + item.spam, 0),
  }

  return (
    <Sidebar collapsible="none" className="hidden flex-1 md:flex">
      <SidebarHeader className="gap-3.5 p-4 pb-0">
        <OrganizationSwitcher />
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupLabel>Workspace</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {WORKSPACE_ITEMS.map((item) => (
                <SidebarMenuItem key={item.url}>
                  <SidebarMenuButton asChild isActive={pathname.startsWith(item.url)}>
                    <Link to={item.url}>
                      <item.icon />
                      <span>{item.title}</span>
                    </Link>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup>
          <SidebarGroupLabel>Shortcuts</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {SHORTCUT_ITEMS.map((item) =>
                item.folder ? (
                  <SidebarMenuItem key={item.title}>
                    <SidebarMenuButton asChild>
                      <Link to="/mail" search={{ folder: item.folder }}>
                        <item.icon />
                        <span>{item.title}</span>
                        {counts[item.folder] > 0 && (
                          <span className="bg-muted ml-auto rounded-[0.25rem] px-[0.3125rem] py-px font-mono text-[0.6875rem] font-semibold text-ink-3 tabular-nums">
                            {counts[item.folder] > 99 ? '99+' : counts[item.folder]}
                          </span>
                        )}
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ) : (
                  <SidebarMenuItem key={item.title}>
                    <SidebarMenuButton aria-disabled className={SOON_BUTTON}>
                      <item.icon />
                      <span>{item.title}</span>
                      <span className="bg-muted text-ink-3 ml-auto rounded-[0.25rem] px-[0.3125rem] py-px font-mono text-[0.6875rem] font-semibold">
                        Soon
                      </span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                )
              )}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        {/* The plain nav row back to Mail, pinned to the bottom of the body. */}
        <SidebarGroup className="mt-auto">
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton asChild>
                  <Link to="/mail">
                    <ArrowLeft />
                    <span>Open Mail</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      {!COMMUNITY && (
        <SidebarFooter className="gap-2 border-t p-2.5">
          <TokenUsageCard />
          <Link
            to="/settings/billing"
            className="hover:bg-accent flex items-center gap-[0.4375rem] rounded-lg border border-border bg-secondary px-2.5 py-2 text-[0.78125rem] font-semibold outline-none"
          >
            <Sparkles className="text-accent-ink size-3 shrink-0" aria-hidden />
            Upgrade to Pro
          </Link>
        </SidebarFooter>
      )}
    </Sidebar>
  )
}
