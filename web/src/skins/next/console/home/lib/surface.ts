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
/**
 * Shared frosted-glass surface and action button styles for the next console
 * homepage, harmonized with the Model Square and Channel Monitoring palette.
 * Explicit pixel radii avoid inheriting the classic `--radius: 1rem` pill scale.
 */
export const CONSOLE_GLASS_CARD_CLASS =
  'rounded-[14px] border border-slate-200/80 bg-white/88 shadow-[0_8px_28px_-12px_rgb(15_23_42/0.09),0_1px_3px_rgb(15_23_42/0.04)] backdrop-blur-md dark:border-white/[0.08] dark:bg-[#141d2e]/84 dark:shadow-[0_12px_32px_-12px_rgb(0_0_0/0.55),inset_0_1px_0_rgb(255_255_255/0.04)]'

export const CONSOLE_PRIMARY_BUTTON_CLASS =
  'inline-flex h-9 items-center justify-center gap-1.5 rounded-[8px] bg-[#15b597] px-3.5 text-[13px] font-medium text-white shadow-[0_1px_2px_rgb(15_23_42/0.08)] transition-[background-color,transform] duration-150 hover:bg-[#12a387] active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 dark:bg-[#18b899] dark:text-white dark:hover:bg-[#1fc4a4]'

export const CONSOLE_SECONDARY_BUTTON_CLASS =
  'inline-flex h-9 items-center justify-center gap-1.5 rounded-[8px] border border-slate-200/90 bg-white px-3.5 text-[13px] font-medium text-slate-700 shadow-[0_1px_2px_rgb(15_23_42/0.04)] transition-colors hover:border-slate-300 hover:bg-slate-50/90 hover:text-slate-900 disabled:pointer-events-none disabled:opacity-50 dark:border-white/[0.1] dark:bg-[#1a2436]/90 dark:text-slate-200 dark:shadow-none dark:hover:border-white/[0.18] dark:hover:bg-[#212d42] dark:hover:text-white'

/**
 * Shared frosted modal surface, recessed field controls, and pill footer action
 * tokens for the redesigned next console dialogs (API key & test connection).
 */
export const CONSOLE_DIALOG_OVERLAY_CLASS =
  'bg-slate-950/28 backdrop-blur-md dark:bg-slate-950/65'

export const CONSOLE_DIALOG_CONTENT_CLASS =
  'flex max-h-[min(88vh,44rem)] w-full flex-col gap-0 overflow-hidden rounded-[18px] border border-slate-200/85 bg-white/96 p-0 ring-0 shadow-[0_24px_64px_-16px_rgb(15_23_42/0.16),0_4px_16px_-4px_rgb(15_23_42/0.06)] backdrop-blur-2xl sm:max-w-[560px] dark:border-white/[0.11] dark:bg-[#16202e]/96 dark:shadow-[0_28px_72px_-16px_rgb(0_0_0/0.75),inset_0_1px_0_rgb(255_255_255/0.06)]'

export const CONSOLE_DIALOG_CLOSE_CLASS =
  'absolute top-4 right-4 z-10 inline-flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-full border border-slate-200/90 bg-white/85 text-slate-500 transition-colors hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900 focus-visible:ring-2 focus-visible:ring-teal-500/40 focus-visible:outline-none sm:top-5 sm:right-5 dark:border-white/[0.12] dark:bg-white/[0.04] dark:text-slate-400 dark:hover:border-white/[0.22] dark:hover:bg-white/[0.09] dark:hover:text-white'

export const CONSOLE_DIALOG_FOOTER_CLASS =
  'mx-0 mb-0 gap-2.5 rounded-none border-t border-slate-200/75 bg-slate-50/45 px-5 py-3.5 sm:px-6 sm:py-4 dark:border-white/[0.08] dark:bg-white/[0.015]'

export const CONSOLE_DIALOG_PRIMARY_BUTTON_CLASS =
  'inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-full bg-[#15b597] px-5 text-[13.5px] font-medium text-white shadow-[0_6px_16px_-4px_rgb(21_181_151/0.35),0_1px_2px_rgb(15_23_42/0.08)] transition-[background-color,box-shadow,transform] duration-150 hover:bg-[#12a387] hover:shadow-[0_8px_20px_-4px_rgb(21_181_151/0.45)] focus-visible:ring-2 focus-visible:ring-teal-500/45 focus-visible:outline-none active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 dark:bg-[#18b899] dark:text-white dark:shadow-[0_6px_18px_-4px_rgb(24_184_153/0.42)] dark:hover:bg-[#1fc4a4]'

export const CONSOLE_DIALOG_SECONDARY_BUTTON_CLASS =
  'inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-slate-200/95 bg-white px-4 text-[13.5px] font-medium text-slate-700 shadow-[0_1px_2px_rgb(15_23_42/0.04)] transition-colors hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900 focus-visible:ring-2 focus-visible:ring-teal-500/40 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50 dark:border-white/[0.14] dark:bg-white/[0.04] dark:text-slate-200 dark:shadow-none dark:hover:border-white/[0.24] dark:hover:bg-white/[0.09] dark:hover:text-white'

export const CONSOLE_DIALOG_LABEL_CLASS =
  'text-[13px] font-medium text-slate-700 dark:text-slate-200'

export const CONSOLE_DIALOG_HINT_CLASS =
  'text-[12.5px] text-slate-500 dark:text-slate-400'

export const CONSOLE_DIALOG_INPUT_CLASS =
  'h-10 rounded-[10px] border-slate-200/95 bg-white px-3.5 text-[14px] text-slate-900 shadow-none placeholder:text-slate-400 hover:border-slate-300 focus-visible:border-teal-500/75 focus-visible:ring-[3px] focus-visible:ring-teal-500/18 disabled:bg-slate-100/85 disabled:text-slate-400 disabled:opacity-100 md:text-[14px] dark:border-white/[0.11] dark:bg-[#0e1623] dark:text-slate-100 dark:placeholder:text-slate-500 dark:hover:border-white/[0.18] dark:focus-visible:border-teal-400/75 dark:focus-visible:ring-teal-400/20 dark:disabled:bg-[#131d2c]/85 dark:disabled:text-slate-500'

export const CONSOLE_DIALOG_SELECT_TRIGGER_CLASS =
  'h-10 w-full rounded-[10px] border-slate-200/95 bg-white px-3.5 text-[14px] text-slate-900 shadow-none hover:border-slate-300 focus-visible:border-teal-500/75 focus-visible:ring-[3px] focus-visible:ring-teal-500/18 data-[size=default]:h-10 dark:border-white/[0.11] dark:bg-[#0e1623] dark:text-slate-100 dark:hover:border-white/[0.18] dark:hover:bg-[#111b2a] dark:focus-visible:border-teal-400/75 dark:focus-visible:ring-teal-400/20'

export const CONSOLE_DIALOG_SELECT_CONTENT_CLASS =
  'rounded-[10px] border border-slate-200/90 bg-white/98 shadow-lg ring-0 dark:border-white/[0.10] dark:bg-[#16202e]/98'

export const CONSOLE_DIALOG_TEXTAREA_CLASS =
  'min-h-24 resize-none rounded-[10px] border-slate-200/95 bg-white px-3.5 py-2.5 text-[14px] text-slate-900 shadow-none placeholder:text-slate-400 hover:border-slate-300 focus-visible:border-teal-500/75 focus-visible:ring-[3px] focus-visible:ring-teal-500/18 md:text-[14px] dark:border-white/[0.11] dark:bg-[#0e1623] dark:text-slate-100 dark:placeholder:text-slate-500 dark:hover:border-white/[0.18] dark:focus-visible:border-teal-400/75 dark:focus-visible:ring-teal-400/20'

export const CONSOLE_DIALOG_MULTISELECT_CLASS =
  'min-h-10 rounded-[10px] border-slate-200/95 bg-white px-3 py-1.5 text-[14px] text-slate-900 shadow-none hover:border-slate-300 focus-within:border-teal-500/75 focus-within:ring-[3px] focus-within:ring-teal-500/18 dark:border-white/[0.11] dark:bg-[#0e1623] dark:text-slate-100 dark:hover:border-white/[0.18] dark:focus-within:border-teal-400/75 dark:focus-within:ring-teal-400/20 [&_input]:placeholder:text-slate-400 dark:[&_input]:placeholder:text-slate-500'

export const CONSOLE_DIALOG_SWITCH_CLASS =
  'data-[size=default]:h-[22px] data-[size=default]:w-[40px] data-checked:bg-[#15b597] data-unchecked:bg-slate-200 focus-visible:ring-teal-500/25 dark:data-checked:bg-[#18b899] dark:data-unchecked:bg-white/[0.16] [&_[data-slot=switch-thumb]]:size-[18px] [&_[data-slot=switch-thumb]]:bg-white [&_[data-slot=switch-thumb]]:shadow-xs dark:[&_[data-slot=switch-thumb]]:bg-white dark:[&_[data-slot=switch-thumb]]:data-checked:bg-white dark:[&_[data-slot=switch-thumb]]:data-unchecked:bg-white [&_[data-slot=switch-thumb]]:data-checked:translate-x-[19px] [&_[data-slot=switch-thumb]]:data-unchecked:translate-x-[1px]'
