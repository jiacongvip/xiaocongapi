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
import { KeyRound, LineChart, UserRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

export function HowItWorks() {
  const { t } = useTranslation()
  const steps = [
    {
      icon: UserRound,
      title: t('Create an account'),
      desc: t('Register or sign in with the methods enabled for this site.'),
    },
    {
      icon: KeyRound,
      title: t('Create a named API key'),
      desc: t(
        'Set a name and, when available, a quota and group. Copy the key and store it securely.'
      ),
    },
    {
      icon: LineChart,
      title: t('Call the API and review usage'),
      desc: t(
        'Use the key as a Bearer token, then filter usage by time and key. Empty results stay empty.'
      ),
    },
  ]

  return (
    <section
      id='platform-overview'
      className='relative z-10 px-6 py-20 md:py-28'
    >
      <div className='mx-auto max-w-6xl'>
        <AnimateInView className='mb-12 text-center md:mb-16' animation='fade-up'>
          <p className='mb-3 text-[11px] font-semibold tracking-[0.14em] text-blue-800 uppercase dark:text-blue-300'>
            {t('How It Works')}
          </p>
          <h2 className='text-2xl font-bold tracking-tight md:text-3xl'>
            {t('Three steps to get started')}
          </h2>
        </AnimateInView>

        <div className='grid gap-6 md:grid-cols-3'>
          {steps.map((step, index) => (
            <AnimateInView
              key={step.title}
              animation='fade-up'
              className='border-border/50 bg-background/80 rounded-2xl border p-6 shadow-[0_8px_30px_-24px_rgba(15,40,80,0.45)]'
            >
              <div className='mb-4 flex items-center gap-3'>
                <div className='flex size-10 items-center justify-center rounded-xl bg-blue-800/10 text-blue-800 dark:bg-blue-400/10 dark:text-blue-300'>
                  <step.icon className='size-5' aria-hidden='true' />
                </div>
                <span className='text-muted-foreground text-xs font-semibold tracking-widest uppercase'>
                  {String(index + 1).padStart(2, '0')}
                </span>
              </div>
              <h3 className='mb-2 text-base font-semibold'>{step.title}</h3>
              <p className='text-muted-foreground text-sm leading-relaxed'>
                {step.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
