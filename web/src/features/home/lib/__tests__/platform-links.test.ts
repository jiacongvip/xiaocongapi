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

import {
  getApiKeysHref,
  getConsoleHref,
  getOpenPlatformHref,
  getPlatformDocsLink,
} from '../platform-links'

describe('getPlatformDocsLink', () => {
  test('returns null when docs are not configured', () => {
    expect(getPlatformDocsLink(undefined)).toBeNull()
    expect(getPlatformDocsLink(null)).toBeNull()
    expect(getPlatformDocsLink('')).toBeNull()
    expect(getPlatformDocsLink('   ')).toBeNull()
    expect(getPlatformDocsLink(123)).toBeNull()
    expect(getPlatformDocsLink('javascript:alert(1)')).toBeNull()
    expect(getPlatformDocsLink('docs.example.com')).toBeNull()
  })

  test('accepts absolute http(s) URLs as external links', () => {
    expect(getPlatformDocsLink('https://docs.example.com/api')).toEqual({
      href: 'https://docs.example.com/api',
      external: true,
    })
    expect(getPlatformDocsLink(' http://docs.example.com ')).toEqual({
      href: 'http://docs.example.com',
      external: true,
    })
  })

  test('accepts site-relative paths as internal links', () => {
    expect(getPlatformDocsLink('/about')).toEqual({
      href: '/about',
      external: false,
    })
  })
})

describe('platform entry hrefs', () => {
  test('open platform always points at the public home page', () => {
    expect(getOpenPlatformHref()).toBe('/')
  })

  test('console points at the dashboard when signed in, otherwise sign-in', () => {
    expect(getConsoleHref(true)).toBe('/dashboard')
    expect(getConsoleHref(false)).toBe('/sign-in')
  })

  test('API keys entry points at the existing keys console', () => {
    expect(getApiKeysHref()).toBe('/keys')
  })
})
