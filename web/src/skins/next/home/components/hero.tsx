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
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { useStatus } from '@/hooks/use-status'

const CHAT_COMPLETIONS_PATH = '/v1/chat/completions'

const HEADLINE_LINES = [
  { text: 'One API.', riseDelay: 0 },
  { text: 'Every model.', riseDelay: 120 },
] as const

/**
 * Public chat completions endpoint shown on the landing page. `ServerAddress`
 * is the administrator-configured site address; deployments that never set it
 * fall back to the origin the visitor is already browsing.
 */
function useChatCompletionsEndpoint(): string {
  const { status } = useStatus()
  const configured = status?.server_address

  let base = ''
  if (typeof configured === 'string' && configured.trim()) {
    base = configured.trim()
  } else if (typeof window !== 'undefined') {
    base = window.location.origin
  }

  return `${base.replace(/\/+$/, '')}${CHAT_COMPLETIONS_PATH}`
}

export function Hero(props: { isAuthenticated: boolean }) {
  const { t } = useTranslation()
  const endpoint = useChatCompletionsEndpoint()

  return (
    <section className='flex flex-1 flex-col justify-center pt-12 pb-10 sm:pt-14 sm:pb-10'>
      <h1 className='text-foreground text-[clamp(2.35rem,4.4vw,3.65rem)] leading-[1.14] font-bold tracking-[-0.03em]'>
        {HEADLINE_LINES.map((line) => (
          <span
            key={line.text}
            className='landing-animate-fade-up block'
            style={{ animationDelay: `${line.riseDelay}ms` }}
          >
            <span
              data-landing-motion='always'
              className='landing-headline-sheen'
            >
              {t(line.text)}
            </span>
          </span>
        ))}
      </h1>

      <p
        className='text-muted-foreground landing-animate-fade-up mt-4 max-w-md text-[13.5px] leading-relaxed sm:text-sm'
        style={{ animationDelay: '320ms' }}
      >
        {t('Access every major AI model through a single, unified API.')}
      </p>

      <div
        className='landing-animate-fade-up mt-6 flex flex-wrap items-center gap-3'
        style={{ animationDelay: '420ms' }}
      >
        <Link
          to={props.isAuthenticated ? '/dashboard' : '/sign-up'}
          className='inline-flex h-9 items-center rounded-full bg-gradient-to-b from-teal-500 to-teal-600 px-4.5 text-[13px] font-medium text-white shadow-[0_8px_20px_-4px_rgb(13_148_136/0.46)] transition-[filter,box-shadow,transform] duration-200 hover:shadow-[0_10px_24px_-4px_rgb(13_148_136/0.58)] hover:brightness-105 active:scale-[0.98] dark:from-teal-500 dark:to-teal-600 dark:text-white dark:shadow-[0_0_26px_-2px_rgb(45_212_191/0.62),0_6px_16px_-4px_rgb(13_148_136/0.52)] dark:hover:shadow-[0_0_32px_-2px_rgb(45_212_191/0.78)]'
        >
          {props.isAuthenticated ? t('Go to Dashboard') : t('Get Started')}
        </Link>

        <Link
          to='/pricing'
          className='text-foreground/85 hover:text-foreground group inline-flex h-9 items-center gap-1.5 rounded-full border border-slate-200/90 bg-white/75 px-4 text-[13px] font-medium shadow-[0_2px_10px_-3px_rgb(15_23_42/0.07)] backdrop-blur-md transition-[background-color,border-color,color,box-shadow] duration-200 hover:border-slate-300 hover:bg-white/95 dark:border-white/15 dark:bg-white/[0.05] dark:text-slate-200 dark:shadow-none dark:hover:border-white/25 dark:hover:bg-white/[0.1] dark:hover:text-white'
        >
          {t('View Pricing')}
          <ArrowRight
            aria-hidden='true'
            className='size-3.5 transition-transform group-hover:translate-x-0.5'
          />
        </Link>
      </div>

      <div
        className='landing-animate-fade-up mt-12 flex max-w-[540px] items-center gap-2.5 rounded-[10px] border border-white/90 bg-white/62 py-2 pr-2 pl-3 shadow-[0_12px_34px_-8px_rgb(15_23_42/0.11),0_3px_10px_-3px_rgb(15_23_42/0.05)] ring-1 ring-slate-900/[0.05] backdrop-blur-md transition-[background-color,border-color,box-shadow] duration-300 hover:bg-white/78 sm:mt-14 dark:border-white/[0.13] dark:bg-[#141f2f]/56 dark:shadow-[0_14px_36px_-10px_rgb(0_0_0/0.62),inset_0_1px_0_rgb(255_255_255/0.08)] dark:ring-white/[0.04] dark:hover:border-white/22 dark:hover:bg-[#172538]/68'
        style={{ animationDelay: '520ms' }}
      >
        <span className='shrink-0 rounded-[5px] border border-teal-500/20 bg-teal-500/12 px-1.5 py-0.5 font-mono text-[10px] font-semibold tracking-wider text-teal-700 dark:border-teal-300/35 dark:bg-teal-300 dark:text-slate-950'>
          POST
        </span>
        <code
          aria-label={t('Chat completions endpoint')}
          className='text-foreground/90 min-w-0 flex-1 truncate font-mono text-xs'
        >
          {endpoint}
        </code>
        <CopyButton
          value={endpoint}
          size='icon'
          className='text-muted-foreground hover:text-foreground size-7 rounded-[6px] border border-slate-200/90 bg-white/65 hover:border-slate-300 hover:bg-white dark:border-white/14 dark:bg-white/[0.05] dark:hover:border-white/24 dark:hover:bg-white/[0.1] dark:hover:text-white'
          iconClassName='size-3.5'
        />
      </div>
    </section>
  )
}
