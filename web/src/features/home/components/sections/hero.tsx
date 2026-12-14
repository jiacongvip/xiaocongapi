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
import { ArrowRight, BookOpen, KeyRound, LayoutDashboard } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'

import {
  getApiKeysHref,
  getConsoleHref,
  getOpenPlatformHref,
  getPlatformDocsLink,
} from '../../lib/platform-links'
import { HeroTerminalDemo } from '../hero-terminal-demo'

interface HeroProps {
  className?: string
  isAuthenticated?: boolean
}

export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { systemName } = useSystemConfig()
  const isAuthenticated = !!props.isAuthenticated
  const docsLink = getPlatformDocsLink(status?.docs_link)
  const consoleHref = getConsoleHref(isAuthenticated)
  const brandName = systemName || status?.system_name || t('Open Platform')

  const renderDocsButton = () => {
    if (!docsLink) return null
    const className =
      'group border-border/50 hover:border-border hover:bg-muted/50 inline-flex h-11 items-center gap-1.5 rounded-lg px-5 text-sm font-medium'
    if (docsLink.external) {
      return (
        <Button
          variant='outline'
          className={className}
          render={
            <a
              href={docsLink.href}
              target='_blank'
              rel='noopener noreferrer'
            />
          }
        >
          <BookOpen className='text-muted-foreground/80 group-hover:text-foreground size-4 transition-colors duration-200' />
          <span>{t('API Docs')}</span>
        </Button>
      )
    }
    return (
      <Button
        variant='outline'
        className={className}
        render={<a href={docsLink.href} />}
      >
        <BookOpen className='text-muted-foreground/80 group-hover:text-foreground size-4 transition-colors duration-200' />
        <span>{t('API Docs')}</span>
      </Button>
    )
  }

  return (
    <section className='relative z-10 overflow-hidden px-6 pt-24 pb-16 md:pt-32 md:pb-24 lg:pt-36 lg:pb-28'>
      <div
        aria-hidden
        className='pointer-events-none absolute inset-0 -z-10 opacity-30 dark:opacity-[0.16]'
        style={{
          background: [
            'radial-gradient(ellipse 70% 55% at 12% 0%, oklch(0.45 0.12 250 / 35%) 0%, transparent 70%)',
            'radial-gradient(ellipse 50% 40% at 88% 8%, oklch(0.55 0.08 230 / 28%) 0%, transparent 70%)',
            'radial-gradient(ellipse 40% 35% at 50% 100%, oklch(0.62 0.06 240 / 18%) 0%, transparent 70%)',
          ].join(', '),
        }}
      />
      <div
        aria-hidden
        className='absolute inset-0 -z-10 bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_60%_50%_at_50%_30%,black_20%,transparent_100%)] bg-[size:4rem_4rem] opacity-[0.08]'
      />

      <div className='mx-auto grid max-w-6xl grid-cols-1 items-start gap-12 lg:grid-cols-12 lg:gap-8'>
        <div className='flex flex-col items-start text-left lg:col-span-6'>
          <div
            className='landing-animate-fade-up mb-5 inline-flex items-center gap-1.5 rounded-full border border-blue-700/20 bg-blue-700/5 px-3 py-1.5 text-[11px] font-medium text-blue-800 opacity-0 shadow-xs dark:border-blue-400/20 dark:bg-blue-400/5 dark:text-blue-300'
            style={{ animationDelay: '0ms' }}
          >
            <span className='relative flex size-1.5'>
              <span className='absolute inline-flex h-full w-full animate-ping rounded-full bg-blue-700 opacity-75 dark:bg-blue-400' />
              <span className='relative inline-flex size-1.5 rounded-full bg-blue-800 dark:bg-blue-400' />
            </span>
            <span>{t('Open Platform')}</span>
          </div>

          <h1
            className='landing-animate-fade-up text-[clamp(2.25rem,4.5vw,3.25rem)] leading-[1.15] font-bold tracking-tight'
            style={{ animationDelay: '60ms' }}
          >
            {brandName}
            <br />
            <span className='bg-gradient-to-r from-blue-800 via-blue-600 to-sky-600 bg-clip-text text-transparent dark:from-blue-300 dark:via-sky-300 dark:to-cyan-400'>
              {t('Create and manage your own API keys')}
            </span>
          </h1>
          <p
            className='landing-animate-fade-up text-muted-foreground/80 mt-5 max-w-xl text-base leading-relaxed opacity-0 md:text-[15px]'
            style={{ animationDelay: '120ms' }}
          >
            {t(
              'Sign in to the console, create named API keys for your applications, and review usage by time and key. This site issues keys for this platform only.'
            )}
          </p>

          <div
            className='landing-animate-fade-up mt-8 flex flex-wrap items-center gap-3 opacity-0'
            style={{ animationDelay: '180ms' }}
          >
            <Button
              variant='outline'
              className='border-border/50 hover:border-border hover:bg-muted/50 h-11 rounded-lg px-5 text-sm font-medium'
              render={<Link to={getOpenPlatformHref()} />}
            >
              {t('Open Platform')}
            </Button>
            <Button
              className='group h-11 rounded-lg bg-blue-800 px-5 text-sm font-medium text-white hover:bg-blue-900 dark:bg-blue-600 dark:hover:bg-blue-500'
              render={<Link to={consoleHref} />}
            >
              <LayoutDashboard className='size-4' />
              <span>{t('Console')}</span>
              <ArrowRight className='ml-0.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
            </Button>
            {isAuthenticated ? (
              <Button
                variant='outline'
                className='border-border/50 hover:border-border hover:bg-muted/50 h-11 rounded-lg px-5 text-sm font-medium'
                render={<Link to={getApiKeysHref()} />}
              >
                <KeyRound className='size-4' />
                <span>{t('API Keys')}</span>
              </Button>
            ) : null}
            {renderDocsButton()}
          </div>

          {!isAuthenticated ? (
            <div
              className='landing-animate-fade-up text-muted-foreground mt-5 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm opacity-0'
              style={{ animationDelay: '220ms' }}
            >
              <Link
                to='/sign-up'
                className='hover:text-foreground font-medium underline-offset-4 hover:underline'
              >
                {t('Get Started')}
              </Link>
              <Link
                to='/sign-in'
                className='hover:text-foreground font-medium underline-offset-4 hover:underline'
              >
                {t('Sign in')}
              </Link>
            </div>
          ) : null}

          <div
            className='landing-animate-fade-up mt-10 w-full max-w-xl opacity-0'
            style={{ animationDelay: '240ms' }}
          >
            <div className='mb-4 flex flex-col gap-1'>
              <span className='text-muted-foreground/50 text-[10px] font-bold tracking-[0.15em] uppercase'>
                {t('What you can do')}
              </span>
              <p className='text-muted-foreground/60 text-xs leading-relaxed'>
                {t(
                  'Use the console to create keys, copy them securely, enable or disable them, and inspect usage when data exists.'
                )}
              </p>
            </div>
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-3'>
              {[
                t('Create a named API key'),
                t('Copy and store it securely'),
                t('Review usage by time and key'),
              ].map((item) => (
                <div
                  key={item}
                  className='border-border/40 bg-background/70 rounded-xl border px-4 py-3 text-sm font-medium shadow-[0_1px_2.5px_rgba(0,0,0,0.01)] backdrop-blur-xs'
                >
                  {item}
                </div>
              ))}
            </div>
          </div>
        </div>

        <div
          className='landing-animate-fade-up flex w-full justify-center opacity-0 lg:col-span-6'
          style={{ animationDelay: '320ms' }}
        >
          <HeroTerminalDemo className='mt-8 lg:mt-0' />
        </div>
      </div>
    </section>
  )
}
