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

import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import { ArrowUp, BookOpen, LayoutDashboard, MessageSquare } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { getPlatformDocsLink } from '../../lib/platform-links'
import { writePlaygroundDraft } from '@/lib/playground-draft'
import { useStatus } from '@/hooks/use-status'
import { normalizeInterfaceLanguage } from '@/i18n/languages'


interface PlatformHomeProps {
  isAuthenticated?: boolean
}

export function PlatformHome(props: PlatformHomeProps) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { status } = useStatus()
  const isAuthenticated = !!props.isAuthenticated
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const [draft, setDraft] = useState('')
  const language = normalizeInterfaceLanguage(i18n.language)
  const isCjk = language === 'zhCN' || language === 'zhTW'
  const canContinue = draft.trim().length > 0

  const goToPlayground = (event?: FormEvent) => {
    event?.preventDefault()
    const text = draft.trim()
    if (!text) return
    writePlaygroundDraft(text)
    if (isAuthenticated) {
      void navigate({ to: '/playground' })
      return
    }
    void navigate({
      to: '/sign-in',
      search: { redirect: '/playground' },
    })
  }

  const consoleHref = isAuthenticated ? '/dashboard' : '/sign-in'

  return (
    <main className='xc-home-main'>
      <div className='xc-home-announce' aria-hidden='true' />
      <h1 className={isCjk ? 'xc-marketing-title is-cjk' : 'xc-marketing-title'}>
        {t('Start from here')}
      </h1>

      <form className='xc-composer' onSubmit={goToPlayground}>
        <label className='sr-only' htmlFor='platform-playground-draft'>
          {t('Write a prompt and try it')}
        </label>
        <textarea
          id='platform-playground-draft'
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== 'Enter' || event.shiftKey) return
            if (event.nativeEvent.isComposing || event.keyCode === 229) return
            event.preventDefault()
            goToPlayground()
          }}
          placeholder={t('Write a prompt and try it')}
        />
        <div className='xc-composer-toolbar'>
          <div className='xc-composer-toolbar-spacer' />
          <button
            type='submit'
            className='xc-composer-send'
            aria-label={t('Continue in the playground')}
            disabled={!canContinue}
          >
            <ArrowUp className='size-4' />
          </button>
        </div>
      </form>

      <div className='xc-home-capsules'>
        {isAuthenticated ? (
          <Link to='/playground' className='xc-capsule'>
            <MessageSquare className='size-3.5' />
            {t('Try in the playground')}
          </Link>
        ) : (
          <Link
            to='/sign-in'
            search={{ redirect: '/playground' }}
            className='xc-capsule'
          >
            <MessageSquare className='size-3.5' />
            {t('Try in the playground')}
          </Link>
        )}
        <Link to='/platform' className='xc-capsule'>
          {t('API open platform')}
        </Link>
        {docsLink ? (
          <a
            href={docsLink.href}
            target={docsLink.external ? '_blank' : undefined}
            rel={docsLink.external ? 'noopener noreferrer' : undefined}
            className='xc-capsule'
          >
            <BookOpen className='size-3.5' />
            {t('API Docs')}
          </a>
        ) : (
          <Link to={consoleHref} className='xc-capsule'>
            <LayoutDashboard className='size-3.5' />
            {isAuthenticated ? t('Console') : t('Sign in')}
          </Link>
        )}
      </div>
    </main>
  )
}

