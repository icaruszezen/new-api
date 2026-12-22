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
import { AlertTriangle, Download, Film, Loader2, RefreshCw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button, buttonVariants } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { api } from '@/lib/api'

interface VideoPreviewDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  taskId: string
  videoUrl: string
}

async function extractVideoErrorMessage(err: unknown): Promise<string> {
  const axiosErr = err as {
    message?: string
    response?: { status?: number; data?: unknown }
  }
  const respData = axiosErr?.response?.data
  if (respData instanceof Blob) {
    try {
      const text = (await respData.text()).trim()
      if (text) {
        try {
          const parsed = JSON.parse(text) as {
            message?: string
            error?: { message?: string }
          }
          const msg = parsed?.error?.message || parsed?.message
          if (msg) return msg
        } catch {
          return text
        }
      }
    } catch {
      // Ignore blob decoding error and fall through.
    }
  } else if (respData && typeof respData === 'object') {
    const parsed = respData as {
      message?: string
      error?: { message?: string }
    }
    const msg = parsed?.error?.message || parsed?.message
    if (msg) return msg
  }
  if (axiosErr?.message) return axiosErr.message
  return ''
}

function resolveVideoFilename(taskId: string, mimeType: string): string {
  const safeId = taskId.replaceAll(/[^a-zA-Z0-9._-]/g, '_') || 'video'
  const lower = mimeType.toLowerCase()
  if (lower.includes('webm')) return `${safeId}.webm`
  if (lower.includes('quicktime')) return `${safeId}.mov`
  return `${safeId}.mp4`
}

export function VideoPreviewDialog(props: VideoPreviewDialogProps) {
  const { t } = useTranslation()
  const [objectUrl, setObjectUrl] = useState<string | null>(null)
  const [mimeType, setMimeType] = useState('video/mp4')
  const [loading, setLoading] = useState(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [reloadNonce, setReloadNonce] = useState(0)

  useEffect(() => {
    if (!props.open) {
      setObjectUrl(null)
      setErrorMessage(null)
      setLoading(false)
      return
    }

    const controller = new AbortController()
    let createdUrl: string | null = null
    let cancelled = false

    setLoading(true)
    setErrorMessage(null)
    setObjectUrl(null)

    void api
      .get<Blob>(props.videoUrl, {
        responseType: 'blob',
        timeout: 180_000,
        skipErrorHandler: true,
        disableDuplicate: true,
        signal: controller.signal,
      })
      .then((res) => {
        if (cancelled) return
        const blob = res.data
        if (!(blob instanceof Blob) || blob.size === 0) {
          setErrorMessage('')
          setLoading(false)
          return
        }
        const resolvedType =
          (res.headers?.['content-type'] as string | undefined) ||
          blob.type ||
          'video/mp4'
        createdUrl = URL.createObjectURL(blob)
        setMimeType(resolvedType)
        setObjectUrl(createdUrl)
        setLoading(false)
      })
      .catch(async (err: unknown) => {
        if (cancelled || controller.signal.aborted) return
        const msg = await extractVideoErrorMessage(err)
        if (cancelled) return
        setErrorMessage(msg)
        setLoading(false)
      })

    return () => {
      cancelled = true
      controller.abort()
      if (createdUrl) {
        URL.revokeObjectURL(createdUrl)
      }
    }
  }, [props.open, props.videoUrl, reloadNonce])

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={
        <>
          <IconBadge tone='chart-1' size='sm'>
            <Film />
          </IconBadge>
          {t('Video Preview')}
        </>
      }
      contentClassName='sm:max-w-2xl'
      titleClassName='flex items-center gap-2'
      contentHeight='auto'
      bodyClassName='space-y-4'
    >
      {loading && (
        <div className='text-muted-foreground flex flex-col items-center justify-center gap-2 py-12 text-sm'>
          <Loader2 className='h-6 w-6 animate-spin' />
          <span>{t('Loading video...')}</span>
        </div>
      )}

      {!loading && errorMessage !== null && (
        <Alert variant='destructive'>
          <AlertTriangle className='h-4 w-4' />
          <AlertDescription className='flex flex-wrap items-center justify-between gap-2 text-xs'>
            <span className='break-words'>
              {errorMessage || t('Failed to load video')}
            </span>
            <Button
              type='button'
              size='sm'
              variant='outline'
              onClick={() => setReloadNonce((n) => n + 1)}
            >
              <RefreshCw className='mr-1 h-3.5 w-3.5' />
              {t('Retry')}
            </Button>
          </AlertDescription>
        </Alert>
      )}

      {!loading && errorMessage === null && objectUrl && (
        <div className='space-y-3'>
          <video
            src={objectUrl}
            controls
            autoPlay
            playsInline
            className='max-h-[65vh] w-full rounded-lg bg-black'
          />
          <div className='flex items-center justify-between gap-2'>
            <span className='text-muted-foreground truncate font-mono text-xs'>
              {props.taskId}
            </span>
            <a
              href={objectUrl}
              download={resolveVideoFilename(props.taskId, mimeType)}
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              <Download className='mr-1.5 h-3.5 w-3.5' />
              {t('Download')}
            </a>
          </div>
        </div>
      )}
    </Dialog>
  )
}
