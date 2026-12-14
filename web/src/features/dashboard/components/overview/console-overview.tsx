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
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange } from '@/lib/time'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { useDashboardContentVisibility } from '../../hooks/use-status-data'
import { AnnouncementsPanel } from './announcements-panel'
import { FAQPanel } from './faq-panel'
import { UptimePanel } from './uptime-panel'

type UsageRangeId = '24h' | '7d' | '30d'
type UsageGranularity = 'hour' | 'day'

type UsageItem = {
  created_at?: number
  model_name?: string
  quota?: number
  count?: number
  token_used?: number
}

type UsageBucket = {
  label: string
  quota: number
  count: number
  tokens: number
  modelName?: string
}

const USAGE_RANGES: Array<{
  id: UsageRangeId
  labelKey: string
  days: number
  granularity: UsageGranularity
}> = [
  { id: '24h', labelKey: 'Last 24 hours', days: 1, granularity: 'hour' },
  { id: '7d', labelKey: 'Last 7 days', days: 7, granularity: 'day' },
  { id: '30d', labelKey: 'Last 30 days', days: 30, granularity: 'day' },
]

function bucketStart(timestamp: number, granularity: UsageGranularity) {
  const date = new Date(timestamp * 1000)
  if (granularity === 'hour') {
    date.setMinutes(0, 0, 0)
  } else {
    date.setHours(0, 0, 0, 0)
  }
  return date.getTime()
}

function bucketLabel(time: number, granularity: UsageGranularity) {
  const date = new Date(time)
  if (granularity === 'hour') {
    return `${date.getHours()}:00`
  }
  return `${date.getMonth() + 1}/${date.getDate()}`
}

function buildUsageSeries(items: UsageItem[], range: (typeof USAGE_RANGES)[number]) {
  const end = new Date()
  const start = new Date(end)
  if (range.granularity === 'hour') {
    start.setMinutes(0, 0, 0)
    start.setHours(end.getHours() - 23)
  } else {
    start.setHours(0, 0, 0, 0)
    start.setDate(end.getDate() - (range.days - 1))
  }

  const points = range.granularity === 'hour' ? 24 : range.days
  const buckets = new Map<number, UsageBucket>()
  for (let index = 0; index < points; index += 1) {
    const time = new Date(start)
    if (range.granularity === 'hour') {
      time.setHours(start.getHours() + index)
    } else {
      time.setDate(start.getDate() + index)
    }
    buckets.set(time.getTime(), {
      label: bucketLabel(time.getTime(), range.granularity),
      quota: 0,
      count: 0,
      tokens: 0,
    })
  }

  const models = new Map<string, number>()
  for (const item of items) {
    const quota = Number(item.quota) || 0
    const count = Number(item.count) || 0
    const tokens = Number(item.token_used) || 0
    const name = item.model_name?.trim()
    if (name) models.set(name, (models.get(name) ?? 0) + quota)
    const createdAt = Number(item.created_at) || 0
    if (!createdAt) continue
    const key = bucketStart(createdAt, range.granularity)
    const bucket = buckets.get(key)
    if (!bucket) continue
    bucket.quota += quota
    bucket.count += count
    bucket.tokens += tokens
    if (name && !bucket.modelName) bucket.modelName = name
  }

  const series = [...buckets.values()]
  const totals = series.reduce(
    (sum, item) => ({
      quota: sum.quota + item.quota,
      count: sum.count + item.count,
      tokens: sum.tokens + item.tokens,
    }),
    { quota: 0, count: 0, tokens: 0 }
  )
  const topModel = [...models.entries()].sort((a, b) => b[1] - a[1])[0]?.[0]

  return { series, totals, topModel }
}

function UsageChart({
  series,
  isEmpty,
}: {
  series: UsageBucket[]
  isEmpty: boolean
}) {
  const { t } = useTranslation()
  const peak = Math.max(...series.map((item) => item.quota), 0)
  const labelStep = series.length > 16 ? 4 : 1

  if (isEmpty) {
    return (
      <p className='text-muted-foreground text-sm'>{t('No usage in this period')}</p>
    )
  }

  return (
    <div className='xc-usage-chart' role='img' aria-label={t('Spend')}>
      <div className='xc-usage-bars'>
        {series.map((item, index) => (
          <div key={`${item.label}-${index}`} className='xc-usage-bar-col'>
            <div className='xc-usage-bar-track'>
              <div
                className='xc-usage-bar'
                style={{
                  height:
                    peak > 0
                      ? `${Math.max((item.quota / peak) * 100, item.quota > 0 ? 8 : 0)}%`
                      : '0%',
                }}
                title={`${item.label} ${formatQuota(item.quota)}`}
              />
            </div>
            <span>{index % labelStep === 0 ? item.label : ''}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function ConsoleOverview() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const visibility = useDashboardContentVisibility()
  const [rangeId, setRangeId] = useState<UsageRangeId>('30d')
  const selectedRange =
    USAGE_RANGES.find((item) => item.id === rangeId) ?? USAGE_RANGES[2]
  const timeRange = useMemo(
    () => computeTimeRange(selectedRange.days),
    [selectedRange.days]
  )

  const usageQuery = useQuery({
    queryKey: [
      'dashboard',
      'overview',
      'usage',
      selectedRange.id,
      timeRange.start_timestamp,
      timeRange.end_timestamp,
    ],
    queryFn: async () => {
      const result = await getUserQuotaDates({
        start_timestamp: timeRange.start_timestamp,
        end_timestamp: timeRange.end_timestamp,
        default_time: selectedRange.granularity,
      })
      return requireServerSuccess(result)
    },
  })

  const usageItems = usageQuery.data?.data ?? []
  const usage = useMemo(
    () => buildUsageSeries(usageItems, selectedRange),
    [usageItems, selectedRange]
  )
  const showServicePanels =
    visibility.announcements || visibility.faq || visibility.uptimeKuma
  const usageLoading =
    usageQuery.isPending ||
    (usageQuery.isFetching && (usageQuery.isError || !usageQuery.data))
  const usageFailed = usageQuery.isError && !usageQuery.isFetching

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Usage details')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t('Dates use GMT+8. Figures can lag by a few minutes.')}
      </SectionPageLayout.Description>
      <SectionPageLayout.Content>
        <div className='xc-usage mx-auto flex w-full max-w-5xl flex-col gap-4'>
          <section className='grid gap-4 md:grid-cols-2'>
            <article className='xc-usage-card'>
              <p className='text-muted-foreground text-sm'>{t('Recharge balance')}</p>
              <div className='mt-3 flex items-end justify-between gap-4'>
                <p className='text-3xl font-medium tracking-tight'>
                  {formatQuota(user?.quota ?? 0)}
                </p>
                <Button size='sm' render={<Link to='/wallet' />}>
                  {t('Top up')}
                </Button>
              </div>
            </article>
            <article className='xc-usage-card'>
              <p className='text-muted-foreground text-sm'>{t('Cumulative spend')}</p>
              <p className='mt-3 text-3xl font-medium tracking-tight'>
                {formatQuota(user?.used_quota ?? 0)}
              </p>
            </article>
          </section>

          <section className='xc-usage-card'>
            <div className='flex flex-wrap items-center justify-between gap-3'>
              <div className='xc-range-toggle' role='group' aria-label={t('Usage details')}>
                {USAGE_RANGES.map((item) => (
                  <button
                    key={item.id}
                    type='button'
                    className={cn(rangeId === item.id && 'is-active')}
                    aria-pressed={rangeId === item.id}
                    onClick={() => setRangeId(item.id)}
                  >
                    {t(item.labelKey)}
                  </button>
                ))}
              </div>
              <Button
                variant='outline'
                size='sm'
                render={
                  <Link to='/usage-logs/$section' params={{ section: 'common' }} />
                }
              >
                {t('View usage')}
              </Button>
            </div>

            {usageLoading ? (
              <div className='mt-5 space-y-3'>
                <Skeleton className='h-8 w-40' />
                <Skeleton className='h-40 w-full' />
              </div>
            ) : usageFailed ? (
              <div className='mt-5 flex flex-col items-start gap-3'>
                <p className='text-destructive text-sm'>
                  {t('Could not load usage summary')}
                </p>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => void usageQuery.refetch()}
                >
                  {t('Retry')}
                </Button>
              </div>
            ) : (
              <>
                <div className='mt-5 grid gap-3 sm:grid-cols-3'>
                  <article className='xc-usage-metric'>
                    <p>{t('Spend')}</p>
                    <strong>{formatQuota(usage.totals.quota)}</strong>
                  </article>
                  <article className='xc-usage-metric'>
                    <p>{t('API requests')}</p>
                    <strong>{formatNumber(usage.totals.count)}</strong>
                  </article>
                  <article className='xc-usage-metric'>
                    <p>{t('Tokens')}</p>
                    <strong>{formatNumber(usage.totals.tokens)}</strong>
                  </article>
                </div>
                <div className='mt-5'>
                  <UsageChart
                    series={usage.series}
                    isEmpty={usage.totals.count === 0 && usage.totals.quota === 0}
                  />
                  {usage.topModel ? (
                    <p className='text-muted-foreground mt-3 text-sm'>{usage.topModel}</p>
                  ) : null}
                </div>
              </>
            )}
          </section>

          {showServicePanels ? (
            <section className='space-y-4'>
              {visibility.announcements ? <AnnouncementsPanel /> : null}
              {visibility.faq ? <FAQPanel /> : null}
              {visibility.uptimeKuma ? <UptimePanel /> : null}
            </section>
          ) : null}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

export { ConsoleOverview as OverviewDashboard }
