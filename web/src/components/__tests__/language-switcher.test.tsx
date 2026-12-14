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

import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, test, vi } from 'vitest'

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (selector: (state: { auth: { user: null } }) => unknown) =>
    selector({ auth: { user: null } }),
}))

vi.mock('@/lib/api', () => ({
  api: { put: vi.fn() },
}))

const { LanguageSwitcher } = await import('../language-switcher')

async function renderSwitcher(lng: string) {
  const i18n = createInstance()
  await i18n.use(initReactI18next).init({
    lng,
    resources: {
      en: { translation: {} },
      zhCN: { translation: {} },
      ja: { translation: {} },
    },
  })
  const view = render(
    <I18nextProvider i18n={i18n}>
      <LanguageSwitcher variant='zh-en' />
    </I18nextProvider>
  )
  return { ...view, i18n }
}

describe('homepage language capsule', () => {
  test('shows a 中文/EN capsule and marks 中文 as pressed for Chinese', async () => {
    await renderSwitcher('zhCN')
    expect(screen.getByRole('button', { name: '中文' })).toHaveAttribute(
      'aria-pressed',
      'true'
    )
    expect(screen.getByRole('button', { name: 'EN' })).toHaveAttribute(
      'aria-pressed',
      'false'
    )
    expect(screen.queryByRole('button', { name: 'Change language' })).toBeNull()
  })

  test('switches from English to Simplified Chinese', async () => {
    const user = userEvent.setup()
    const { i18n } = await renderSwitcher('en')
    expect(screen.getByRole('button', { name: 'EN' })).toHaveAttribute(
      'aria-pressed',
      'true'
    )
    await user.click(screen.getByRole('button', { name: '中文' }))
    expect(i18n.language).toBe('zhCN')
  })

  test('keeps other languages reachable when the current language is not 中文 or EN', async () => {
    await renderSwitcher('ja')
    expect(screen.getByRole('button', { name: '中文' })).toHaveAttribute(
      'aria-pressed',
      'false'
    )
    expect(screen.getByRole('button', { name: 'EN' })).toHaveAttribute(
      'aria-pressed',
      'false'
    )
    expect(screen.getByRole('button', { name: 'Change language' })).toBeTruthy()
  })
})
