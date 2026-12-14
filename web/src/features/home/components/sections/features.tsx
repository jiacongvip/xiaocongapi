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
import {
  KeyRound,
  LineChart,
  ShieldCheck,
  UserRound,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

export function Features() {
  const { t } = useTranslation()
  const features = [
    {
      icon: UserRound,
      title: t('Accounts and sign-in'),
      desc: t(
        'Use the existing registration and sign-in flow. Extra sign-in options only appear when this site has them enabled.'
      ),
    },
    {
      icon: KeyRound,
      title: t('Your own API keys'),
      desc: t(
        'Create named keys, mask them in the list, enable or disable them, and delete them with confirmation.'
      ),
    },
    {
      icon: LineChart,
      title: t('Usage by time and key'),
      desc: t(
        'Open usage records and filter by time range or key name. If there is no data, the page stays empty.'
      ),
    },
    {
      icon: ShieldCheck,
      title: t('Treat keys as credentials'),
      desc: t(
        'Do not share API keys or place them in browser or client-side code. Revoke a key immediately if it may have leaked.'
      ),
    },
  ]

  return (
    <section className='relative z-10 px-6 py-20 md:py-28'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView className='mb-12 max-w-2xl' animation='fade-up'>
          <p className='mb-3 text-[11px] font-semibold tracking-[0.14em] text-blue-800 uppercase dark:text-blue-300'>
            {t('Core Features')}
          </p>
          <h2 className='text-2xl font-bold tracking-tight md:text-3xl'>
            {t('Built for developers,')}
            <span className='text-muted-foreground'> {t('designed for clear API access')}</span>
          </h2>
        </AnimateInView>

        <div className='grid gap-5 md:grid-cols-2'>
          {features.map((feature) => (
            <AnimateInView
              key={feature.title}
              animation='fade-up'
              className='border-border/50 bg-background/80 rounded-2xl border p-6'
            >
              <div className='mb-4 flex size-10 items-center justify-center rounded-xl bg-blue-800/10 text-blue-800 dark:bg-blue-400/10 dark:text-blue-300'>
                <feature.icon className='size-5' aria-hidden='true' />
              </div>
              <h3 className='text-sm font-semibold'>{feature.title}</h3>
              <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
                {feature.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
