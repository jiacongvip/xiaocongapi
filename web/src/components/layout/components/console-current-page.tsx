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
import { useLocation } from '@tanstack/react-router'

import { checkIsActive } from '@/components/layout/lib/url-utils'
import type { NavItem } from '@/components/layout/types'
import { useSidebarData } from '@/hooks/use-sidebar-data'

function flattenItems(items: NavItem[]): NavItem[] {
  const result: NavItem[] = []
  for (const item of items) {
    result.push(item)
    if ('items' in item && item.items) {
      result.push(...item.items)
    }
  }
  return result
}

export function ConsoleCurrentPage() {
  const href = useLocation({ select: (location) => location.href })
  const { navGroups } = useSidebarData()
  const items = navGroups.flatMap((group) => flattenItems(group.items))
  const current =
    items.find((item) => item.url && checkIsActive(href, item)) ?? null

  if (!current) return null

  return (
    <p className='xc-current-page min-w-0 truncate' aria-current='page'>
      {current.title}
    </p>
  )
}
