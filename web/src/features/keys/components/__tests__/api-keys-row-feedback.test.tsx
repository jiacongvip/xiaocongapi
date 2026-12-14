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

import type { Row } from '@tanstack/react-table'
import { useEffect } from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { toast } from 'sonner'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { copyToClipboard } from '@/lib/copy-to-clipboard'

import { updateApiKeyStatus } from '../../api'
import { API_KEY_STATUS } from '../../constants'
import { apiKeySchema, type ApiKey } from '../../types'
import { ApiKeyCell } from '../api-keys-cells'
import { ApiKeysDeleteDialog } from '../api-keys-delete-dialog'
import { DataTableRowActions } from '../data-table-row-actions'

vi.mock('@/lib/copy-to-clipboard', () => ({
  copyToClipboard: vi.fn(),
}))

vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

vi.mock('../../api', async () => {
  const actual = await vi.importActual<typeof import('../../api')>('../../api')
  return {
    ...actual,
    updateApiKeyStatus: vi.fn(),
    deleteApiKey: vi.fn(),
  }
})

vi.mock('@/features/chat/hooks/use-chat-presets', () => ({
  useChatPresets: () => ({ chatPresets: [], serverAddress: 'http://localhost' }),
}))

const resolveRealKey = vi.fn()
const markKeyCopied = vi.fn()
const triggerRefresh = vi.fn()

vi.mock('../api-keys-provider', async () => {
  const actual = await vi.importActual<typeof import('../api-keys-provider')>(
    '../api-keys-provider'
  )
  return {
    ...actual,
    useApiKeys: vi.fn(),
  }
})

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

const apiKey: ApiKey = apiKeySchema.parse({
  id: 7,
  name: 'production',
  key: 'demo********1234',
  status: API_KEY_STATUS.ENABLED,
  remain_quota: 40_000_000,
  used_quota: 60_000_000,
  unlimited_quota: false,
  expired_time: -1,
  created_time: 0,
  accessed_time: 0,
  group: 'default',
  model_limits_enabled: false,
})

const { useApiKeys: useApiKeysMock } = await import('../api-keys-provider')
const mockedUseApiKeys = vi.mocked(useApiKeysMock)
const mockedCopy = vi.mocked(copyToClipboard)
const { deleteApiKey } = await import('../../api')
const mockedDelete = vi.mocked(deleteApiKey)
const mockedToggle = vi.mocked(updateApiKeyStatus)

function stubProvider(overrides?: Record<string, unknown>) {
  mockedUseApiKeys.mockReturnValue({
    open: null,
    setOpen: vi.fn(),
    currentRow: apiKey,
    setCurrentRow: vi.fn(),
    triggerRefresh,
    setResolvedKey: vi.fn(),
    resolveRealKey,
    resolveRealKeysBatch: vi.fn(),
    resolvedKeys: {},
    loadingKeys: {},
    copiedKeyId: null,
    markKeyCopied,
    createdKeys: [],
    setCreatedKeys: vi.fn(),
    ...overrides,
  } as never)
}

afterEach(() => {
  vi.clearAllMocks()
})

describe('API key copy feedback', () => {
  test('exposes an accessible copy name and toasts failure without the secret', async () => {
    const secret = 'sk-abcdefghijklmnopqrstuvwxyz0123'
    resolveRealKey.mockResolvedValue(secret)
    mockedCopy.mockResolvedValue(false)
    stubProvider()

    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyCell apiKey={apiKey} />
      </I18nextProvider>
    )

    const copyButton = screen.getByRole('button', { name: 'Copy API key' })
    await userEvent.click(copyButton)

    await waitFor(() => {
      expect(toast.error).toHaveBeenCalledWith('Failed to copy')
    })
    const errorArg = vi.mocked(toast.error).mock.calls[0]?.[0]
    expect(String(errorArg)).not.toContain(secret)
    expect(markKeyCopied).not.toHaveBeenCalled()
  })

  test('marks the key copied after a successful copy', async () => {
    resolveRealKey.mockResolvedValue('sk-abcdefghijklmnopqrstuvwxyz0123')
    mockedCopy.mockResolvedValue(true)
    stubProvider()

    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyCell apiKey={apiKey} />
      </I18nextProvider>
    )

    await userEvent.click(screen.getByRole('button', { name: 'Copy API key' }))
    await waitFor(() => {
      expect(markKeyCopied).toHaveBeenCalledWith(7)
    })
    expect(toast.error).not.toHaveBeenCalled()
  })
})

describe('API key status toggle', () => {
  test('does not send a second enable/disable request while the row is pending', async () => {
    let release: (value: { success: boolean }) => void = () => {}
    mockedToggle.mockImplementation(
      () =>
        new Promise((resolve) => {
          release = resolve
        })
    )
    stubProvider()

    render(
      <I18nextProvider i18n={i18n}>
        <DataTableRowActions row={{ original: apiKey } as Row<ApiKey>} />
      </I18nextProvider>
    )

    const toggle = screen.getByRole('button', { name: 'Disable' })
    await userEvent.click(toggle)
    await userEvent.click(toggle)
    fireEvent.click(toggle)
    expect(mockedToggle).toHaveBeenCalledTimes(1)
    release({ success: true })
    await waitFor(() => {
      expect(triggerRefresh).toHaveBeenCalled()
    })
  })
})

describe('API key delete confirmation', () => {
  test('names the key and cancel does not delete it', async () => {
    mockedDelete.mockResolvedValue({ success: true })

    const { ApiKeysProvider: RealProvider, useApiKeys: RealUse } =
      await vi.importActual<typeof import('../api-keys-provider')>(
        '../api-keys-provider'
      )
    mockedUseApiKeys.mockImplementation(RealUse)

    function Harness() {
      const { setCurrentRow, setOpen } = RealUse()
      useEffect(() => {
        setCurrentRow(apiKey)
        setOpen('delete')
      }, [setCurrentRow, setOpen])
      return <ApiKeysDeleteDialog />
    }

    render(
      <I18nextProvider i18n={i18n}>
        <RealProvider>
          <Harness />
        </RealProvider>
      </I18nextProvider>
    )

    expect(
      screen.getByText(
        'This will permanently delete the API key "production". This action cannot be undone.'
      )
    ).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(mockedDelete).not.toHaveBeenCalled()
    await waitFor(() => {
      expect(
        screen.queryByText(
          'This will permanently delete the API key "production". This action cannot be undone.'
        )
      ).toBeNull()
    })
  })
})
