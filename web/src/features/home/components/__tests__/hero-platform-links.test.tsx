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

import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { fireEvent, render, screen } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { PLAYGROUND_DRAFT_KEY } from '@/lib/playground-draft'

const navigateMock = vi.fn()

vi.mock('@tanstack/react-router', async () => {
  const actual = await vi.importActual<typeof import('@tanstack/react-router')>(
    '@tanstack/react-router'
  )
  return {
    ...actual,
    useNavigate: () => navigateMock,
  }
})

const statusState: { docs_link?: string; system_name?: string } = {
  system_name: 'XiaoCong',
  docs_link: 'https://docs.example.com/api',
}

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: statusState,
    loading: false,
    error: null,
  }),
}))

vi.mock('@/hooks/use-system-config', () => ({
  useSystemConfig: () => ({
    systemName: 'XiaoCong',
    logo: '/logo.png',
    loading: false,
    logoLoaded: true,
  }),
}))

const { PlatformHome } = await import('../sections/platform-home')

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

async function renderHome(isAuthenticated: boolean) {
  const rootRoute = createRootRoute({
    component: () => <PlatformHome isAuthenticated={isAuthenticated} />,
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: rootRoute,
  })
  await router.load()
  return render(
    <I18nextProvider i18n={i18n}>
      <RouterProvider router={router} />
    </I18nextProvider>
  )
}

afterEach(() => {
  statusState.docs_link = 'https://docs.example.com/api'
  statusState.system_name = 'XiaoCong'
  navigateMock.mockReset()
  sessionStorage.removeItem(PLAYGROUND_DRAFT_KEY)
})

describe('platform marketing home', () => {
  test('uses a short original title, three capsules, and no marketing cards', async () => {
    const { container } = await renderHome(false)
    expect(
      screen.getByRole('heading', { level: 1, name: 'Start from here' })
    ).toBeTruthy()
    expect(container.querySelector('[data-testid=terminal-demo]')).toBeNull()
    expect(container.querySelector('.xc-composer')).toBeTruthy()
    expect(container.querySelector('.xc-home-announce')).toBeTruthy()
    expect(screen.queryByText(/issues keys for this platform only/i)).toBeNull()
    expect(screen.queryByText(/Learn more/i)).toBeNull()
    expect(screen.queryByText('探索未至之境')).toBeNull()
    expect(screen.queryByText(/Harness/i)).toBeNull()
    expect(screen.queryByText(/Get App/i)).toBeNull()

    const capsules = container.querySelectorAll('.xc-home-capsules a')
    expect(capsules).toHaveLength(3)
    expect(
      screen.getByRole('link', { name: /Try in the playground/ })
    ).toHaveAttribute('href', '/sign-in?redirect=%2Fplayground')
    expect(
      screen.getByRole('link', { name: 'API open platform' })
    ).toHaveAttribute('href', '/platform')
    expect(screen.getByRole('link', { name: /API Docs/ })).toHaveAttribute(
      'href',
      'https://docs.example.com/api'
    )
    expect(screen.queryByRole('link', { name: 'View console preview' })).toBeNull()
  })

  test('points playground and console at existing routes when signed in', async () => {
    statusState.docs_link = undefined
    await renderHome(true)
    expect(
      screen.getByRole('link', { name: /Try in the playground/ })
    ).toHaveAttribute('href', '/playground')
    expect(screen.getByRole('link', { name: 'Console' })).toHaveAttribute(
      'href',
      '/dashboard'
    )
    expect(screen.getByRole('link', { name: 'API open platform' })).toBeTruthy()
    expect(screen.queryByRole('link', { name: /API Docs/ })).toBeNull()
  })

  test('maps the third capsule to console when no docs link is configured', async () => {
    statusState.docs_link = undefined
    await renderHome(false)
    expect(screen.queryByRole('link', { name: /API Docs/ })).toBeNull()
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
      'href',
      '/sign-in'
    )
  })

  test('does not navigate or store a draft when the composer is submitted empty', async () => {
    await renderHome(false)
    fireEvent.submit(document.querySelector('.xc-composer') as HTMLFormElement)
    expect(navigateMock).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Continue in the playground' })
    ).toBeDisabled()
  })

  test('stores a non-secret prompt and continues to sign-in when submitted with text', async () => {
    await renderHome(false)
    const textarea = screen.getByPlaceholderText('Write a prompt and try it')
    fireEvent.change(textarea, { target: { value: '  list models  ' } })
    fireEvent.keyDown(textarea, { key: 'Enter', shiftKey: false })
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBe('list models')
    expect(navigateMock).toHaveBeenCalledWith({
      to: '/sign-in',
      search: { redirect: '/playground' },
    })
  })

  test('Shift+Enter does not submit the composer', async () => {
    await renderHome(true)
    const textarea = screen.getByPlaceholderText('Write a prompt and try it')
    fireEvent.change(textarea, { target: { value: 'keep going' } })
    fireEvent.keyDown(textarea, { key: 'Enter', shiftKey: true })
    expect(navigateMock).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
  })

  test('continues a non-empty prompt to the playground when signed in', async () => {
    await renderHome(true)
    const textarea = screen.getByPlaceholderText('Write a prompt and try it')
    fireEvent.change(textarea, { target: { value: 'hello' } })
    fireEvent.click(
      screen.getByRole('button', { name: 'Continue in the playground' })
    )
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBe('hello')
    expect(navigateMock).toHaveBeenCalledWith({ to: '/playground' })
  })

  test('does not submit while a Chinese IME composition is in progress', async () => {
    await renderHome(false)
    const textarea = screen.getByPlaceholderText('Write a prompt and try it')
    fireEvent.change(textarea, { target: { value: '你好' } })
    fireEvent.keyDown(textarea, {
      key: 'Enter',
      keyCode: 229,
      isComposing: true,
    })
    expect(navigateMock).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
  })

  test('does not store an API key shaped value as a playground draft', async () => {
    await renderHome(true)
    const textarea = screen.getByPlaceholderText('Write a prompt and try it')
    fireEvent.change(textarea, {
      target: { value: 'sk-abcdefghijklmnopqrstuvwxyz0123' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Continue in the playground' })
    )
    expect(sessionStorage.getItem(PLAYGROUND_DRAFT_KEY)).toBeNull()
    expect(navigateMock).toHaveBeenCalledWith({ to: '/playground' })
  })
})
