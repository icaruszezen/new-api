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
import { Plus, X } from 'lucide-react'
import { type ClipboardEvent, type KeyboardEvent, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import { normalizeResponsesStreamRetryKeywords } from '../lib/channel-form'

export type ResponsesStreamRetryKeywordsInputProps = {
  value: string[]
  onChange: (next: string[]) => void
  disabled?: boolean
  id?: string
  'aria-invalid'?: boolean
}

export function ResponsesStreamRetryKeywordsInput(
  props: ResponsesStreamRetryKeywordsInputProps
) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState('')

  const commitRawText = (raw: string) => {
    const incoming = raw.split(/\r?\n/)
    const next = normalizeResponsesStreamRetryKeywords([
      ...props.value,
      ...incoming,
    ])
    if (next.length !== props.value.length) {
      props.onChange(next)
    }
    setDraft('')
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      if (event.nativeEvent.isComposing || event.keyCode === 229) {
        return
      }
      event.preventDefault()
      if (draft.trim()) {
        commitRawText(draft)
      }
      return
    }
    if (event.key === 'Backspace' && draft === '' && props.value.length > 0) {
      event.preventDefault()
      props.onChange(props.value.slice(0, -1))
    }
  }

  const handleBlur = () => {
    if (draft.trim()) {
      commitRawText(draft)
    }
  }

  const handlePaste = (event: ClipboardEvent<HTMLInputElement>) => {
    const pasted = event.clipboardData.getData('text')
    if (!/[\r\n]/.test(pasted)) {
      return
    }
    event.preventDefault()
    const combined = draft ? `${draft}\n${pasted}` : pasted
    commitRawText(combined)
  }

  const handleRemove = (index: number) => {
    props.onChange(props.value.filter((_, itemIndex) => itemIndex !== index))
  }

  return (
    <div className='space-y-2.5'>
      <div className='flex items-center gap-2'>
        <Input
          id={props.id}
          aria-invalid={props['aria-invalid']}
          disabled={props.disabled}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={handleBlur}
          onKeyDown={handleKeyDown}
          onPaste={handlePaste}
          placeholder={t(
            'e.g., Upstream rate limit exceeded, please retry later'
          )}
          className='flex-1'
        />
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={props.disabled || !draft.trim()}
          onClick={() => commitRawText(draft)}
          className='shrink-0'
        >
          <Plus className='mr-1 size-3.5' aria-hidden='true' />
          {t('Add')}
        </Button>
      </div>

      {props.value.length > 0 && (
        <div
          className='flex flex-wrap gap-1.5'
          role='list'
          aria-label={t('Error Match Keywords')}
        >
          {props.value.map((keyword, index) => (
            <Badge
              key={keyword}
              variant='secondary'
              role='listitem'
              className='max-w-full gap-1 py-1 pr-1 pl-2.5 font-mono text-xs break-all whitespace-normal'
            >
              <span>{keyword}</span>
              <button
                type='button'
                disabled={props.disabled}
                aria-label={t('Remove keyword: {{keyword}}', { keyword })}
                onClick={() => handleRemove(index)}
                className='hover:bg-muted-foreground/20 focus-visible:ring-ring inline-flex size-4 shrink-0 items-center justify-center rounded-full transition-colors focus-visible:ring-1 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50'
              >
                <X className='size-3' aria-hidden='true' />
              </button>
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}
