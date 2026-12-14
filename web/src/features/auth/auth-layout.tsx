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

import { Skeleton } from '@/components/ui/skeleton'
import { getPlatformDocsLink } from '@/features/home/lib/platform-links'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName, logo, loading } = useSystemConfig()
  const brandName = systemName || status?.system_name || DEFAULT_SYSTEM_NAME
  const docsLink = getPlatformDocsLink(status?.docs_link)

  return (
    <div className='xc-auth-split flex min-h-svh flex-col'>
      <div className='flex min-h-0 flex-1'>
        <aside className='xc-auth-pane relative hidden flex-col justify-center md:flex'>
          <div className='xc-auth-pane-copy'>
            <h1 className='text-[2.35rem] leading-[1.15] font-medium tracking-tight'>
              <span className='block'>{t('Build your')}</span>
              <span className='block'>{t('application with')}</span>
              <span className='block'>{t('{{name}} API', { name: brandName })}</span>
            </h1>
            <p className='mt-5 max-w-sm text-sm leading-6 text-white/70'>
              {t('Create new products, experiences, and workflows.')}
            </p>
            {docsLink ? (
              <a
                href={docsLink.href}
                target={docsLink.external ? '_blank' : undefined}
                rel={docsLink.external ? 'noopener noreferrer' : undefined}
                className='xc-auth-docs mt-8'
              >
                {t('View API Docs')}
              </a>
            ) : null}
          </div>
        </aside>

        <div className='xc-auth-main flex flex-col items-center justify-center px-4 py-12'>
          <div className='xc-auth-form'>
            <Link to='/' className='mb-8 flex flex-col items-center gap-2'>
              <div className='relative size-8'>
                {loading ? (
                  <Skeleton className='absolute inset-0 rounded-md' />
                ) : (
                  <img
                    src={logo}
                    alt={t('Logo')}
                    className='size-8 rounded-md object-contain'
                  />
                )}
              </div>
              {loading ? (
                <Skeleton className='h-7 w-28' />
              ) : (
                <div className='flex items-center gap-1.5'>
                  <span className='text-[1.65rem] font-semibold tracking-tight text-slate-900'>
                    {brandName}
                  </span>
                  <span className='rounded-sm bg-slate-900 px-1 py-0.5 text-[9px] font-medium tracking-wide text-white uppercase'>
                    {t('Open Platform')}
                  </span>
                </div>
              )}
            </Link>
            {children}
          </div>
        </div>
      </div>
    </div>
  )
}
