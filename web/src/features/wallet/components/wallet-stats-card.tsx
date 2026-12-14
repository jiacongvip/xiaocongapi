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
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { formatNumber, formatQuota } from '@/lib/format'

import type { UserWalletData } from '../types'

interface WalletStatsCardProps {
  user: UserWalletData | null
  loading?: boolean
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t } = useTranslation()
  if (props.loading) {
    return (
      <div className='grid gap-4 md:grid-cols-3'>
        {['balance', 'usage', 'requests'].map((key) => (
          <div key={key} className='xc-usage-card'>
            <Skeleton className='h-4 w-24' />
            <Skeleton className='mt-3 h-8 w-32' />
          </div>
        ))}
      </div>
    )
  }

  const stats = [
    {
      label: t('Recharge balance'),
      value: formatQuota(props.user?.quota ?? 0),
    },
    {
      label: t('Cumulative spend'),
      value: formatQuota(props.user?.used_quota ?? 0),
    },
    {
      label: t('API requests'),
      value: formatNumber(props.user?.request_count ?? 0),
    },
  ]

  return (
    <div className='grid gap-4 md:grid-cols-3'>
      {stats.map((item) => (
        <article key={item.label} className='xc-usage-card'>
          <p className='text-muted-foreground text-sm'>{item.label}</p>
          <p className='mt-3 text-3xl font-medium tracking-tight'>{item.value}</p>
        </article>
      ))}
    </div>
  )
}
