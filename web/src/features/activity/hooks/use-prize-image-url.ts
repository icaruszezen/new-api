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
import { useQueries, useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'

import { getActivityPrizeImageBlob } from '../api'
import { ACTIVITY_QUERY_KEYS } from '../constants'

export function usePrizeImageUrl(imageId: number): string | null {
  const query = useQuery({
    queryKey: ACTIVITY_QUERY_KEYS.prizeImage(imageId),
    queryFn: () => getActivityPrizeImageBlob(imageId),
    enabled: imageId > 0,
    staleTime: 10 * 60 * 1000,
    gcTime: 30 * 60 * 1000,
    retry: 1,
  })

  const [url, setUrl] = useState<string | null>(null)

  useEffect(() => {
    if (!query.data) {
      setUrl(null)
      return
    }
    const objectUrl = URL.createObjectURL(query.data)
    setUrl(objectUrl)
    return () => {
      URL.revokeObjectURL(objectUrl)
    }
  }, [query.data])

  return url
}

export function usePrizeImageUrlMap(
  imageIds: number[]
): Record<number, string> {
  const uniqueIds = useMemo(
    () => [...new Set(imageIds.filter((id) => id > 0))],
    [imageIds]
  )

  const queries = useQueries({
    queries: uniqueIds.map((id) => ({
      queryKey: ACTIVITY_QUERY_KEYS.prizeImage(id),
      queryFn: () => getActivityPrizeImageBlob(id),
      staleTime: 10 * 60 * 1000,
      gcTime: 30 * 60 * 1000,
      retry: 1,
    })),
  })

  const [urlMap, setUrlMap] = useState<Record<number, string>>({})

  const blobsKey = queries.map((q) => (q.data ? q.dataUpdatedAt : 0)).join(',')

  useEffect(() => {
    const created: string[] = []
    const nextMap: Record<number, string> = {}
    uniqueIds.forEach((id, idx) => {
      const blob = queries[idx]?.data
      if (blob) {
        const objectUrl = URL.createObjectURL(blob)
        created.push(objectUrl)
        nextMap[id] = objectUrl
      }
    })
    setUrlMap(nextMap)
    return () => {
      created.forEach((u) => URL.revokeObjectURL(u))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [blobsKey, uniqueIds.join(',')])

  return urlMap
}
