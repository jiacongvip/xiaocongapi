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

export type PlatformDocsLink = {
  href: string
  external: boolean
}

/**
 * Resolve the public API docs link from system status.
 * Returns null when docs are not configured, so the UI can hide the control
 * instead of inventing a destination.
 */
export function getPlatformDocsLink(docsLink: unknown): PlatformDocsLink | null {
  if (typeof docsLink !== 'string') return null
  const href = docsLink.trim()
  if (!href) return null
  if (href.startsWith('https://') || href.startsWith('http://')) {
    return { href, external: true }
  }
  if (href.startsWith('/')) {
    return { href, external: false }
  }
  return null
}

export function getConsoleHref(isAuthenticated: boolean): '/dashboard' | '/sign-in' {
  return isAuthenticated ? '/dashboard' : '/sign-in'
}

export function getOpenPlatformHref(): '/' {
  return '/'
}

export function getApiKeysHref(): '/keys' {
  return '/keys'
}
