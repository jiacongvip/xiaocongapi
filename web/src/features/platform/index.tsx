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

import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { MarketingHeader } from '@/components/layout/components/marketing-header'
import { getPlatformDocsLink } from '@/features/home/lib/platform-links'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import { api } from '@/lib/api'
import { IS_UI_PREVIEW } from '@ui-preview-runtime'
import { useAuthStore } from '@/stores/auth-store'

function useOwnModelNames(isAuthenticated: boolean) {
  return useQuery({
    queryKey: ['platform-own-models', isAuthenticated, IS_UI_PREVIEW],
    queryFn: async () => {
      if (!isAuthenticated) {
        return IS_UI_PREVIEW ? ['demo-model（示例，非真实）'] : []
      }
      const res = await api.get('/api/user/models')
      const data = res.data?.data ?? res.data
      if (Array.isArray(data)) {
        return data
          .map((item) => (typeof item === 'string' ? item : item?.id || item?.name || ''))
          .filter(Boolean)
      }
      return []
    },
  })
}

export function PlatformIntro() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName } = useSystemConfig()
  const isAuthenticated = !!useAuthStore((s) => s.auth.user)
  const brandName = systemName || status?.system_name || DEFAULT_SYSTEM_NAME
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const { data: models = [], isLoading } = useOwnModelNames(isAuthenticated)

  return (
    <div className='xc-platform flex min-h-svh flex-col'>
      <MarketingHeader tone='dark' />
      <section className='xc-platform-hero'>
        <h1>{t('Build with {{name}} API', { name: brandName })}</h1>
        <p className='mt-5 max-w-xl text-sm leading-6 text-white/70'>
          {t('Create new products, experiences, and workflows.')}
        </p>
        <div className='mt-8 flex flex-wrap items-center gap-3'>
          <Link
            to={isAuthenticated ? '/dashboard' : '/sign-in'}
            className='xc-platform-pill-solid'
          >
            {t('Start building')}
          </Link>
          {docsLink ? (
            <a
              href={docsLink.href}
              target={docsLink.external ? '_blank' : undefined}
              rel={docsLink.external ? 'noopener noreferrer' : undefined}
              className='xc-platform-pill-ghost'
            >
              {t('View API Docs')}
            </a>
          ) : null}
        </div>
      </section>
      <section className='xc-platform-models'>
        <h2 className='text-3xl font-medium tracking-tight'>{t('Models')}</h2>
        {isLoading ? (
          <p className='mt-6 text-sm text-white/60'>{t('Loading...')}</p>
        ) : models.length > 0 ? (
          <ul className='mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3'>
            {models.map((name) => (
              <li
                key={String(name)}
                className='rounded-2xl border border-white/10 bg-white/5 px-5 py-6'
              >
                <p className='text-lg font-medium'>{String(name)}</p>
                <p className='mt-2 text-xs text-white/50'>
                  {t('Availability is shown in the console. Prices are not listed here.')}
                </p>
              </li>
            ))}
          </ul>
        ) : (
          <p className='mt-6 max-w-xl text-sm leading-6 text-white/60'>
            {t('Sign in to the console to see models available on this platform.')}
          </p>
        )}
      </section>
    </div>
  )
}
