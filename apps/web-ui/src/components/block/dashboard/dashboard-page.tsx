import { SettingsPage } from '@/components/block/common/settings-card'
import { DashboardToolbar } from '@/components/block/dashboard/dashboard-toolbar'
import MailStats from '@/components/block/dashboard/mail-stats'
import { DashboardMailboxes, DashboardShortcuts } from '@/components/block/dashboard/mailbox-grid'
import { QuarantinedMail } from '@/components/block/dashboard/quarantined-mail'
import { RecentMessages } from '@/components/block/dashboard/recent-messages'

export default function DashboardPage() {
  return (
    <SettingsPage>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
        <DashboardToolbar />
        <MailStats />
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4 xl:grid-cols-[minmax(0,1fr)_22rem]">
          <div className="grid grid-cols-[minmax(0,1fr)] content-start gap-4">
            <RecentMessages />
            <QuarantinedMail />
          </div>
          <div className="grid grid-cols-[minmax(0,1fr)] content-start gap-4">
            <DashboardMailboxes />
            <DashboardShortcuts />
          </div>
        </div>
      </div>
    </SettingsPage>
  )
}
