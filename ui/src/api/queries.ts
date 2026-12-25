import { keepPreviousData, MutationCache, QueryCache, QueryClient, useMutation, useQuery } from '@tanstack/react-query'
import { createContext, useContext } from 'react'
import { ApiError, type Api, type QueryOf } from './client'
import type { components } from './schema'

export type Meta = components['schemas']['ApiMeta']
export type NavigationItem = components['schemas']['ApiNavigationItem']
export type Preferences = components['schemas']['ApiPreferences']

export function createQueryClient(onSessionEnd: () => void): QueryClient {
  const onError = (error: Error) => {
    if (error instanceof ApiError && error.status === 401) {
      onSessionEnd()
    }
  }

  return new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // Offline is said at once, not waited for.
        networkMode: 'always',
        retry: (count, error) => count < 1 && error instanceof ApiError && error.status >= 500,
      },
      mutations: { networkMode: 'always' },
    },
  })
}

export const ApiContext = createContext<Api | null>(null)

function useApi(): Api {
  const api = useContext(ApiContext)
  if (!api) {
    throw new Error('wheelhouse: no API in context')
  }

  return api
}

export function useMeta() {
  const api = useApi()

  return useQuery({ queryKey: ['meta'], queryFn: ({ signal }) => api.get('/meta', { signal }) })
}

export function useCounts(enabled: boolean) {
  const api = useApi()

  return useQuery({ queryKey: ['counts'], queryFn: ({ signal }) => api.get('/counts', { signal }), enabled })
}

export function useResource(slug: string) {
  const api = useApi()

  return useQuery({
    queryKey: ['resource', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}', { params: { resource: slug }, signal }),
  })
}

/** The rows last seen stay until the next ones arrive. */
export function useRecords(slug: string, query: QueryOf<'/resources/{resource}/records'>) {
  const api = useApi()

  return useQuery({
    queryKey: ['records', slug, query],
    // readAt is what "3 days ago" is counted from.
    queryFn: async ({ signal }) => ({
      ...(await api.get('/resources/{resource}/records', { params: { resource: slug }, query, signal })),
      readAt: Date.now(),
    }),
    placeholderData: keepPreviousData,
  })
}

export function useSavePreferences() {
  const api = useApi()

  return useMutation({
    // One at a time, so the last choice is the one kept.
    scope: { id: 'preferences' },
    mutationFn: (preferences: Preferences) => api.put('/preferences', preferences),
  })
}
