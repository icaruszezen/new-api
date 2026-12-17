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
import type { PricingModel, TokenUnit } from '@/features/pricing/types'

import { ModelCard } from './model-card'

export type ModelCardGridProps = {
  models: PricingModel[]
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  selectedGroup?: string
  now?: Date
  onSelectModel: (model: PricingModel) => void
}

export function ModelCardGrid(props: ModelCardGridProps) {
  if (props.models.length === 0) {
    return null
  }

  return (
    <div
      data-slot='model-card-grid'
      className='grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3'
    >
      {props.models.map((model) => (
        <ModelCard
          key={model.model_name}
          model={model}
          tokenUnit={props.tokenUnit}
          showRechargePrice={props.showRechargePrice}
          priceRate={props.priceRate}
          usdExchangeRate={props.usdExchangeRate}
          selectedGroup={props.selectedGroup}
          now={props.now}
          onSelect={props.onSelectModel}
        />
      ))}
    </div>
  )
}
