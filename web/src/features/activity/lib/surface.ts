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
 * Festive red-and-gold luxury surface and interactive button tokens scoped
 * strictly to the user-facing Lucky Wheel activity page.
 */
export const ACTIVITY_HERO_GLASS_PANEL_CLASS =
  'rounded-[22px] border border-amber-200/30 bg-[#5C0812]/36 shadow-[0_24px_60px_-18px_rgb(58_4_10/0.52),inset_0_1px_0_rgb(255_241_184/0.22)] backdrop-blur-md dark:border-amber-300/20 dark:bg-[#1B070C]/58 dark:shadow-[0_28px_68px_-18px_rgb(0_0_0/0.72),inset_0_1px_0_rgb(253_230_138/0.12)]'

export const ACTIVITY_HERO_KPI_CARD_CLASS =
  'rounded-[16px] border border-amber-200/28 bg-[#570710]/38 px-4 py-3 shadow-[0_12px_30px_-14px_rgb(58_4_10/0.46),inset_0_1px_0_rgb(255_241_184/0.22)] backdrop-blur-md dark:border-amber-300/18 dark:bg-[#1E080E]/64 dark:shadow-[0_14px_34px_-14px_rgb(0_0_0/0.65),inset_0_1px_0_rgb(253_230_138/0.1)]'

export const ACTIVITY_HERO_LIGHT_CARD_CLASS =
  'rounded-[22px] border border-amber-200/75 bg-white/95 shadow-[0_22px_54px_-18px_rgb(84_8_16/0.4),inset_0_1px_0_rgb(255_255_255/0.9)] backdrop-blur-md dark:border-amber-300/18 dark:bg-[#220C12]/92 dark:shadow-[0_24px_56px_-18px_rgb(0_0_0/0.72),inset_0_1px_0_rgb(253_230_138/0.08)]'

export const ACTIVITY_WARM_CARD_CLASS =
  'rounded-[18px] border border-red-200/55 bg-white/94 shadow-[0_10px_30px_-14px_rgb(153_27_27/0.12),0_1px_3px_rgb(153_27_27/0.05)] backdrop-blur-md dark:border-amber-200/12 dark:bg-[#1D0D12]/90 dark:shadow-[0_16px_40px_-14px_rgb(0_0_0/0.65),inset_0_1px_0_rgb(253_230_138/0.06)]'

export const ACTIVITY_RECESSED_TILE_CLASS =
  'rounded-[12px] border border-red-200/45 bg-[#FFF7F3]/90 dark:border-amber-200/[0.08] dark:bg-[#14070B]/75'

export const ACTIVITY_GOLD_SPIN_BUTTON_CLASS =
  'relative inline-flex h-[52px] min-w-[236px] cursor-pointer items-center justify-center gap-2 overflow-hidden rounded-full border border-[#FFF9DC]/90 bg-gradient-to-b from-[#FFF3C4] via-[#F7CA59] to-[#DF9A26] px-8 text-[15px] font-bold tracking-wide text-[#6E1018] shadow-[0_5px_0_#9E5F0B,0_16px_32px_-8px_rgb(64_6_12/0.58),inset_0_1px_1px_rgb(255_255_255/0.88)] transition-[transform,filter,box-shadow] duration-150 hover:-translate-y-0.5 hover:brightness-[1.04] hover:shadow-[0_6px_0_#9E5F0B,0_20px_38px_-8px_rgb(64_6_12/0.64),inset_0_1px_1px_rgb(255_255_255/0.92)] focus-visible:ring-4 focus-visible:ring-amber-200/75 focus-visible:outline-none active:translate-y-[3px] active:shadow-[0_2px_0_#9E5F0B,0_8px_18px_-6px_rgb(64_6_12/0.5)] disabled:pointer-events-none disabled:opacity-60 disabled:shadow-[0_4px_0_rgb(120_53_15/0.5)]'

export const ACTIVITY_CRIMSON_BUTTON_CLASS =
  'inline-flex h-10 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-amber-200/40 bg-gradient-to-b from-[#E12D39] via-[#C81E2B] to-[#9E1422] px-6 text-[13.5px] font-semibold text-amber-50 shadow-[0_8px_22px_-6px_rgb(200_30_43/0.58),inset_0_1px_0_rgb(255_255_255/0.26)] transition-[transform,filter,box-shadow] duration-150 hover:-translate-y-px hover:brightness-105 hover:shadow-[0_10px_26px_-6px_rgb(200_30_43/0.66)] focus-visible:ring-2 focus-visible:ring-red-400/60 focus-visible:outline-none active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50'

export const ACTIVITY_OUTLINE_BUTTON_CLASS =
  'inline-flex h-8 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-red-200/90 bg-red-50/75 px-3.5 text-xs font-semibold text-[#B91C1C] shadow-[0_1px_2px_rgb(153_27_27/0.06)] transition-[background-color,border-color,color,transform] duration-150 hover:border-[#C81E2B] hover:bg-[#C81E2B] hover:text-amber-50 focus-visible:ring-2 focus-visible:ring-red-400/50 focus-visible:outline-none active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 dark:border-amber-300/25 dark:bg-red-950/55 dark:text-amber-200 dark:hover:border-amber-300/45 dark:hover:bg-[#C81E2B] dark:hover:text-amber-50'

export const ACTIVITY_DIALOG_CONTENT_CLASS =
  'flex max-h-[min(88vh,44rem)] w-full flex-col gap-0 overflow-hidden rounded-[22px] border border-amber-300/55 bg-[#FFFDFB]/98 p-0 ring-0 shadow-[0_28px_72px_-16px_rgb(92_12_20/0.32),0_4px_18px_-4px_rgb(153_27_27/0.12)] backdrop-blur-2xl sm:max-w-[440px] dark:border-amber-300/22 dark:bg-[#1E0C11]/98 dark:shadow-[0_32px_80px_-16px_rgb(0_0_0/0.8),inset_0_1px_0_rgb(253_230_138/0.1)]'

export const ACTIVITY_DIALOG_FOOTER_CLASS =
  'mx-0 mb-0 gap-2.5 rounded-none border-t border-red-200/50 bg-[#FFF7F3]/80 px-6 py-4 dark:border-amber-200/10 dark:bg-[#16080C]/85'
