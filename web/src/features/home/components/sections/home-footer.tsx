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

import { getPlatformDocsLink } from '../../lib/platform-links'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import { useAuthStore } from '@/stores/auth-store'

type HomeFooterProps = {
  isAuthenticated?: boolean
}

export function HomeFooter({ isAuthenticated }: HomeFooterProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName } = useSystemConfig()
  const storeSignedIn = !!useAuthStore((s) => s.auth.user)
  const signedIn = isAuthenticated ?? storeSignedIn
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const brandName = systemName || status?.system_name || DEFAULT_SYSTEM_NAME
  const legalItems: { key: string; label: string; href: '/user-agreement' | '/privacy-policy' }[] =
    []
  if (status?.user_agreement_enabled) {
    legalItems.push({
      key: 'user-agreement',
      label: t('User Agreement'),
      href: '/user-agreement',
    })
  }
  if (status?.privacy_policy_enabled) {
    legalItems.push({
      key: 'privacy-policy',
      label: t('Privacy Policy'),
      href: '/privacy-policy',
    })
  }

  return (
    <footer className='xc-home-footer'>
      <div className='xc-home-footer-inner'>
        <div className='xc-home-footer-brand'>{brandName}</div>
        <div className='xc-home-footer-columns'>
          <div>
            <h2>{t('Product')}</h2>
            <ul>
              <li>
                <Link to='/platform'>{t('API open platform')}</Link>
              </li>
              <li>
                <Link
                  to={signedIn ? '/playground' : '/sign-in'}
                  search={signedIn ? undefined : { redirect: '/playground' }}
                >
                  {t('Try in the playground')}
                </Link>
              </li>
              <li>
                <Link to={signedIn ? '/dashboard' : '/sign-in'}>
                  {signedIn ? t('Console') : t('Sign in')}
                </Link>
              </li>
              {docsLink ? (
                <li>
                  <a
                    href={docsLink.href}
                    target={docsLink.external ? '_blank' : undefined}
                    rel={docsLink.external ? 'noopener noreferrer' : undefined}
                  >
                    {t('API Docs')}
                  </a>
                </li>
              ) : null}
            </ul>
          </div>
          {legalItems.length > 0 ? (
            <div>
              <h2>{t('Legal')}</h2>
              <ul>
                {legalItems.map((item) => (
                  <li key={item.key}>
                    <Link to={item.href}>{item.label}</Link>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
        </div>
      </div>
    </footer>
  )
}
