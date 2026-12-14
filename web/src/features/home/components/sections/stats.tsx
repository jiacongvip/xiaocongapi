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
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

export function Stats() {
  const { t } = useTranslation()
  const items = [
    {
      title: t('Open Platform'),
      desc: t('A public home for this platform and its developer tools.'),
    },
    {
      title: t('Console'),
      desc: t('Sign in to manage keys, usage, profile, and other existing pages.'),
    },
    {
      title: t('API Keys'),
      desc: t('Issue credentials for this platform. They are not third-party keys.'),
    },
    {
      title: t('Usage'),
      desc: t('Inspect records by time and key when usage data exists.'),
    },
  ]

  return (
    <section className='relative z-10 px-6 pb-4 md:pb-8'>
      <div className='mx-auto grid max-w-6xl gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        {items.map((item) => (
          <AnimateInView
            key={item.title}
            animation='fade-up'
            className='border-border/40 bg-background/70 rounded-2xl border px-5 py-5'
          >
            <h3 className='text-sm font-semibold tracking-tight'>{item.title}</h3>
            <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
              {item.desc}
            </p>
          </AnimateInView>
        ))}
      </div>
    </section>
  )
}
