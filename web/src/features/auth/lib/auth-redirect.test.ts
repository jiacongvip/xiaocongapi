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
import { describe, expect, test } from 'vitest'

import type { AuthUser } from '@/stores/auth-store'

import {
  desktopClaimRedirect,
  getSavedLanguage,
  resolveAuthRedirect,
  sanitizeAuthRedirect,
} from './auth-redirect'

const origin = 'https://dashboard.example.com'

describe('authentication redirect validation', () => {
  test('preserves safe internal paths, search parameters, and fragments', () => {
    expect(sanitizeAuthRedirect('/console?tab=usage#recent', origin)).toBe(
      '/console?tab=usage#recent'
    )
    expect(
      sanitizeAuthRedirect(
        'https://dashboard.example.com/dashboard?tab=quota#daily',
        origin
      )
    ).toBe('/dashboard?tab=quota#daily')
  })

  test('rejects external and ambiguously parsed redirect targets', () => {
    const unsafeTargets: unknown[] = [
      undefined,
      '',
      'dashboard',
      '//attacker.example/path',
      'https://attacker.example/path',
      'javascript:alert(1)',
      '/\\attacker.example/path',
      'https:\\attacker.example/path',
    ]

    for (const target of unsafeTargets) {
      expect(sanitizeAuthRedirect(target, origin)).toBe(null)
    }
  })

  test('rejects invalid or non-HTTP application origins', () => {
    expect(sanitizeAuthRedirect('/dashboard', 'not-an-origin')).toBe(null)
    expect(sanitizeAuthRedirect('/dashboard', 'file:///tmp/app')).toBe(null)
  })
})

describe('desktop Honey authorization return', () => {
  const origin = 'http://127.0.0.1:3000'
  const honeyAuthorize =
    'http://127.0.0.1:3080/digital-human-studio/auth/authorize?return=http%3A%2F%2F127.0.0.1%3A3080%2F&auto=1'

  test('allows loopback Honey authorize and authorized callbacks', () => {
    expect(resolveAuthRedirect(honeyAuthorize, origin)).toEqual({
      href: honeyAuthorize,
      mode: 'external',
    })
    expect(
      resolveAuthRedirect(
        'http://localhost:3080/digital-human-studio/auth/authorized',
        origin
      )
    ).toEqual({
      href: 'http://localhost:3080/digital-human-studio/auth/authorized',
      mode: 'external',
    })
  })

  test('does not treat Honey callbacks as in-app paths', () => {
    expect(sanitizeAuthRedirect(honeyAuthorize, origin)).toBe(null)
  })

  test('allows the public API console to return to the local desktop', () => {
    expect(
      resolveAuthRedirect(honeyAuthorize, 'https://xiaocongapi.azheteng.cn')
    ).toEqual({
      href: honeyAuthorize,
      mode: 'external',
    })
    const withClaim = desktopClaimRedirect(
      {
        href: honeyAuthorize,
        mode: 'external',
      },
      { accessToken: 'access-token', userId: 2, username: 'admin' }
    )
    const claimed = new URL(withClaim.href)
    expect(claimed.hash).toContain('dsh_access_token=access-token')
    expect(claimed.hash).toContain('dsh_user_id=2')
    expect(claimed.search).toBe(new URL(honeyAuthorize).search)
  })

  test('rejects non-loopback and non-auth Honey-looking targets', () => {
    const unsafeTargets = [
      'http://example.com/digital-human-studio/auth/authorize',
      'http://127.0.0.1:3080/dashboard',
      'http://127.0.0.1:3080/digital-human-studio/auth/authorize/../../evil',
      'http://evil@127.0.0.1:3080/digital-human-studio/auth/authorize',
    ]

    for (const target of unsafeTargets) {
      expect(resolveAuthRedirect(target, origin)).toBe(null)
    }
  })
})

describe('saved authentication language', () => {
  const user: AuthUser = { id: 1, username: 'user', role: 1 }

  test('prefers the explicit user language', () => {
    expect(
      getSavedLanguage({
        ...user,
        language: 'ja',
        setting: { language: 'fr' },
      })
    ).toBe('ja')
  })

  test('reads object and JSON string settings', () => {
    expect(getSavedLanguage({ ...user, setting: { language: 'fr' } })).toBe(
      'fr'
    )
    expect(getSavedLanguage({ ...user, setting: '{"language":"ru"}' })).toBe(
      'ru'
    )
  })

  test('ignores malformed and non-string setting languages', () => {
    expect(getSavedLanguage({ ...user, setting: '{' })).toBe(undefined)
    expect(getSavedLanguage({ ...user, setting: { language: 123 } })).toBe(
      undefined
    )
  })
})
