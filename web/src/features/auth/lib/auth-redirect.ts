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
import type { AuthUser } from '@/stores/auth-store'

const allowedRedirectProtocols = new Set(['http:', 'https:'])
const loopbackHosts = new Set(['127.0.0.1', 'localhost', '::1'])
const desktopAuthPathPattern =
  /^\/digital-human-studio\/auth\/(authorize|authorized)\/?$/

export type AuthRedirectTarget = {
  href: string
  mode: 'internal' | 'external'
}

function isLoopbackHostname(hostname: string): boolean {
  return loopbackHosts.has(hostname.toLowerCase().replace(/^\[|\]$/g, ''))
}

function isDesktopAuthPath(pathname: string): boolean {
  return desktopAuthPathPattern.test(pathname.replace(/\/+$/, '') || '/')
}

export function getSavedLanguage(user: AuthUser): string | undefined {
  if (typeof user.language === 'string') {
    return user.language
  }

  if (user.setting && typeof user.setting === 'object') {
    return typeof user.setting.language === 'string'
      ? user.setting.language
      : undefined
  }

  if (typeof user.setting !== 'string') {
    return undefined
  }

  try {
    const setting = JSON.parse(user.setting) as { language?: unknown }
    return typeof setting.language === 'string' ? setting.language : undefined
  } catch {
    return undefined
  }
}

export function resolveAuthRedirect(
  value: unknown,
  origin: string
): AuthRedirectTarget | null {
  if (typeof value !== 'string') return null

  const target = value.trim()
  if (!target || target.includes('\\') || target.startsWith('//')) return null

  let trustedOrigin: URL
  try {
    trustedOrigin = new URL(origin)
  } catch {
    return null
  }
  if (!allowedRedirectProtocols.has(trustedOrigin.protocol)) return null

  let redirectURL: URL
  try {
    redirectURL = target.startsWith('/')
      ? new URL(target, trustedOrigin.origin)
      : new URL(target)
  } catch {
    return null
  }

  if (
    !allowedRedirectProtocols.has(redirectURL.protocol) ||
    redirectURL.username ||
    redirectURL.password
  ) {
    return null
  }

  if (redirectURL.origin === trustedOrigin.origin) {
    return {
      href: `${redirectURL.pathname}${redirectURL.search}${redirectURL.hash}`,
      mode: 'internal',
    }
  }

  // The desktop workbench stays on this machine. The API console may be the
  // public HTTPS site, and it is allowed to return only to the local authorize
  // pages, not to any other loopback path.
  if (
    isLoopbackHostname(redirectURL.hostname) &&
    isDesktopAuthPath(redirectURL.pathname)
  ) {
    return {
      href: `${redirectURL.origin}${redirectURL.pathname}${redirectURL.search}${redirectURL.hash}`,
      mode: 'external',
    }
  }

  return null
}

export function sanitizeAuthRedirect(
  value: unknown,
  origin: string
): string | null {
  const target = resolveAuthRedirect(value, origin)
  return target?.mode === 'internal' ? target.href : null
}

export function inferDesktopAuthRedirect(): AuthRedirectTarget | null {
  if (typeof window === 'undefined' || window.name !== 'dsh-newapi-login') {
    return null
  }

  const candidates: string[] = []
  if (document.referrer) {
    try {
      const referrer = new URL(document.referrer)
      if (isLoopbackHostname(referrer.hostname)) {
        const authorize = new URL(
          '/digital-human-studio/auth/authorize',
          referrer.origin
        )
        authorize.searchParams.set('return', `${referrer.origin}/`)
        authorize.searchParams.set('auto', '1')
        candidates.push(authorize.toString())
      }
    } catch {
      // Referrer may be opaque; fall through to the local Honey origin.
    }
  }

  const fallback = new URL(
    '/digital-human-studio/auth/authorize',
    'http://127.0.0.1:3080'
  )
  fallback.searchParams.set('return', 'http://127.0.0.1:3080/')
  fallback.searchParams.set('auto', '1')
  candidates.push(fallback.toString())

  for (const candidate of candidates) {
    const resolved = resolveAuthRedirect(candidate, window.location.origin)
    if (resolved) return resolved
  }
  return null
}

/** Carry the fresh access token back to the local desktop authorize page. */
export function desktopClaimRedirect(
  target: AuthRedirectTarget,
  claim: { accessToken: string; userId: number; username: string }
): AuthRedirectTarget {
  if (target.mode !== 'external') return target
  let url: URL
  try {
    url = new URL(target.href)
  } catch {
    return target
  }
  if (!isLoopbackHostname(url.hostname) || !isDesktopAuthPath(url.pathname)) {
    return target
  }
  const hash = new URLSearchParams()
  hash.set('dsh_access_token', claim.accessToken)
  hash.set('dsh_user_id', String(claim.userId))
  hash.set('dsh_username', claim.username)
  url.hash = hash.toString()
  return { ...target, href: url.toString() }
}

export function resolvePostLoginRedirect(
  value: unknown,
  origin: string
): AuthRedirectTarget {
  return (
    resolveAuthRedirect(value, origin) ??
    inferDesktopAuthRedirect() ?? { href: '/dashboard', mode: 'internal' }
  )
}

export function followAuthRedirect(
  target: AuthRedirectTarget,
  navigate: (opts: { href: string; replace: boolean }) => unknown
): void {
  if (target.mode === 'external') {
    window.location.replace(target.href)
    return
  }
  void navigate({ href: target.href, replace: true })
}
