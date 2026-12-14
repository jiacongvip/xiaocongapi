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
import { useEffect } from 'react'
import { render, screen, waitFor } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, describe, expect, test } from 'vitest'

import { api } from '@/lib/api'

import type { CreatedApiKeyResult } from '../../types'
import { ApiKeysCreatedDialog } from '../api-keys-created-dialog'
import { ApiKeysProvider, useApiKeys } from '../api-keys-provider'

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

type ApiMethod = (url: string, data?: unknown) => Promise<{ data: unknown }>
const apiClient = api as unknown as { post: ApiMethod }
const originalPost = apiClient.post

function Harness(props: { keys: CreatedApiKeyResult[] }) {
  const { setCreatedKeys, setOpen } = useApiKeys()
  useEffect(() => {
    setCreatedKeys(props.keys)
    setOpen('created')
  }, [props.keys, setCreatedKeys, setOpen])
  return <ApiKeysCreatedDialog />
}

function renderDialog(keys: CreatedApiKeyResult[]) {
  return render(
    <I18nextProvider i18n={i18n}>
      <ApiKeysProvider>
        <Harness keys={keys} />
      </ApiKeysProvider>
    </I18nextProvider>
  )
}

afterEach(() => {
  apiClient.post = originalPost
})

describe('API keys created dialog', () => {
  test('copies a revealed key from the existing token endpoint and shows a security warning', async () => {
    const posts: string[] = []
    apiClient.post = async (url) => {
      posts.push(url)
      expect(url).toBe('/api/token/42/key')
      return { data: { success: true, data: { key: 'mock-secret-value' } } }
    }

    renderDialog([{ id: 42, name: 'billing-worker' }])

    expect(
      screen.getByText(
        'Do not share this API key or expose it in browser or other client-side code. If it may have leaked, disable or delete it in the API Keys list and create a new one.'
      )
    ).toBeTruthy()

    await waitFor(() => {
      expect(
        screen.getByDisplayValue('sk-mock-secret-value')
      ).toBeInTheDocument()
    })
    expect(posts).toEqual(['/api/token/42/key'])
    expect(screen.getByRole('button', { name: 'Copy API key' })).toBeTruthy()
  })

  test('does not request a real key when the create response has no id', () => {
    const posts: string[] = []
    apiClient.post = async (url) => {
      posts.push(url)
      throw new Error(`Unexpected POST ${url}`)
    }

    renderDialog([{ name: 'unnamed' }])

    expect(
      screen.getByText(
        'The new API key is now in your list. You can copy it from the API Keys page.'
      )
    ).toBeTruthy()
    expect(posts).toEqual([])
    expect(screen.queryByDisplayValue(/sk-/)).toBeNull()
  })
})
