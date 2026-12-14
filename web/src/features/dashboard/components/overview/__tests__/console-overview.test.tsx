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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { ConsoleOverview } from '../console-overview'

let client: QueryClient
let usageData: unknown[] | 'error' = []
let keyItems: Array<{ id: number; name: string; key: string; status: number }> =
  []

beforeEach(() => {
  window.localStorage.clear()
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'dashboard-user',
    display_name: 'Dashboard User',
    email: 'user@example.test',
    role: 1,
    quota: 1000000,
    used_quota: 1000,
    request_count: 4,
  })
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  usageData = []
  keyItems = []
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    const path = String(url)
    if (path.includes('/api/token/')) {
      return {
        data: {
          success: true,
          data: { items: keyItems, total: keyItems.length },
        },
      }
    }
    if (path.includes('/api/status')) {
      return {
        data: {
          data: {
            api_info_enabled: false,
            announcements_enabled: false,
            faq_enabled: false,
            uptime_kuma_enabled: false,
          },
        },
      }
    }
    if (path.includes('/api/user/models')) {
      return { data: { success: true, data: ['demo-model'] } }
    }
    if (path.includes('/api/data/self') || path.includes('/api/data')) {
      if (usageData === 'error') {
        return { data: { success: false, message: 'usage failed' } }
      }
      return { data: { success: true, data: usageData } }
    }
    throw new Error(`Unexpected dashboard request: ${url}`)
  })
})

afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  window.localStorage.clear()
})

async function renderOverview() {
  const router = createRouter({
    routeTree: createRootRoute({ component: ConsoleOverview }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('console overview', () => {
  it('shows balance, cumulative spend and an empty usage chart', async () => {
    await renderOverview()

    expect(
      await screen.findByRole('heading', { name: 'Usage details' })
    ).toBeVisible()
    expect(screen.getByText('Recharge balance')).toBeInTheDocument()
    expect(screen.getByText('Cumulative spend')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Top up' })).toHaveAttribute(
      'href',
      '/wallet'
    )
    expect(await screen.findByText('No usage in this period')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Last 30 days' })).toHaveClass(
      'is-active'
    )

    expect(screen.queryByText('Setup guide')).not.toBeInTheDocument()
    expect(screen.queryByText('Usage at a glance')).not.toBeInTheDocument()
    expect(screen.queryByText('gpt-4.1-mini')).not.toBeInTheDocument()
    expect(screen.queryByText('IP Restriction')).not.toBeInTheDocument()
    expect(document.querySelector('a[href="/playground"]')).toBeNull()
  })

  it('summarizes existing usage data and keeps the time range controls', async () => {
    usageData = [
      {
        created_at: Math.floor(Date.now() / 1000) - 3600,
        quota: 1200,
        count: 3,
        token_used: 40,
        model_name: 'demo-model',
      },
    ]
    await renderOverview()

    expect(await screen.findByText('demo-model')).toBeVisible()
    expect(screen.getByText('Spend')).toBeInTheDocument()
    expect(screen.getByText('API requests')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Last 24 hours' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Last 7 days' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Last 30 days' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'View usage' })).toHaveAttribute(
      'href',
      '/usage-logs/common'
    )
    expect(screen.queryByText('No usage in this period')).not.toBeInTheDocument()
  })

  it('shows a retry action when usage fails to load', async () => {
    usageData = 'error'
    await renderOverview()

    expect(await screen.findByText('Could not load usage summary')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeEnabled()
  })

  it('keeps the top-up action and does not link to the playground', async () => {
    keyItems = [{ id: 1, name: 'App key', key: 'masked', status: 1 }]
    await renderOverview()

    expect(await screen.findByRole('button', { name: 'Top up' })).toHaveAttribute(
      'href',
      '/wallet'
    )
    expect(document.querySelector('a[href="/playground"]')).toBeNull()
  })

  it('shows loading and then a retryable error for the usage summary', async () => {
    let rejectUsage: ((error: Error) => void) | undefined
    vi.mocked(api.get).mockImplementation(async (url) => {
      const path = String(url)
      if (path.includes('/api/token/')) {
        return {
          data: { success: true, data: { items: [], total: 0 } },
        }
      }
      if (path.includes('/api/status')) {
        return {
          data: {
            data: {
              api_info_enabled: false,
              announcements_enabled: false,
              faq_enabled: false,
              uptime_kuma_enabled: false,
            },
          },
        }
      }
      if (path.includes('/api/user/models')) {
        return { data: { success: true, data: [] } }
      }
      if (path.includes('/api/data')) {
        return await new Promise((_resolve, reject) => {
          rejectUsage = reject
        })
      }
      throw new Error(`Unexpected dashboard request: ${url}`)
    })

    await renderOverview()
    expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(
      0
    )
    rejectUsage?.(new Error('usage failed'))
    expect(await screen.findByText('Could not load usage summary')).toBeVisible()
    expect(screen.queryByText('No usage in this period')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeEnabled()
  })

  it('switches the usage range without inventing metrics', async () => {
    usageData = []
    await renderOverview()
    await screen.findByText('No usage in this period')
    const range24h = screen.getByRole('button', { name: 'Last 24 hours' })
    await userEvent.click(range24h)
    await waitFor(() => {
      expect(range24h).toHaveClass('is-active')
    })
    expect(screen.queryByText('revenue')).not.toBeInTheDocument()
    expect(screen.queryByText('growth')).not.toBeInTheDocument()
  })
})
