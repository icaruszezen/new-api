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
import { getLobeIcon } from '@/lib/lobe-icon'

// Brand `@lobehub/icons` keys. OpenAI stays monochrome so it adapts cleanly
// across light and dark pills; the remaining providers use their `.Color`
// marks. Vendor names are proper nouns and stay untranslated.
const PROVIDERS = [
  { icon: 'OpenAI', name: 'OpenAI' },
  { icon: 'Claude.Color', name: 'Anthropic' },
  { icon: 'Gemini.Color', name: 'Google' },
  { icon: 'Azure.Color', name: 'Azure' },
  { icon: 'Aws.Color', name: 'Bedrock' },
  { icon: 'DeepSeek.Color', name: 'DeepSeek' },
] as const

export function ProviderStrip() {
  const { t } = useTranslation()

  return (
    <section
      aria-label={t('Supported providers')}
      className='border-border/75 mt-auto border-t pt-7 pb-10 sm:pt-8 sm:pb-12 md:pb-16'
    >
      <AnimateInView
        as='span'
        ignoreReducedMotion
        className='text-muted-foreground block text-[11px] font-medium tracking-[0.06em]'
      >
        {t('Works with')}
      </AnimateInView>

      <ul className='mt-3.5 flex flex-wrap items-center gap-2.5'>
        {PROVIDERS.map((provider, index) => (
          <AnimateInView
            key={provider.name}
            as='li'
            ignoreReducedMotion
            delay={100 + index * 70}
            className='text-foreground/85 hover:text-foreground inline-flex items-center gap-1.5 rounded-full border border-white/90 bg-white/85 px-3 py-1 shadow-[0_3px_12px_-4px_rgb(15_23_42/0.09),0_1px_2px_rgb(15_23_42/0.04)] ring-1 ring-slate-900/[0.04] backdrop-blur-sm transition-[transform,border-color,background-color,box-shadow,color] duration-200 hover:-translate-y-0.5 hover:bg-white dark:border-white/[0.11] dark:bg-white/[0.045] dark:text-slate-200 dark:shadow-[0_4px_14px_-4px_rgb(0_0_0/0.45)] dark:ring-white/[0.03] dark:hover:border-white/22 dark:hover:bg-white/[0.09] dark:hover:text-white'
          >
            <span aria-hidden='true' className='flex items-center'>
              {getLobeIcon(provider.icon, 14)}
            </span>
            <span className='text-xs font-medium'>{provider.name}</span>
          </AnimateInView>
        ))}
      </ul>
    </section>
  )
}
