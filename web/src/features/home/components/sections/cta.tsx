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
import { ArrowRight, BookOpen, LayoutDashboard } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'

import {
  getConsoleHref,
  getOpenPlatformHref,
  getPlatformDocsLink,
} from '../../lib/platform-links'

interface CTAProps {
  className?: string
  isAuthenticated?: boolean
}

export function CTA(props: CTAProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const isAuthenticated = !!props.isAuthenticated
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const consoleHref = getConsoleHref(isAuthenticated)

  return (
    <section className='relative z-10 overflow-hidden px-6 py-24 md:py-32'>
      <div
        aria-hidden
        className='absolute inset-0 -z-10 opacity-20 dark:opacity-[0.1]'
        style={{
          background: [
            'radial-gradient(ellipse 50% 50% at 30% 50%, oklch(0.45 0.12 250 / 50%) 0%, transparent 70%)',
            'radial-gradient(ellipse 40% 40% at 70% 40%, oklch(0.62 0.07 230 / 35%) 0%, transparent 70%)',
          ].join(', '),
        }}
      />

      <AnimateInView
        className='mx-auto max-w-2xl text-center'
        animation='scale-in'
      >
        <h2 className='text-2xl leading-tight font-bold tracking-tight md:text-4xl'>
          {t('Ready to use the')}
          <br />
          <span className='bg-gradient-to-r from-blue-800 via-blue-600 to-sky-600 bg-clip-text text-transparent dark:from-blue-300 dark:via-sky-300 dark:to-cyan-400'>
            {t('open platform console?')}
          </span>
        </h2>
        <p className='text-muted-foreground/80 mx-auto mt-5 max-w-md text-sm leading-relaxed md:text-base'>
          {t(
            'Create an account, issue your own API keys, and open usage records when they exist. Wallet and profile pages remain available from the console.'
          )}
        </p>
        <div className='mt-8 flex flex-wrap items-center justify-center gap-3'>
          <Button
            variant='outline'
            className='border-border/50 hover:border-border hover:bg-muted/50 rounded-lg'
            render={<Link to={getOpenPlatformHref()} />}
          >
            {t('Open Platform')}
          </Button>
          <Button
            className='group rounded-lg bg-blue-800 text-white hover:bg-blue-900 dark:bg-blue-600 dark:hover:bg-blue-500'
            render={<Link to={consoleHref} />}
          >
            <LayoutDashboard className='size-3.5' />
            {t('Console')}
            <ArrowRight className='ml-1 size-3.5 transition-transform duration-200 group-hover:translate-x-0.5' />
          </Button>
          {docsLink?.external ? (
            <Button
              variant='outline'
              className='border-border/50 hover:border-border hover:bg-muted/50 rounded-lg'
              render={
                <a
                  href={docsLink.href}
                  target='_blank'
                  rel='noopener noreferrer'
                />
              }
            >
              <BookOpen className='size-3.5' />
              {t('API Docs')}
            </Button>
          ) : null}
          {docsLink && !docsLink.external ? (
            <Button
              variant='outline'
              className='border-border/50 hover:border-border hover:bg-muted/50 rounded-lg'
              render={<a href={docsLink.href} />}
            >
              <BookOpen className='size-3.5' />
              {t('API Docs')}
            </Button>
          ) : null}
        </div>
      </AnimateInView>
    </section>
  )
}
