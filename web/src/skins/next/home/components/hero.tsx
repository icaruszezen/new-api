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
      <h1 className='text-foreground text-[clamp(2.35rem,4.4vw,3.6rem)] leading-[1.16] font-semibold tracking-[-0.025em]'>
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
        className='landing-animate-fade-up mt-6 flex flex-wrap items-center gap-2.5'
        style={{ animationDelay: '420ms' }}
      >
        <Link
          to={props.isAuthenticated ? '/dashboard' : '/sign-up'}
          className='inline-flex h-[34px] items-center rounded-full bg-linear-to-b from-[#39bdb1] to-[#2fae9f] px-4 text-xs font-medium tracking-[0.01em] text-white shadow-[0_6px_16px_-4px_rgb(47_174_159/0.38),0_2px_5px_-1px_rgb(15_23_42/0.06)] transition-[filter,box-shadow,transform] duration-200 hover:shadow-[0_8px_20px_-4px_rgb(47_174_159/0.48)] hover:brightness-[1.03] active:scale-[0.98] dark:from-[#28baa9] dark:to-[#1ea699] dark:text-white dark:shadow-[0_6px_18px_-3px_rgb(38_182_168/0.46),0_0_14px_-2px_rgb(45_212_191/0.32)] dark:hover:shadow-[0_8px_22px_-3px_rgb(38_182_168/0.58),0_0_18px_-2px_rgb(45_212_191/0.42)]'
        >
          {props.isAuthenticated ? t('Go to Dashboard') : t('Get Started')}
        </Link>

        <Link
          to='/pricing'
          className='group inline-flex h-[34px] items-center gap-1 rounded-full border border-[#dce5e9] bg-white/65 px-3.5 text-xs font-medium text-slate-600 shadow-[0_2px_8px_-2px_rgb(15_23_42/0.05)] backdrop-blur-md transition-[background-color,border-color,color,box-shadow] duration-200 hover:border-slate-300 hover:bg-white/90 hover:text-slate-900 dark:border-[#34485a]/85 dark:bg-[#1c2b38]/65 dark:text-slate-300 dark:shadow-none dark:hover:border-[#48627a] dark:hover:bg-[#233545]/80 dark:hover:text-white'
        >
          {t('View Pricing')}
          <ArrowRight
            aria-hidden='true'
            className='size-3 text-slate-500 transition-transform group-hover:translate-x-0.5 dark:text-slate-400 dark:group-hover:text-slate-200'
          />
        </Link>
      </div>

      <div
        className='landing-animate-fade-up mt-11 flex h-11 max-w-[548px] items-center gap-2.5 rounded-[11px] border border-white/95 bg-linear-to-r from-white/82 via-white/64 to-white/40 pr-2 pl-3 shadow-[0_10px_28px_-6px_rgb(15_23_42/0.12),0_3px_8px_-2px_rgb(15_23_42/0.06),inset_0_1px_0_rgb(255_255_255/0.95)] ring-1 ring-slate-900/[0.055] backdrop-blur-xl transition-[background-color,border-color,box-shadow] duration-300 hover:from-white/88 hover:via-white/72 hover:to-white/50 sm:mt-13 dark:border-white/[0.11] dark:from-[#1e2738]/84 dark:via-[#1d2738]/66 dark:to-[#1a283a]/42 dark:shadow-[0_14px_34px_-8px_rgb(0_0_0/0.62),0_4px_10px_-2px_rgb(0_0_0/0.35),inset_0_1px_0_rgb(255_255_255/0.09)] dark:ring-black/20 dark:hover:border-white/[0.18] dark:hover:from-[#222c3f]/88 dark:hover:via-[#212c3f]/72 dark:hover:to-[#1e2e42]/50'
        style={{ animationDelay: '520ms' }}
      >
        <span className='shrink-0 rounded-[4px] bg-[#d6f5ef] px-1.5 py-[2px] font-mono text-[10px] leading-4 font-semibold tracking-wider text-[#169385] dark:bg-[#82d6c2] dark:text-[#0d2e2a]'>
          POST
        </span>
        <code
          aria-label={t('Chat completions endpoint')}
          className='min-w-0 flex-1 truncate font-mono text-xs tracking-[-0.01em] text-slate-700 dark:text-slate-200'
        >
          {endpoint}
        </code>
        <CopyButton
          value={endpoint}
          size='icon'
          className='size-7 rounded-[7px] border border-slate-300/65 bg-white/55 text-slate-500 shadow-[0_1px_2px_rgb(15_23_42/0.04)] hover:border-slate-300 hover:bg-white/90 hover:text-slate-800 dark:border-white/[0.14] dark:bg-white/[0.07] dark:text-slate-300 dark:shadow-none dark:hover:border-white/[0.24] dark:hover:bg-white/[0.13] dark:hover:text-white'
          iconClassName='size-3.5'
        />
      </div>
    </section>
  )
}
