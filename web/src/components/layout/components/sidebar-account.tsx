/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { ConfigDrawer } from '@/components/config-drawer'
import { LanguageSwitcher } from '@/components/language-switcher'
import { NotificationPopover } from '@/components/notification-popover'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { SidebarFooter } from '@/components/ui/sidebar'
import { useNotifications } from '@/hooks/use-notifications'
import { useUserDisplay } from '@/hooks/use-user-display'
import { useAuthStore } from '@/stores/auth-store'

export function SidebarAccount() {
  const notifications = useNotifications()
  const user = useAuthStore((state) => state.auth.user)
  const { displayName } = useUserDisplay(user)

  return (
    <SidebarFooter className='xc-sidebar-account'>
      <div className='xc-sidebar-account-row'>
        <ProfileDropdown
          menuAlign='start'
          menuSide='top'
          triggerClassName='size-8'
          avatarClassName='size-8'
        />
        <span className='xc-sidebar-account-name' title={displayName}>
          {displayName}
        </span>
        <div className='xc-sidebar-account-tools'>
          <NotificationPopover
            open={notifications.popoverOpen}
            onOpenChange={notifications.setPopoverOpen}
            unreadCount={notifications.unreadCount}
            activeTab={notifications.activeTab}
            onTabChange={notifications.setActiveTab}
            notice={notifications.notice}
            announcements={notifications.announcements}
            loading={notifications.loading}
          />
          <LanguageSwitcher />
          <ConfigDrawer />
        </div>
      </div>
    </SidebarFooter>
  )
}
