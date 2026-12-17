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
    <section className='pt-12 pb-10 sm:pt-14 md:pt-16 md:pb-12'>
      <h1 className='text-foreground text-[clamp(2.75rem,6.5vw,4.5rem)] leading-[1.12] font-bold tracking-[-0.03em]'>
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
        className='text-muted-foreground landing-animate-fade-up mt-5 max-w-md text-[15px] leading-relaxed'
        style={{ animationDelay: '320ms' }}
      >
        {t('Access every major AI model through a single, unified API.')}
      </p>

      <div
        className='landing-animate-fade-up mt-7 flex flex-wrap items-center gap-3.5'
        style={{ animationDelay: '420ms' }}
      >
        <Link
          to={props.isAuthenticated ? '/dashboard' : '/sign-up'}
          className='inline-flex h-10 items-center rounded-full bg-gradient-to-b from-teal-500 to-teal-600 px-5.5 text-sm font-medium text-white shadow-[0_8px_22px_-4px_rgb(13_148_136/0.48)] transition-[filter,box-shadow,transform] duration-200 hover:shadow-[0_10px_26px_-4px_rgb(13_148_136/0.6)] hover:brightness-105 active:scale-[0.98] dark:from-teal-500 dark:to-teal-600 dark:text-white dark:shadow-[0_0_28px_-2px_rgb(45_212_191/0.62),0_6px_18px_-4px_rgb(13_148_136/0.55)] dark:hover:shadow-[0_0_34px_-2px_rgb(45_212_191/0.78)]'
        >
          {props.isAuthenticated ? t('Go to Dashboard') : t('Get Started')}
        </Link>

        <Link
          to='/pricing'
          className='text-foreground/85 hover:text-foreground group inline-flex h-10 items-center gap-1.5 rounded-full border border-slate-200/90 bg-white/75 px-5 text-sm font-medium shadow-[0_2px_10px_-3px_rgb(15_23_42/0.08)] backdrop-blur-md transition-[background-color,border-color,color,box-shadow] duration-200 hover:border-slate-300 hover:bg-white/95 dark:border-white/15 dark:bg-white/[0.05] dark:text-slate-200 dark:shadow-none dark:hover:border-white/25 dark:hover:bg-white/[0.1] dark:hover:text-white'
        >
          {t('View Pricing')}
          <ArrowRight
            aria-hidden='true'
            className='size-3.5 transition-transform group-hover:translate-x-0.5'
          />
        </Link>
      </div>

      <div
        className='landing-animate-fade-up mt-11 flex max-w-xl items-center gap-3 rounded-[14px] border border-white/90 bg-white/68 py-2.5 pr-2.5 pl-3.5 shadow-[0_12px_36px_-8px_rgb(15_23_42/0.11),0_3px_10px_-3px_rgb(15_23_42/0.05)] ring-1 ring-slate-900/[0.05] backdrop-blur-md transition-[background-color,border-color,box-shadow] duration-300 hover:bg-white/84 dark:border-white/[0.13] dark:bg-[#111c2b]/62 dark:shadow-[0_14px_38px_-10px_rgb(0_0_0/0.62),inset_0_1px_0_rgb(255_255_255/0.07)] dark:ring-white/[0.04] dark:hover:border-white/22 dark:hover:bg-[#142234]/74'
        style={{ animationDelay: '520ms' }}
      >
        <span className='shrink-0 rounded-[6px] border border-teal-500/20 bg-teal-500/12 px-2 py-0.5 font-mono text-[11px] font-semibold tracking-wider text-teal-700 dark:border-teal-300/35 dark:bg-teal-300 dark:text-slate-950'>
          POST
        </span>
        <code
          aria-label={t('Chat completions endpoint')}
          className='text-foreground/90 min-w-0 flex-1 truncate font-mono text-xs sm:text-[13px]'
        >
          {endpoint}
        </code>
        <CopyButton
          value={endpoint}
          size='icon'
          className='text-muted-foreground hover:text-foreground size-8 rounded-[8px] border border-slate-200/90 bg-white/65 hover:border-slate-300 hover:bg-white dark:border-white/14 dark:bg-white/[0.05] dark:hover:border-white/24 dark:hover:bg-white/[0.1] dark:hover:text-white'
          iconClassName='size-3.5'
        />
      </div>
    </section>
  )
}
