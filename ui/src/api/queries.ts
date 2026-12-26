import { keepPreviousData, MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'
import { ApiError, type Api, type QueryOf } from './client'
import type { components } from './schema'

export type Meta = components['schemas']['ApiMeta']
export type NavigationItem = components['schemas']['ApiNavigationItem']
export type Preferences = components['schemas']['ApiPreferences']

export type FormSchema = components['schemas']['ApiForm']
export type FormField = components['schemas']['ApiFormField']
export type FormNode = components['schemas']['ApiFormNode']
export type RecordDetail = components['schemas']['ApiRecordDetail']
type Inputs = components['schemas']['ApiInputs']

export function createQueryClient(onSessionEnd: () => void): QueryClient {
  const onError = (error: Error) => {
    // 419 is a stale token: the session is no longer the one this page has.
    if (error instanceof ApiError && (error.status === 401 || error.status === 419)) {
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

export function useFormSchema(slug: string) {
  const api = useApi()

  return useQuery({
    queryKey: ['form', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}/form', { params: { resource: slug }, signal }),
  })
}

/** frozen keeps what is on screen: an edited form doesn't refetch by itself. */
export function useRecord(slug: string, key: string, frozen: boolean) {
  const api = useApi()

  return useQuery({
    queryKey: ['record', slug, key],
    queryFn: ({ signal }) => api.get('/resources/{resource}/records/{key}', { params: { resource: slug, key }, signal }),
    enabled: !frozen,
  })
}

// What a write may have changed, wherever it is shown.
function changed(queries: QueryClient) {
  for (const name of ['records', 'counts', 'record', 'options']) {
    void queries.invalidateQueries({ queryKey: [name] })
  }
}

export function useCreate(slug: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (values: Inputs) => api.post('/resources/{resource}/records', values, { params: { resource: slug } }),
    onSuccess: () => changed(queries),
  })
}

export function useSave(slug: string, key: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (values: Inputs) => api.put('/resources/{resource}/records/{key}', values, { params: { resource: slug, key } }),
    onSuccess: (record) => {
      changed(queries)
      queries.setQueryData(['record', slug, key], record)
    },
    onError: (error) => {
      // A conflict brings the record as it is now.
      if (error instanceof ApiError && error.status === 409) {
        queries.setQueryData(['record', slug, key], (error.body as components['schemas']['ApiConflict']).current)
      }
    },
  })
}

export function useDelete(slug: string, key: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: () => api.delete('/resources/{resource}/records/{key}', { params: { resource: slug, key } }),
    // Not the record itself: it is still on screen, and asking for it again would answer 404.
    onSuccess: () => {
      for (const name of ['records', 'counts', 'options']) {
        void queries.invalidateQueries({ queryKey: [name] })
      }
    },
  })
}

/** Checks the named input against the server's rules, writing nothing. */
export function useCheck(slug: string, key?: string) {
  const api = useApi()

  return async (values: Inputs, name: string, signal: AbortSignal) => {
    const options = { validateOnly: name, signal }
    if (key === undefined) {
      await api.post('/resources/{resource}/records', values, { ...options, params: { resource: slug } })
    } else {
      await api.put('/resources/{resource}/records/{key}', values, { ...options, params: { resource: slug, key } })
    }
  }
}

export function useOptions(slug: string, field: string, search: string, enabled: boolean) {
  const api = useApi()

  return useQuery({
    // An answer is kept under its own search, so a late one replaces nothing.
    queryKey: ['options', slug, field, search],
    enabled,
    queryFn: ({ signal }) =>
      api.get('/resources/{resource}/options/{field}', {
        params: { resource: slug, field },
        query: search === '' ? {} : { search },
        signal,
      }),
    placeholderData: keepPreviousData,
  })
}
