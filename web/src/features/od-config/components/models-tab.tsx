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
  Loader2,
  RefreshCw,
  Search,
  Settings2,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { GroupBadge } from '@/components/group-badge'
import { StatusBadge } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  odConfigQueryKeys,
  refreshODUpstreamModels,
  updateODModel,
  type ODConfigView,
  type ODModelView,
} from '../api'

interface ModelsTabProps {
  config: ODConfigView
  models: ODModelView[]
  availableGroups: string[]
  groupRatios: Record<string, number>
}

type MediaFilter = 'all' | 'video' | 'image' | 'audio'

function extractCapabilityResolutions(
  capabilities: Record<string, unknown>
): string[] {
  const raw = capabilities.resolutions
  if (Array.isArray(raw)) {
    return raw.filter(
      (v): v is string => typeof v === 'string' && v.trim() !== ''
    )
  }
  if (
    raw &&
    typeof raw === 'object' &&
    Array.isArray((raw as { values?: unknown }).values)
  ) {
    return (raw as { values: unknown[] }).values.filter(
      (v): v is string => typeof v === 'string' && v.trim() !== ''
    )
  }
  return []
}

export function ModelsTab(props: ModelsTabProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [mediaFilter, setMediaFilter] = useState<MediaFilter>('all')
  const [supportedOnly, setSupportedOnly] = useState(false)
  const [searchText, setSearchText] = useState('')
  const [editingModel, setEditingModel] = useState<ODModelView | null>(null)
  const [draftPublicModel, setDraftPublicModel] = useState('')
  const [draftGroups, setDraftGroups] = useState<string[]>([])
  const [draftEnabled, setDraftEnabled] = useState(false)

  const refreshMutation = useMutation({
    mutationFn: refreshODUpstreamModels,
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Failed to refresh OD models'))
        return
      }
      toast.success(
        t('Fetched {{total}} OD models ({{supported}} supported)', {
          total: res.data.total_fetched,
          supported: res.data.supported_count,
        })
      )
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const updateModelMutation = useMutation({
    mutationFn: (vars: {
      upstreamModel: string
      publicModel: string
      enabled: boolean
      groups: string[]
    }) =>
      updateODModel(vars.upstreamModel, {
        public_model: vars.publicModel,
        enabled: vars.enabled,
        groups: vars.groups,
      }),
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to save'))
        return
      }
      toast.success(t('Model routing and groups updated'))
      setEditingModel(null)
      void queryClient.invalidateQueries({ queryKey: odConfigQueryKeys.all })
    },
    onError: handleServerError,
  })

  const filteredModels = useMemo(() => {
    const query = searchText.trim().toLowerCase()
    return props.models.filter((m) => {
      if (mediaFilter !== 'all' && m.media_kind !== mediaFilter) {
        return false
      }
      if (supportedOnly && !m.adapter_supported) {
        return false
      }
      if (query) {
        const hay =
          `${m.upstream_model} ${m.public_model} ${m.display_name}`.toLowerCase()
        if (!hay.includes(query)) {
          return false
        }
      }
      return true
    })
  }, [props.models, mediaFilter, supportedOnly, searchText])

  const selectableGroups = useMemo(() => {
    const merged = new Set<string>([
      ...props.availableGroups,
      ...(editingModel?.groups ?? []),
      ...draftGroups,
    ])
    if (merged.size === 0) {
      merged.add('default')
    }
    return [...merged].sort((a, b) => a.localeCompare(b))
  }, [props.availableGroups, editingModel, draftGroups])
  const openConfigSheet = (m: ODModelView) => {
    setEditingModel(m)
    setDraftPublicModel(m.public_model || m.upstream_model)
    setDraftGroups(m.groups.length > 0 ? m.groups : ['default'])
    setDraftEnabled(m.enabled)
  }

  const toggleGroup = (groupName: string) => {
    setDraftGroups((prev) =>
      prev.includes(groupName)
        ? prev.filter((g) => g !== groupName)
        : [...prev, groupName]
    )
  }

  const handleQuickToggle = (m: ODModelView, nextEnabled: boolean) => {
    if (!m.adapter_supported) {
      return
    }
    const groups = m.groups.length > 0 ? m.groups : ['default']
    updateModelMutation.mutate({
      upstreamModel: m.upstream_model,
      publicModel: m.public_model || m.upstream_model,
      enabled: nextEnabled,
      groups,
    })
  }

  const formatMediaKind = (kind: string) => {
    switch (kind) {
      case 'video':
        return t('Video')
      case 'image':
        return t('Image')
      case 'audio':
        return t('Audio')
      default:
        return kind
    }
  }

  const mediaFilters: { key: MediaFilter; label: string }[] = [
    { key: 'all', label: t('All') },
    { key: 'video', label: t('Video') },
    { key: 'image', label: t('Image') },
    { key: 'audio', label: t('Audio') },
  ]

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            type='button'
            size='sm'
            onClick={() => refreshMutation.mutate()}
            disabled={refreshMutation.isPending}
          >
            {refreshMutation.isPending ? (
              <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
            ) : (
              <RefreshCw className='mr-1.5 h-4 w-4' />
            )}
            {t('Fetch OD Available Models')}
          </Button>
          {props.config.last_catalog_sync_at > 0 && (
            <span className='text-muted-foreground text-xs'>
              {t('Last synced: {{time}}', {
                time: formatTimestampToDate(props.config.last_catalog_sync_at),
              })}
            </span>
          )}
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <div className='flex items-center gap-1'>
            {mediaFilters.map((item) => (
              <Button
                key={item.key}
                type='button'
                size='sm'
                variant={mediaFilter === item.key ? 'default' : 'outline'}
                onClick={() => setMediaFilter(item.key)}
              >
                {item.label}
              </Button>
            ))}
          </div>

          <div className='flex items-center gap-1.5'>
            <Switch
              id='od-supported-only'
              size='sm'
              checked={supportedOnly}
              onCheckedChange={(checked) => setSupportedOnly(Boolean(checked))}
            />
            <Label htmlFor='od-supported-only' className='text-xs'>
              {t('Supported only')}
            </Label>
          </div>

          <div className='relative w-48'>
            <Search className='text-muted-foreground pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5' />
            <Input
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              placeholder={t('Search models...')}
              className='h-8 pl-8 text-xs'
            />
          </div>
        </div>
      </div>

      <Card>
        <CardContent className='p-0'>
          <div className='overflow-x-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Upstream Model')}</TableHead>
                  <TableHead>{t('Media')}</TableHead>
                  <TableHead>{t('Adapter Status')}</TableHead>
                  <TableHead>{t('Public Model Alias')}</TableHead>
                  <TableHead>{t('Site Groups')}</TableHead>
                  <TableHead>{t('Enabled')}</TableHead>
                  <TableHead className='text-right'>{t('Actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredModels.length === 0 ? (
                  <TableRow>
                    <TableCell
                      colSpan={7}
                      className='text-muted-foreground py-8 text-center text-sm'
                    >
                      {t('No matching OpenDesign models found')}
                    </TableCell>
                  </TableRow>
                ) : (
                  filteredModels.map((m) => (
                    <TableRow key={m.upstream_model}>
                      <TableCell>
                        <div className='flex flex-col'>
                          <span className='font-mono text-xs font-medium'>
                            {m.upstream_model}
                          </span>
                          {m.display_name &&
                            m.display_name !== m.upstream_model && (
                              <span className='text-muted-foreground text-xs'>
                                {m.display_name}
                              </span>
                            )}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant='outline' className='text-xs'>
                          {formatMediaKind(m.media_kind)}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        {m.adapter_supported ? (
                          <StatusBadge
                            label={t('Supported')}
                            variant='success'
                            size='sm'
                            copyable={false}
                          />
                        ) : (
                          <StatusBadge
                            label={t('Coming in Phase 2')}
                            variant='neutral'
                            size='sm'
                            copyable={false}
                          />
                        )}
                      </TableCell>
                      <TableCell>
                        <div className='flex items-center gap-1.5'>
                          <span className='font-mono text-xs'>
                            {m.public_model}
                          </span>
                          {m.conflicting_channels &&
                            m.conflicting_channels.length > 0 && (
                              <Badge
                                variant='outline'
                                className='gap-1 border-amber-500/50 text-[10px] text-amber-600 dark:text-amber-400'
                                title={m.conflicting_channels.join(', ')}
                              >
                                <AlertTriangle className='h-3 w-3' />
                                {t('Conflict')}
                              </Badge>
                            )}
                        </div>
                      </TableCell>
                      <TableCell>
                        <div className='flex flex-wrap gap-1'>
                          {m.groups.length > 0 ? (
                            m.groups.map((g) => (
                              <GroupBadge
                                key={g}
                                group={g}
                                size='sm'
                                copyable={false}
                              />
                            ))
                          ) : (
                            <span className='text-muted-foreground text-xs'>
                              -
                            </span>
                          )}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Switch
                          checked={m.enabled}
                          disabled={
                            !m.adapter_supported ||
                            updateModelMutation.isPending
                          }
                          aria-label={t('Toggle {{model}}', {
                            model: m.upstream_model,
                          })}
                          onCheckedChange={(checked) =>
                            handleQuickToggle(m, Boolean(checked))
                          }
                        />
                      </TableCell>
                      <TableCell className='text-right'>
                        <Button
                          type='button'
                          size='sm'
                          variant='outline'
                          disabled={!m.adapter_supported}
                          onClick={() => openConfigSheet(m)}
                        >
                          <Settings2 className='mr-1 h-3.5 w-3.5' />
                          {t('Configure')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>

      <Sheet
        open={editingModel !== null}
        onOpenChange={(open) => {
          if (!open) {
            setEditingModel(null)
          }
        }}
      >
        <SheetContent className='flex flex-col sm:max-w-md'>
          <SheetHeader>
            <SheetTitle>
              {t('Configure OD Model')}: {editingModel?.upstream_model}
            </SheetTitle>
            <SheetDescription>
              {t(
                'Set the public model alias and exact site groups for this model. Only selected groups receive routing abilities.'
              )}
            </SheetDescription>
          </SheetHeader>

          {editingModel && (
            <div className='flex-1 space-y-4 overflow-y-auto px-4 py-2'>
              <div className='space-y-2'>
                <Label htmlFor='od-public-model'>
                  {t('Public Model Alias')}
                </Label>
                <Input
                  id='od-public-model'
                  value={draftPublicModel}
                  onChange={(e) => setDraftPublicModel(e.target.value)}
                  placeholder={editingModel.upstream_model}
                  className='font-mono text-sm'
                />
              </div>

              <div className='flex items-center justify-between rounded-md border p-3'>
                <Label htmlFor='od-sheet-enabled' className='text-sm'>
                  {t('Enable Model on Site')}
                </Label>
                <Switch
                  id='od-sheet-enabled'
                  checked={draftEnabled}
                  onCheckedChange={(checked) =>
                    setDraftEnabled(Boolean(checked))
                  }
                />
              </div>

              <div className='space-y-2'>
                <Label>{t('Assigned Site Groups')}</Label>
                <div className='grid grid-cols-2 gap-2 rounded-md border p-3'>
                  {selectableGroups.map((group) => {
                    const checked = draftGroups.includes(group)
                    const ratio = props.groupRatios[group]
                    return (
                      <label
                        key={group}
                        className='hover:bg-muted/50 flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 text-xs'
                      >
                        <Checkbox
                          checked={checked}
                          onCheckedChange={() => toggleGroup(group)}
                        />
                        <span className='truncate font-medium'>{group}</span>
                        {ratio !== undefined && (
                          <span className='text-muted-foreground ml-auto font-mono'>
                            {ratio}x
                          </span>
                        )}
                      </label>
                    )
                  })}
                </div>
              </div>

              <div className='bg-muted/40 space-y-1.5 rounded-md border p-3 text-xs'>
                <div className='font-medium'>
                  {t('Model Capabilities Summary')}
                </div>
                <div className='text-muted-foreground space-y-1'>
                  <div>
                    {t('Media Kind')}:{' '}
                    {formatMediaKind(editingModel.media_kind)}
                  </div>
                  {(() => {
                    const resolutions = extractCapabilityResolutions(
                      editingModel.capabilities
                    )
                    if (resolutions.length === 0) return null
                    return (
                      <div>
                        {t('Resolutions')}: {resolutions.join(' / ')}
                      </div>
                    )
                  })()}
                  {typeof editingModel.capabilities.min_duration === 'number' &&
                    typeof editingModel.capabilities.max_duration ===
                      'number' && (
                      <div>
                        {t('Duration')}:{' '}
                        {String(editingModel.capabilities.min_duration)}–
                        {String(editingModel.capabilities.max_duration)}s
                      </div>
                    )}
                  {typeof editingModel.capabilities.max_input_images ===
                    'number' && (
                    <div>
                      {t('Max Input Images')}:{' '}
                      {String(editingModel.capabilities.max_input_images)} (
                      {t('first_frame / last_frame')})
                    </div>
                  )}
                  {editingModel.capabilities.native_audio === true && (
                    <div>
                      {t('Audio')}: {t('Native synchronized audio')}
                    </div>
                  )}
                </div>
              </div>
            </div>
          )}

          <SheetFooter className='border-t px-4 pt-3'>
            <Button
              type='button'
              variant='outline'
              onClick={() => setEditingModel(null)}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              disabled={updateModelMutation.isPending || !editingModel}
              onClick={() => {
                if (!editingModel) {
                  return
                }
                updateModelMutation.mutate({
                  upstreamModel: editingModel.upstream_model,
                  publicModel:
                    draftPublicModel.trim() || editingModel.upstream_model,
                  enabled: draftEnabled,
                  groups: draftGroups,
                })
              }}
            >
              {updateModelMutation.isPending && (
                <Loader2 className='mr-1.5 h-4 w-4 animate-spin' />
              )}
              {t('Save')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </div>
  )
}
