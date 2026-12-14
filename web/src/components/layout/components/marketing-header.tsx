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

import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { Skeleton } from '@/components/ui/skeleton'
import { getPlatformDocsLink } from '@/features/home/lib/platform-links'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import { useAuthStore } from '@/stores/auth-store'
import { cn } from '@/lib/utils'

import { HeaderLogo } from './header-logo'

type MarketingHeaderProps = {
  tone?: 'light' | 'dark'
  variant?: 'default' | 'home'
}

export function MarketingHeader({
  tone = 'light',
  variant = 'default',
}: MarketingHeaderProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName, logo, loading, logoLoaded } = useSystemConfig()
  const isAuthenticated = !!useAuthStore((s) => s.auth.user)
  const brandName = systemName || status?.system_name || DEFAULT_SYSTEM_NAME
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const isDark = tone === 'dark'
  const isHome = variant === 'home'

  return (
    <header className='xc-marketing-header'>
      <div className='xc-marketing-header-inner'>
        <Link to='/' className='xc-marketing-brand-link'>
          <div className='size-7 shrink-0'>
            {loading ? (
              <Skeleton className='size-full rounded-md' />
            ) : (
              <HeaderLogo
                src={logo}
                loading={loading}
                logoLoaded={logoLoaded}
                className='size-full rounded-md object-contain'
              />
            )}
          </div>
          <span
            className={cn(
              'xc-marketing-brand',
              isDark ? 'text-white' : 'text-slate-800'
            )}
          >
            {brandName}
          </span>
        </Link>

        <div
          className={cn(
            'flex min-w-0 items-center text-sm',
            isHome ? 'xc-marketing-header-actions' : 'gap-3'
          )}
        >
          {isHome ? (
            <Link
              to={isAuthenticated ? '/dashboard' : '/sign-in'}
              className={cn(
                'xc-marketing-header-action',
                isDark ? 'text-white/85 hover:text-white' : undefined
              )}
            >
              {isAuthenticated ? t('Console') : t('Sign in')}
            </Link>
          ) : (
            <>
              <Link
                to='/platform'
                className={cn(
                  'hidden px-2 py-1 sm:inline',
                  isDark ? 'text-white/85 hover:text-white' : 'text-slate-600 hover:text-slate-900'
                )}
              >
                {t('API Platform')}
              </Link>
              {docsLink ? (
                <a
                  href={docsLink.href}
                  target={docsLink.external ? '_blank' : undefined}
                  rel={docsLink.external ? 'noopener noreferrer' : undefined}
                  className={cn(
                    'hidden px-2 py-1 sm:inline',
                    isDark ? 'text-white/85 hover:text-white' : 'text-slate-600 hover:text-slate-900'
                  )}
                >
                  {t('API Docs')}
                </a>
              ) : null}
              <Link
                to={isAuthenticated ? '/dashboard' : '/sign-in'}
                className={cn(
                  'px-2 py-1',
                  isDark ? 'text-white/85 hover:text-white' : 'text-slate-600 hover:text-slate-900'
                )}
              >
                {isAuthenticated ? t('Console') : t('Sign in')}
              </Link>
            </>
          )}
          <LanguageSwitcher variant={isHome ? 'zh-en' : 'dropdown'} />
        </div>
      </div>
    </header>
  )
}
