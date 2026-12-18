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
