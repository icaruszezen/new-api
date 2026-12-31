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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { CheckCircle2, RotateCcw, Search, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  claimActivityRecord,
  extractActivityErrorMessage,
  getAdminActivityRecords,
  revokeActivityRecordClaim,
  verifyActivityRedeemCode,
} from '@/features/activity/api'
import { PrizeImage } from '@/features/activity/components/prize-image'
import {
  ACTIVITY_CLAIM_STATUS,
  ACTIVITY_QUERY_KEYS,
} from '@/features/activity/constants'
import type {
  ActivityDrawRecord,
  ActivityPrize,
} from '@/features/activity/types'
import { formatQuotaWithCurrency } from '@/lib/currency'
import dayjs from '@/lib/dayjs'

type RecordsVerificationTabProps = {
  prizes: ActivityPrize[]
  currentRoundId: number
}

const PAGE_SIZE = 15

function ClaimStatusBadge(props: { record: ActivityDrawRecord }) {
  const { t } = useTranslation()
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.CLAIMED) {
    return (
      <Badge
        variant='secondary'
        className='bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
      >
        {t('Claimed')}
      </Badge>
    )
  }
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.AUTO_ISSUED) {
    return (
      <Badge
        variant='secondary'
        className='bg-sky-500/15 text-sky-700 dark:text-sky-300'
      >
        {t('Auto Issued')}
      </Badge>
    )
  }
  if (props.record.claim_status === ACTIVITY_CLAIM_STATUS.PENDING) {
    return (
      <Badge
        variant='secondary'
        className='bg-amber-500/15 text-amber-700 dark:text-amber-300'
      >
        {t('Pending Claim')}
      </Badge>
    )
  }
  return <Badge variant='outline'>{t('Thanks')}</Badge>
}

export function RecordsVerificationTab(props: RecordsVerificationTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  // Fast redeem code verification state
  const [codeInput, setCodeInput] = useState('')
  const [verifiedRecord, setVerifiedRecord] =
    useState<ActivityDrawRecord | null>(null)
  const [verifyRemark, setVerifyRemark] = useState('')

  // Filter & pagination state
  const [page, setPage] = useState(1)
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [claimStatusFilter, setClaimStatusFilter] = useState<string>('all')
  const [prizeIdFilter, setPrizeIdFilter] = useState<string>('all')
  const [roundFilter, setRoundFilter] = useState<string>('')
  const [onlyWinners, setOnlyWinners] = useState(true)

  // Modal state for claiming / revoking from table or verification card
  const [actionModal, setActionModal] = useState<{
    mode: 'claim' | 'revoke'
    record: ActivityDrawRecord
  } | null>(null)
  const [actionRemark, setActionRemark] = useState('')

  const statusParam =
    claimStatusFilter === 'all' ? undefined : Number(claimStatusFilter)
  const prizeIdParam =
    prizeIdFilter === 'all' ? undefined : Number(prizeIdFilter)
  const roundParam =
    roundFilter.trim() !== '' && Number(roundFilter) > 0
      ? Number(roundFilter)
      : undefined

  const recordsQuery = useQuery({
    queryKey: [
      ...ACTIVITY_QUERY_KEYS.adminRecords,
      {
        page,
        keyword,
        statusParam,
        prizeIdParam,
        roundParam,
        onlyWinners,
      },
    ],
    queryFn: () =>
      getAdminActivityRecords({
        p: page,
        page_size: PAGE_SIZE,
        keyword: keyword || undefined,
        claim_status: statusParam,
        prize_id: prizeIdParam,
        round_id: roundParam,
        only_winners: onlyWinners,
      }),
    placeholderData: keepPreviousData,
  })

  const verifyMutation = useMutation({
    mutationFn: (code: string) => verifyActivityRedeemCode(code),
    onSuccess: (record) => {
      setVerifiedRecord(record)
      setVerifyRemark('')
    },
    onError: (err) => {
      setVerifiedRecord(null)
      toast.error(
        extractActivityErrorMessage(err, t('Redeem code not found or invalid'))
      )
    },
  })

  const claimMutation = useMutation({
    mutationFn: (params: { recordId: number; remark: string }) =>
      claimActivityRecord(params.recordId, params.remark),
    onSuccess: (updated) => {
      toast.success(t('Marked as claimed'))
      if (verifiedRecord && verifiedRecord.id === updated.id) {
        setVerifiedRecord(updated)
      }
      setActionModal(null)
      setActionRemark('')
      setVerifyRemark('')
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminRecords,
      })
    },
    onError: (err) => {
      toast.error(
        extractActivityErrorMessage(err, t('Failed to mark as claimed'))
      )
    },
  })

  const revokeMutation = useMutation({
    mutationFn: (params: { recordId: number; remark: string }) =>
      revokeActivityRecordClaim(params.recordId, params.remark),
    onSuccess: (updated) => {
      toast.success(t('Claim status revoked'))
      if (verifiedRecord && verifiedRecord.id === updated.id) {
        setVerifiedRecord(updated)
      }
      setActionModal(null)
      setActionRemark('')
      void queryClient.invalidateQueries({
        queryKey: ACTIVITY_QUERY_KEYS.adminRecords,
      })
    },
    onError: (err) => {
      toast.error(extractActivityErrorMessage(err, t('Failed to revoke claim')))
    },
  })

  const items = recordsQuery.data?.items ?? []
  const total = recordsQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const statusLabels: Record<string, string> = {
    all: t('All Statuses'),
    [String(ACTIVITY_CLAIM_STATUS.PENDING)]: t('Pending Claim'),
    [String(ACTIVITY_CLAIM_STATUS.CLAIMED)]: t('Claimed'),
    [String(ACTIVITY_CLAIM_STATUS.AUTO_ISSUED)]: t('Auto Issued'),
    [String(ACTIVITY_CLAIM_STATUS.NONE)]: t('Thanks'),
  }

  let selectedPrizeLabel = t('All Prizes')
  if (prizeIdFilter !== 'all') {
    const matchedPrize = props.prizes.find(
      (p) => String(p.id) === prizeIdFilter
    )
    if (matchedPrize) {
      selectedPrizeLabel = matchedPrize.name
    }
  }

  return (
    <div className='space-y-6'>
      {/* Fast redeem code verification */}
      <Card>
        <CardHeader>
          <CardTitle className='flex items-center gap-2 text-base'>
            <ShieldCheck aria-hidden='true' className='size-4 text-amber-500' />
            {t('Redeem Code Verification')}
          </CardTitle>
          <CardDescription>
            {t(
              'Enter the redeem code provided by the winner to verify prize details and mark as issued.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          <form
            className='flex flex-col gap-2 sm:flex-row'
            onSubmit={(e) => {
              e.preventDefault()
              const trimmed = codeInput.trim()
              if (!trimmed) {
                toast.error(t('Please enter a redeem code'))
                return
              }
              verifyMutation.mutate(trimmed)
            }}
          >
            <Input
              value={codeInput}
              onChange={(e) => setCodeInput(e.target.value)}
              placeholder={t('Enter redeem code, e.g. ACT-XXXX-XXXX')}
              className='font-mono sm:max-w-sm'
            />
            <Button
              type='submit'
              disabled={verifyMutation.isPending}
              className='gap-1.5'
            >
              <Search aria-hidden='true' className='size-4' />
              {t('Verify Code')}
            </Button>
          </form>

          {verifiedRecord && (
            <div className='bg-muted/30 space-y-4 rounded-xl border p-4'>
              <div className='flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between'>
                <div className='flex items-center gap-3'>
                  <PrizeImage
                    imageId={verifiedRecord.prize_image_id}
                    name={verifiedRecord.prize_name}
                    type={verifiedRecord.prize_type}
                    isFallback={Boolean(verifiedRecord.is_fallback)}
                    className='size-14 rounded-lg'
                  />
                  <div className='space-y-1'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <p className='font-semibold'>
                        {verifiedRecord.prize_name || t('Guaranteed Prize')}
                      </p>
                      <ClaimStatusBadge record={verifiedRecord} />
                      {verifiedRecord.is_fallback && (
                        <Badge
                          variant='secondary'
                          className='bg-teal-500/15 text-teal-700 dark:text-teal-300'
                        >
                          {t('Guaranteed')}
                        </Badge>
                      )}
                      <Badge variant='outline'>
                        {t('Round {{round}}', {
                          round: verifiedRecord.round_id,
                        })}
                      </Badge>
                    </div>
                    <p className='text-muted-foreground text-xs'>
                      {t('Winner')}:{' '}
                      <span className='text-foreground font-medium'>
                        {verifiedRecord.username ||
                          `#${verifiedRecord.user_id}`}
                      </span>{' '}
                      (ID: {verifiedRecord.user_id}) ·{' '}
                      {dayjs
                        .unix(verifiedRecord.created_time)
                        .format('YYYY-MM-DD HH:mm:ss')}
                    </p>
                    {verifiedRecord.redeem_code && (
                      <div className='flex items-center gap-1.5'>
                        <code className='bg-background rounded border px-2 py-0.5 font-mono text-xs font-semibold whitespace-nowrap'>
                          {verifiedRecord.redeem_code}
                        </code>
                        <CopyButton value={verifiedRecord.redeem_code} />
                      </div>
                    )}
                  </div>
                </div>

                <div className='flex shrink-0 items-center gap-2'>
                  {verifiedRecord.claim_status ===
                    ACTIVITY_CLAIM_STATUS.CLAIMED && (
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      className='gap-1.5'
                      onClick={() => {
                        setActionRemark('')
                        setActionModal({
                          mode: 'revoke',
                          record: verifiedRecord,
                        })
                      }}
                    >
                      <RotateCcw aria-hidden='true' className='size-3.5' />
                      {t('Revoke Claim')}
                    </Button>
                  )}
                </div>
              </div>

              {verifiedRecord.claim_status ===
                ACTIVITY_CLAIM_STATUS.PENDING && (
                <div className='flex flex-col gap-2 border-t pt-3 sm:flex-row sm:items-center'>
                  <Input
                    value={verifyRemark}
                    onChange={(e) => setVerifyRemark(e.target.value)}
                    placeholder={t(
                      'Optional delivery remark (e.g. tracking number or notes)'
                    )}
                    className='flex-1'
                  />
                  <Button
                    type='button'
                    disabled={claimMutation.isPending}
                    className='gap-1.5'
                    onClick={() =>
                      claimMutation.mutate({
                        recordId: verifiedRecord.id,
                        remark: verifyRemark.trim(),
                      })
                    }
                  >
                    <CheckCircle2 aria-hidden='true' className='size-4' />
                    {t('Confirm Claim & Issue')}
                  </Button>
                </div>
              )}

              {verifiedRecord.claim_status ===
                ACTIVITY_CLAIM_STATUS.CLAIMED && (
                <p className='text-muted-foreground border-t pt-2 text-xs'>
                  {t('Claimed by {{operator}} at {{time}}', {
                    operator:
                      verifiedRecord.claimed_by_name ||
                      `#${verifiedRecord.claimed_by}`,
                    time: verifiedRecord.claimed_time
                      ? dayjs
                          .unix(verifiedRecord.claimed_time)
                          .format('YYYY-MM-DD HH:mm:ss')
                      : '-',
                  })}
                  {verifiedRecord.claim_remark
                    ? ` · ${verifiedRecord.claim_remark}`
                    : ''}
                </p>
              )}

              {verifiedRecord.revoked_time > 0 && (
                <p className='text-muted-foreground text-xs'>
                  {t('Last revoked by {{operator}} at {{time}}: {{reason}}', {
                    operator:
                      verifiedRecord.revoked_by_name ||
                      `#${verifiedRecord.revoked_by}`,
                    time: dayjs
                      .unix(verifiedRecord.revoked_time)
                      .format('YYYY-MM-DD HH:mm:ss'),
                    reason: verifiedRecord.revoke_remark || '-',
                  })}
                </p>
              )}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Winning records table */}
      <Card>
        <CardHeader>
          <CardTitle className='text-base'>{t('Winning Records')}</CardTitle>
          <CardDescription>
            {t(
              'Filter by username, redeem code, prize, status, or round. Current round: #{{round}}',
              { round: props.currentRoundId }
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='flex flex-wrap items-center gap-2'>
            <form
              className='flex items-center gap-2'
              onSubmit={(e) => {
                e.preventDefault()
                setKeyword(keywordInput.trim())
                setPage(1)
              }}
            >
              <Input
                value={keywordInput}
                onChange={(e) => setKeywordInput(e.target.value)}
                placeholder={t('Username, redeem code, or prize')}
                className='w-56'
              />
              <Button type='submit' size='sm' variant='outline'>
                {t('Search')}
              </Button>
            </form>

            <Select
              value={claimStatusFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setClaimStatusFilter(value)
                  if (value === String(ACTIVITY_CLAIM_STATUS.NONE)) {
                    setOnlyWinners(false)
                  }
                  setPage(1)
                }
              }}
            >
              <SelectTrigger className='w-40'>
                <SelectValue>
                  {statusLabels[claimStatusFilter] ?? t('All Statuses')}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('All Statuses')}</SelectItem>
                <SelectItem value={String(ACTIVITY_CLAIM_STATUS.PENDING)}>
                  {t('Pending Claim')}
                </SelectItem>
                <SelectItem value={String(ACTIVITY_CLAIM_STATUS.CLAIMED)}>
                  {t('Claimed')}
                </SelectItem>
                <SelectItem value={String(ACTIVITY_CLAIM_STATUS.AUTO_ISSUED)}>
                  {t('Auto Issued')}
                </SelectItem>
                <SelectItem value={String(ACTIVITY_CLAIM_STATUS.NONE)}>
                  {t('Thanks')}
                </SelectItem>
              </SelectContent>
            </Select>

            <Select
              value={prizeIdFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setPrizeIdFilter(value)
                  setPage(1)
                }
              }}
            >
              <SelectTrigger className='w-44'>
                <SelectValue>{selectedPrizeLabel}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>{t('All Prizes')}</SelectItem>
                {props.prizes.map((p) => (
                  <SelectItem key={p.id} value={String(p.id)}>
                    {p.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Input
              type='number'
              min={1}
              value={roundFilter}
              onChange={(e) => {
                setRoundFilter(e.target.value)
                setPage(1)
              }}
              placeholder={t('Round #')}
              className='w-24'
            />

            <div className='ml-auto flex items-center gap-2'>
              <Switch
                id='admin-activity-only-winners'
                checked={onlyWinners}
                onCheckedChange={(checked) => {
                  setOnlyWinners(checked)
                  if (
                    checked &&
                    claimStatusFilter === String(ACTIVITY_CLAIM_STATUS.NONE)
                  ) {
                    setClaimStatusFilter('all')
                  }
                  setPage(1)
                }}
              />
              <Label htmlFor='admin-activity-only-winners' className='text-sm'>
                {t('Winners only')}
              </Label>
            </div>
          </div>

          {recordsQuery.isLoading && (
            <div className='space-y-3'>
              <Skeleton className='h-12 w-full' />
              <Skeleton className='h-12 w-full' />
              <Skeleton className='h-12 w-full' />
            </div>
          )}
          {!recordsQuery.isLoading && items.length === 0 && (
            <div className='text-muted-foreground rounded-lg border border-dashed py-10 text-center text-sm'>
              {t('No matching records found.')}
            </div>
          )}
          {!recordsQuery.isLoading && items.length > 0 && (
            <div className='space-y-4'>
              <div className='overflow-x-auto'>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('User')}</TableHead>
                      <TableHead>{t('Prize')}</TableHead>
                      <TableHead>{t('Redeem Code')}</TableHead>
                      <TableHead>{t('Status')}</TableHead>
                      <TableHead>{t('Round')}</TableHead>
                      <TableHead>{t('Time')}</TableHead>
                      <TableHead className='text-right'>
                        {t('Actions')}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {items.map((record) => (
                      <TableRow key={record.id}>
                        <TableCell>
                          <div className='min-w-0'>
                            <p className='font-medium'>
                              {record.username || `#${record.user_id}`}
                            </p>
                            <p className='text-muted-foreground text-xs'>
                              ID: {record.user_id}
                            </p>
                          </div>
                        </TableCell>
                        <TableCell>
                          <div className='flex items-center gap-2.5'>
                            <PrizeImage
                              imageId={record.prize_image_id}
                              name={record.prize_name}
                              type={record.prize_type}
                              isFallback={Boolean(record.is_fallback)}
                              className='size-9 rounded-md'
                              iconClassName='size-4'
                            />
                            <div className='min-w-0'>
                              <div className='flex flex-wrap items-center gap-1.5'>
                                <p className='truncate font-medium'>
                                  {record.prize_name || t('Guaranteed Prize')}
                                </p>
                                {record.is_fallback && (
                                  <Badge
                                    variant='secondary'
                                    className='bg-teal-500/15 text-teal-700 dark:text-teal-300'
                                  >
                                    {t('Guaranteed')}
                                  </Badge>
                                )}
                              </div>
                              {(record.prize_type === 'quota' ||
                                record.is_fallback) &&
                                record.prize_quota > 0 && (
                                  <p className='text-muted-foreground text-xs'>
                                    {formatQuotaWithCurrency(
                                      record.prize_quota
                                    )}
                                  </p>
                                )}
                            </div>
                          </div>
                        </TableCell>
                        <TableCell>
                          {record.redeem_code ? (
                            <div className='flex items-center gap-1'>
                              <code className='bg-muted rounded px-1.5 py-0.5 font-mono text-xs font-semibold whitespace-nowrap'>
                                {record.redeem_code}
                              </code>
                              <CopyButton value={record.redeem_code} />
                            </div>
                          ) : (
                            <span className='text-muted-foreground text-xs'>
                              -
                            </span>
                          )}
                        </TableCell>
                        <TableCell>
                          <div className='space-y-1'>
                            <ClaimStatusBadge record={record} />
                            {record.claim_remark &&
                              record.claim_status ===
                                ACTIVITY_CLAIM_STATUS.CLAIMED && (
                                <p className='text-muted-foreground max-w-[200px] truncate text-xs'>
                                  {record.claim_remark}
                                </p>
                              )}
                            {record.revoke_remark &&
                              record.claim_status ===
                                ACTIVITY_CLAIM_STATUS.PENDING && (
                                <p className='text-muted-foreground max-w-[200px] truncate text-xs'>
                                  {t('Revoked: {{reason}}', {
                                    reason: record.revoke_remark,
                                  })}
                                </p>
                              )}
                          </div>
                        </TableCell>
                        <TableCell className='text-muted-foreground text-xs tabular-nums'>
                          #{record.round_id}
                        </TableCell>
                        <TableCell className='text-muted-foreground text-xs whitespace-nowrap'>
                          {dayjs
                            .unix(record.created_time)
                            .format('YYYY-MM-DD HH:mm')}
                        </TableCell>
                        <TableCell className='text-right'>
                          {record.prize_type === 'manual' &&
                            record.claim_status ===
                              ACTIVITY_CLAIM_STATUS.PENDING && (
                              <Button
                                type='button'
                                size='sm'
                                onClick={() => {
                                  setActionRemark('')
                                  setActionModal({ mode: 'claim', record })
                                }}
                              >
                                {t('Mark Claimed')}
                              </Button>
                            )}
                          {record.prize_type === 'manual' &&
                            record.claim_status ===
                              ACTIVITY_CLAIM_STATUS.CLAIMED && (
                              <Button
                                type='button'
                                size='sm'
                                variant='outline'
                                onClick={() => {
                                  setActionRemark('')
                                  setActionModal({ mode: 'revoke', record })
                                }}
                              >
                                {t('Revoke')}
                              </Button>
                            )}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>

              <div className='flex items-center justify-between pt-2'>
                <span className='text-muted-foreground text-xs'>
                  {t('Total {{total}} records · Page {{page}} of {{pages}}', {
                    total,
                    page,
                    pages: totalPages,
                  })}
                </span>
                <div className='flex items-center gap-2'>
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    disabled={page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                  >
                    {t('Previous')}
                  </Button>
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  >
                    {t('Next')}
                  </Button>
                </div>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Claim / Revoke modal */}
      <Dialog
        open={actionModal !== null}
        onOpenChange={(open) => {
          if (!open) {
            setActionModal(null)
            setActionRemark('')
          }
        }}
      >
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>
              {actionModal?.mode === 'revoke'
                ? t('Revoke Claim Status')
                : t('Confirm Prize Claim')}
            </DialogTitle>
            <DialogDescription>
              {actionModal?.mode === 'revoke'
                ? t(
                    'This will revert the record back to Pending Claim. Please provide a reason for auditing.'
                  )
                : t(
                    'Confirm that the prize has been issued to the winner. You may attach an optional remark.'
                  )}
            </DialogDescription>
          </DialogHeader>

          {actionModal && (
            <div className='space-y-3 py-2'>
              <div className='bg-muted/40 rounded-lg border p-3 text-xs'>
                <p className='font-medium'>{actionModal.record.prize_name}</p>
                <p className='text-muted-foreground mt-1'>
                  {t('Winner')}:{' '}
                  {actionModal.record.username ||
                    `#${actionModal.record.user_id}`}{' '}
                  · {actionModal.record.redeem_code}
                </p>
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='activity-claim-action-remark'>
                  {actionModal.mode === 'revoke'
                    ? t('Revocation Reason (Required)')
                    : t('Delivery Remark (Optional)')}
                </Label>
                <Textarea
                  id='activity-claim-action-remark'
                  rows={3}
                  value={actionRemark}
                  onChange={(e) => setActionRemark(e.target.value)}
                  placeholder={
                    actionModal.mode === 'revoke'
                      ? t('Enter why this claim is being revoked')
                      : t('e.g. Sent gift card code via support ticket')
                  }
                />
              </div>
            </div>
          )}

          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => {
                setActionModal(null)
                setActionRemark('')
              }}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              variant={
                actionModal?.mode === 'revoke' ? 'destructive' : 'default'
              }
              disabled={claimMutation.isPending || revokeMutation.isPending}
              onClick={() => {
                if (!actionModal) return
                const trimmed = actionRemark.trim()
                if (actionModal.mode === 'revoke') {
                  if (!trimmed) {
                    toast.error(t('Please enter a revocation reason'))
                    return
                  }
                  revokeMutation.mutate({
                    recordId: actionModal.record.id,
                    remark: trimmed,
                  })
                } else {
                  claimMutation.mutate({
                    recordId: actionModal.record.id,
                    remark: trimmed,
                  })
                }
              }}
            >
              {actionModal?.mode === 'revoke'
                ? t('Confirm Revoke')
                : t('Confirm Claim')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
