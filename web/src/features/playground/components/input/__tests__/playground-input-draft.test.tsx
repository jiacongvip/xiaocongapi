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

import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { PLAYGROUND_DRAFT_KEY } from '@/lib/playground-draft'

import type { ParameterEnabled, PlaygroundConfig } from '../../../types'

const { PlaygroundInput } = await import('../playground-input')

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

const config: PlaygroundConfig = {
  model: 'demo',
  group: 'default',
  temperature: 1,
  top_p: 1,
  max_tokens: 256,
  frequency_penalty: 0,
  presence_penalty: 0,
  seed: null,
  stream: true,
}

const parameterEnabled: ParameterEnabled = {
  temperature: true,
  top_p: true,
  max_tokens: true,
  frequency_penalty: false,
  presence_penalty: false,
  seed: false,
}

function renderInput(onSubmit = vi.fn()) {
  return {
    onSubmit,
    ...render(
      <I18nextProvider i18n={i18n}>
        <PlaygroundInput
          config={config}
          onSubmit={onSubmit}
          models={[{ label: 'Demo', value: 'demo' }]}
          modelValue='demo'
          onModelChange={vi.fn()}
          groups={[{ label: 'default', value: 'default', ratio: 1 }]}
          groupValue='default'
          onGroupChange={vi.fn()}
          onConfigChange={vi.fn()}
          onParameterEnabledChange={vi.fn()}
          parameterEnabled={parameterEnabled}
        />
      </I18nextProvider>
    ),
  }
}

afterEach(() => {
  sessionStorage.removeItem(PLAYGROUND_DRAFT_KEY)
})

describe('playground input homepage draft', () => {
  test('fills the input from a stored draft without auto-submitting', async () => {
    sessionStorage.setItem(PLAYGROUND_DRAFT_KEY, '  draft from home  ')
    const { onSubmit } = renderInput()
    expect(await screen.findByDisplayValue('draft from home')).toBeTruthy()
    expect(onSubmit).not.toHaveBeenCalled()
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0))
    })
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
  })

  test('lets the user edit a filled draft without auto-submitting', async () => {
    sessionStorage.setItem(PLAYGROUND_DRAFT_KEY, 'from home')
    const { onSubmit } = renderInput()
    const textarea = await screen.findByDisplayValue('from home')
    await userEvent.type(textarea, ' and more')
    expect(textarea).toHaveValue('from home and more')
    expect(onSubmit).not.toHaveBeenCalled()
  })

  test('a remount after the draft was consumed does not restore it', async () => {
    sessionStorage.setItem(PLAYGROUND_DRAFT_KEY, 'only once')
    const first = renderInput()
    expect(await screen.findByDisplayValue('only once')).toBeTruthy()
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0))
    })
    first.unmount()
    renderInput()
    const textarea = screen.getByRole('textbox')
    expect(textarea).toHaveValue('')
  })
})
