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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  CheckCircle2,
  Plus,
  Save,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  extractActivityErrorMessage,
  updateAdminActivityPrizes,
  uploadActivityPrizeImage,
} from '@/features/activity/api'
import { PrizeImage } from '@/features/activity/components/prize-image'
import {
  ACTIVITY_QUERY_KEYS,
  ACTIVITY_WHEEL_PALETTE,
} from '@/features/activity/constants'
import type {
  ActivityPrize,
  ActivityPrizePayload,
  ActivityPrizeType,
} from '@/features/activity/types'
import { formatQuotaWithCurrency } from '@/lib/currency'

type EditablePrize = {
  localKey: string
  id: number
  version: number
  name: string
  description: string
  type: ActivityPrizeType
  quota: string
  probability: string
  unlimited_stock: boolean
  total_stock: string
  remaining_stock: string
  original_total_stock: number
  original_remaining_stock: number
  original_unlimited_stock: boolean
  remaining_manually_edited: boolean
  image_id: number
  color: string
}

type PrizePoolTabProps = {
  prizes: ActivityPrize[]
}

function toEditableList(prizes: ActivityPrize[]): EditablePrize[] {
  return prizes.map((p, idx) => ({
    localKey: `existing-${p.id}-${idx}`,
    id: p.id,
    version: p.version ?? 1,
    name: p.name,
    description: p.description,
    type: p.type,
    quota: String(p.quota),
    probability: String(p.probability),
    unlimited_stock: p.unlimited_stock,
    total_stock: p.total_stock >= 0 ? String(p.total_stock) : '10',
    remaining_stock: p.remaining_stock >= 0 ? String(p.remaining_stock) : '10',
    original_total_stock: p.total_stock,
    original_remaining_stock: p.remaining_stock,
    original_unlimited_stock: p.unlimited_stock,
    remaining_manually_edited: false,
    image_id: p.image_id,
    color:
      p.color || ACTIVITY_WHEEL_PALETTE[idx % ACTIVITY_WHEEL_PALETTE.length],
  }))
}

export function PrizePoolTab(props: PrizePoolTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [items, setItems] = useState<EditablePrize[]>(() =>
    toEditableList(props.prizes)
  )
  const [uploadingKey, setUploadingKey] = useState<string | null>(null)

  useEffect(() => {
    setItems(toEditableList(props.prizes))
  }, [props.prizes])

  const saveMutation = useMutation({
    mutationFn: updateAdminActivityPrizes,
    onSuccess: () => {
      toast.success(t('Prize pool saved'))
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminConfig,
      })
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.overview,
      })
    },
    onError: (err) => {
      toast.error(
        extractActivityErrorMessage(err, t('Failed to save prize pool'))
      )
      const status = (err as { response?: { status?: number } })?.response
        ?.status
      if (status === 409) {
        void queryClient.invalidateQueries({
          queryKey: ACTIVITY_QUERY_KEYS.adminConfig,
        })
      }
    },
  })

  const totalBps = items.reduce((acc, item) => {
    const num = Number(item.probability)
    if (!Number.isFinite(num) || num < 0) return acc
    return acc + Math.round(num * 100)
  }, 0)
  const totalProbability = totalBps / 100
  const isProbabilityExact = totalBps === 10000

  const hasFiniteStock = items.some(
    (item) => item.type !== 'thanks' && !item.unlimited_stock
  )
  const hasThanksFallback = items.some((item) => item.type === 'thanks')
  const missingThanksFallback = hasFiniteStock && !hasThanksFallback

  const updateItem = (localKey: string, patch: Partial<EditablePrize>) => {
    setItems((prev) =>
      prev.map((item) =>
        item.localKey === localKey ? { ...item, ...patch } : item
      )
    )
  }

  const moveItem = (index: number, direction: -1 | 1) => {
    const nextIdx = index + direction
    if (nextIdx < 0 || nextIdx >= items.length) return
    setItems((prev) => {
      const next = [...prev]
      const [moved] = next.splice(index, 1)
      next.splice(nextIdx, 0, moved)
      return next
    })
  }

  const addPrize = (type: ActivityPrizeType) => {
    const idx = items.length
    const isThanks = type === 'thanks'
    setItems((prev) => [
      ...prev,
      {
        localKey: `new-${Date.now()}-${idx}`,
        id: 0,
        version: 1,
        name: isThanks ? t('Thanks for playing') : '',
        description: '',
        type,
        quota: type === 'quota' ? '500000' : '0',
        probability: '0',
        unlimited_stock: isThanks,
        total_stock: '10',
        remaining_stock: '10',
        original_total_stock: -1,
        original_remaining_stock: -1,
        original_unlimited_stock: isThanks,
        remaining_manually_edited: false,
        image_id: 0,
        color: isThanks
          ? '#64748B'
          : ACTIVITY_WHEEL_PALETTE[idx % ACTIVITY_WHEEL_PALETTE.length],
      },
    ])
  }

  const handleImageFile = async (localKey: string, file: File | undefined) => {
    if (!file) return
    setUploadingKey(localKey)
    try {
      const uploaded = await uploadActivityPrizeImage(file)
      updateItem(localKey, { image_id: uploaded.id })
      toast.success(t('Image uploaded'))
    } catch (err) {
      toast.error(extractActivityErrorMessage(err, t('Failed to upload image')))
    } finally {
      setUploadingKey(null)
    }
  }

  const handleSave = () => {
    if (items.length === 0) {
      toast.error(t('Please add at least one prize'))
      return
    }
    if (!isProbabilityExact) {
      toast.error(t('Total probability must equal exactly 100.00%'))
      return
    }
    if (missingThanksFallback) {
      toast.error(
        t(
          'At least one "Thanks" sector is required when any prize has limited stock'
        )
      )
      return
    }

    const payloads: ActivityPrizePayload[] = []
    for (const item of items) {
      const trimmedName = item.name.trim()
      if (!trimmedName) {
        toast.error(t('Every prize must have a name'))
        return
      }
      const prob = Number(item.probability)
      if (!Number.isFinite(prob) || prob < 0 || prob > 100) {
        toast.error(t('Invalid probability value'))
        return
      }
      const isThanks = item.type === 'thanks'
      const unlimited = isThanks || item.unlimited_stock
      const totalStock = unlimited
        ? -1
        : Math.max(0, Math.floor(Number(item.total_stock) || 0))
      const remainingStock = unlimited
        ? -1
        : Math.max(0, Math.floor(Number(item.remaining_stock) || 0))
      if (!unlimited && remainingStock > totalStock) {
        toast.error(
          t('Remaining stock cannot exceed total stock for "{{name}}"', {
            name: trimmedName,
          })
        )
        return
      }
      const quota =
        item.type === 'quota'
          ? Math.max(0, Math.floor(Number(item.quota) || 0))
          : 0
      if (item.type === 'quota' && quota <= 0) {
        toast.error(
          t('Quota prize "{{name}}" must have a positive quota amount', {
            name: trimmedName,
          })
        )
        return
      }

      const isExisting = item.id > 0
      const stockModeChanged =
        isExisting && item.original_unlimited_stock !== unlimited
      const stockEdited =
        isExisting && (stockModeChanged || item.remaining_manually_edited)

      payloads.push({
        id: item.id,
        name: trimmedName,
        description: item.description.trim(),
        type: item.type,
        quota,
        probability: prob,
        unlimited_stock: unlimited,
        total_stock: totalStock,
        remaining_stock: remainingStock,
        image_id: item.image_id,
        color: item.color,
        expected_version: isExisting ? item.version : undefined,
        stock_edited: stockEdited,
      })
    }

    saveMutation.mutate(payloads)
  }

  const prizeTypeLabels: Record<ActivityPrizeType, string> = {
    manual: t('Manual Redeem Gift'),
    quota: t('Account Quota Reward'),
    thanks: t('Thanks (No Prize)'),
  }

  return (
    <div className='space-y-4'>
      {/* Probability validation header */}
      <Card>
        <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
          <div>
            <CardTitle className='text-base'>{t('Wheel Prize Pool')}</CardTitle>
            <CardDescription>
              {t(
                'All sector probabilities must sum to exactly 100.00%. When a limited-stock prize runs out, hits automatically degrade to a "Thanks" sector.'
              )}
            </CardDescription>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Badge
              variant='secondary'
              className={
                isProbabilityExact
                  ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                  : 'bg-destructive/15 text-destructive'
              }
            >
              {isProbabilityExact ? (
                <CheckCircle2 aria-hidden='true' className='mr-1 size-3.5' />
              ) : (
                <AlertTriangle aria-hidden='true' className='mr-1 size-3.5' />
              )}
              {t('Total Probability: {{percent}}%', {
                percent: totalProbability.toFixed(2),
              })}
            </Badge>
            <Button
              type='button'
              size='sm'
              variant='outline'
              className='gap-1'
              onClick={() => addPrize('manual')}
            >
              <Plus aria-hidden='true' className='size-3.5' />
              {t('Add Gift')}
            </Button>
            <Button
              type='button'
              size='sm'
              variant='outline'
              className='gap-1'
              onClick={() => addPrize('quota')}
            >
              <Plus aria-hidden='true' className='size-3.5' />
              {t('Add Quota')}
            </Button>
            <Button
              type='button'
              size='sm'
              variant='outline'
              className='gap-1'
              onClick={() => addPrize('thanks')}
            >
              <Plus aria-hidden='true' className='size-3.5' />
              {t('Add Thanks')}
            </Button>
          </div>
        </CardHeader>
      </Card>

      {missingThanksFallback && (
        <Alert variant='destructive'>
          <AlertDescription>
            {t(
              'You have limited-stock prizes configured. Please include at least one "Thanks" sector so depleted prizes can safely degrade.'
            )}
          </AlertDescription>
        </Alert>
      )}

      {items.length === 0 ? (
        <Card>
          <CardContent className='text-muted-foreground py-12 text-center text-sm'>
            {t('No prizes yet. Click a button above to add wheel sectors.')}
          </CardContent>
        </Card>
      ) : (
        <div className='space-y-3'>
          {items.map((item, idx) => {
            const isThanks = item.type === 'thanks'
            const isQuota = item.type === 'quota'
            const parsedQuota = Math.max(0, Math.floor(Number(item.quota) || 0))
            const isUploading = uploadingKey === item.localKey

            return (
              <Card key={item.localKey}>
                <CardContent className='space-y-4 pt-5'>
                  <div className='flex flex-wrap items-center justify-between gap-2 border-b pb-3'>
                    <div className='flex items-center gap-2'>
                      <Badge variant='outline'>#{idx + 1}</Badge>
                      <span
                        className='size-4 rounded-full border'
                        style={{ backgroundColor: item.color }}
                      />
                      <span className='text-sm font-medium'>
                        {item.name.trim() || t('Untitled Prize')}
                      </span>
                    </div>
                    <div className='flex items-center gap-1'>
                      <Button
                        type='button'
                        size='icon'
                        variant='ghost'
                        aria-label={t('Move up')}
                        disabled={idx === 0}
                        onClick={() => moveItem(idx, -1)}
                      >
                        <ArrowUp className='size-4' />
                      </Button>
                      <Button
                        type='button'
                        size='icon'
                        variant='ghost'
                        aria-label={t('Move down')}
                        disabled={idx === items.length - 1}
                        onClick={() => moveItem(idx, 1)}
                      >
                        <ArrowDown className='size-4' />
                      </Button>
                      <Button
                        type='button'
                        size='icon'
                        variant='ghost'
                        aria-label={t('Remove prize')}
                        className='text-destructive hover:text-destructive'
                        onClick={() =>
                          setItems((prev) =>
                            prev.filter((p) => p.localKey !== item.localKey)
                          )
                        }
                      >
                        <Trash2 className='size-4' />
                      </Button>
                    </div>
                  </div>

                  <div className='grid gap-4 md:grid-cols-12'>
                    {/* Image uploader */}
                    <div className='flex flex-col items-center gap-2 md:col-span-2'>
                      <PrizeImage
                        imageId={item.image_id}
                        name={item.name || t('Prize')}
                        type={item.type}
                        className='size-16 rounded-xl'
                      />
                      <div className='flex items-center gap-1'>
                        <label className='hover:bg-accent inline-flex cursor-pointer items-center gap-1 rounded-md border px-2.5 py-1 text-xs font-medium'>
                          <Upload aria-hidden='true' className='size-3.5' />
                          {isUploading ? t('Uploading...') : t('Upload')}
                          <input
                            type='file'
                            accept='image/png,image/jpeg,image/gif,image/webp'
                            className='sr-only'
                            disabled={isUploading}
                            onChange={(e) => {
                              const file = e.target.files?.[0]
                              e.target.value = ''
                              void handleImageFile(item.localKey, file)
                            }}
                          />
                        </label>
                        {item.image_id > 0 && (
                          <Button
                            type='button'
                            size='icon'
                            variant='ghost'
                            className='size-7'
                            aria-label={t('Remove image')}
                            onClick={() =>
                              updateItem(item.localKey, { image_id: 0 })
                            }
                          >
                            <X className='size-3.5' />
                          </Button>
                        )}
                      </div>
                    </div>

                    {/* Core fields */}
                    <div className='grid gap-3 sm:grid-cols-2 md:col-span-10 lg:grid-cols-4'>
                      <div className='space-y-1.5'>
                        <Label htmlFor={`prize-name-${item.localKey}`}>
                          {t('Prize Name')}
                        </Label>
                        <Input
                          id={`prize-name-${item.localKey}`}
                          data-prize-field='name'
                          value={item.name}
                          onChange={(e) =>
                            updateItem(item.localKey, { name: e.target.value })
                          }
                          placeholder={t('e.g. Mechanical Keyboard')}
                          maxLength={128}
                        />
                      </div>

                      <div className='space-y-1.5'>
                        <Label>{t('Prize Type')}</Label>
                        <Select
                          value={item.type}
                          onValueChange={(value) => {
                            if (
                              value === 'manual' ||
                              value === 'quota' ||
                              value === 'thanks'
                            ) {
                              updateItem(item.localKey, {
                                type: value,
                                unlimited_stock:
                                  value === 'thanks'
                                    ? true
                                    : item.unlimited_stock,
                              })
                            }
                          }}
                        >
                          <SelectTrigger className='w-full'>
                            <SelectValue>
                              {prizeTypeLabels[item.type]}
                            </SelectValue>
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value='manual'>
                              {t('Manual Redeem Gift')}
                            </SelectItem>
                            <SelectItem value='quota'>
                              {t('Account Quota Reward')}
                            </SelectItem>
                            <SelectItem value='thanks'>
                              {t('Thanks (No Prize)')}
                            </SelectItem>
                          </SelectContent>
                        </Select>
                      </div>

                      <div className='space-y-1.5'>
                        <Label htmlFor={`prize-prob-${item.localKey}`}>
                          {t('Drop Rate (%)')}
                        </Label>
                        <Input
                          id={`prize-prob-${item.localKey}`}
                          data-prize-field='probability'
                          type='number'
                          step='0.01'
                          min={0}
                          max={100}
                          value={item.probability}
                          onChange={(e) =>
                            updateItem(item.localKey, {
                              probability: e.target.value,
                            })
                          }
                        />
                      </div>

                      <div className='space-y-1.5'>
                        <Label htmlFor={`prize-color-${item.localKey}`}>
                          {t('Sector Color')}
                        </Label>
                        <div className='flex items-center gap-2'>
                          <input
                            type='color'
                            aria-label={t('Sector Color')}
                            value={item.color}
                            onChange={(e) =>
                              updateItem(item.localKey, {
                                color: e.target.value,
                              })
                            }
                            className='h-8 w-10 cursor-pointer rounded border bg-transparent p-0.5'
                          />
                          <Input
                            id={`prize-color-${item.localKey}`}
                            data-prize-field='color'
                            value={item.color}
                            onChange={(e) =>
                              updateItem(item.localKey, {
                                color: e.target.value,
                              })
                            }
                            className='font-mono text-xs'
                            maxLength={7}
                          />
                        </div>
                      </div>

                      <div className='space-y-1.5 sm:col-span-2'>
                        <Label htmlFor={`prize-desc-${item.localKey}`}>
                          {t('Description (Optional)')}
                        </Label>
                        <Input
                          id={`prize-desc-${item.localKey}`}
                          data-prize-field='description'
                          value={item.description}
                          onChange={(e) =>
                            updateItem(item.localKey, {
                              description: e.target.value,
                            })
                          }
                          placeholder={t('Short text displayed on prize card')}
                          maxLength={512}
                        />
                      </div>

                      {isQuota && (
                        <div className='space-y-1.5 sm:col-span-2'>
                          <Label htmlFor={`prize-quota-${item.localKey}`}>
                            {t('Reward Quota Amount')}
                          </Label>
                          <Input
                            id={`prize-quota-${item.localKey}`}
                            data-prize-field='quota'
                            type='number'
                            min={1}
                            value={item.quota}
                            onChange={(e) =>
                              updateItem(item.localKey, {
                                quota: e.target.value,
                              })
                            }
                          />
                          <p className='text-muted-foreground text-xs'>
                            {parsedQuota > 0
                              ? t('Equivalent: {{amount}}', {
                                  amount: formatQuotaWithCurrency(parsedQuota),
                                })
                              : t('Enter a positive quota value')}
                          </p>
                        </div>
                      )}

                      {!isThanks && (
                        <div className='flex flex-wrap items-end gap-4 sm:col-span-2 lg:col-span-4'>
                          <div className='flex items-center gap-2 pb-1.5'>
                            <Switch
                              id={`unlimited-${item.localKey}`}
                              checked={item.unlimited_stock}
                              onCheckedChange={(checked) =>
                                updateItem(item.localKey, {
                                  unlimited_stock: checked,
                                })
                              }
                            />
                            <Label
                              htmlFor={`unlimited-${item.localKey}`}
                              className='text-sm'
                            >
                              {t('Unlimited Stock')}
                            </Label>
                          </div>

                          {!item.unlimited_stock && (
                            <>
                              <div className='space-y-1.5'>
                                <Label htmlFor={`prize-total-${item.localKey}`}>
                                  {t('Total Stock')}
                                </Label>
                                <Input
                                  id={`prize-total-${item.localKey}`}
                                  data-prize-field='total_stock'
                                  type='number'
                                  min={0}
                                  value={item.total_stock}
                                  onChange={(e) => {
                                    const raw = e.target.value
                                    const nextTotal = Math.max(
                                      0,
                                      Math.floor(Number(raw) || 0)
                                    )
                                    if (
                                      item.id > 0 &&
                                      item.original_total_stock >= 0 &&
                                      !item.remaining_manually_edited
                                    ) {
                                      const diff =
                                        nextTotal - item.original_total_stock
                                      const nextRemaining = Math.max(
                                        0,
                                        item.original_remaining_stock + diff
                                      )
                                      updateItem(item.localKey, {
                                        total_stock: raw,
                                        remaining_stock: String(nextRemaining),
                                      })
                                    } else {
                                      updateItem(item.localKey, {
                                        total_stock: raw,
                                      })
                                    }
                                  }}
                                  className='w-28'
                                />
                              </div>
                              <div className='space-y-1.5'>
                                <Label
                                  htmlFor={`prize-remaining-${item.localKey}`}
                                >
                                  {t('Remaining Stock')}
                                </Label>
                                <Input
                                  id={`prize-remaining-${item.localKey}`}
                                  data-prize-field='remaining_stock'
                                  type='number'
                                  min={0}
                                  value={item.remaining_stock}
                                  onChange={(e) =>
                                    updateItem(item.localKey, {
                                      remaining_stock: e.target.value,
                                      remaining_manually_edited: true,
                                    })
                                  }
                                  className='w-28'
                                />
                              </div>
                            </>
                          )}
                        </div>
                      )}
                    </div>
                  </div>
                </CardContent>
              </Card>
            )
          })}
        </div>
      )}

      <div className='flex justify-end'>
        <Button
          type='button'
          disabled={
            saveMutation.isPending ||
            !isProbabilityExact ||
            missingThanksFallback
          }
          onClick={handleSave}
          className='gap-1.5'
        >
          <Save aria-hidden='true' className='size-4' />
          {t('Save Prize Pool')}
        </Button>
      </div>
    </div>
  )
}
