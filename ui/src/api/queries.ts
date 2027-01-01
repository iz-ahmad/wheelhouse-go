import { keepPreviousData, MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useRef, useState, useSyncExternalStore } from 'react'
import type { ColumnChoice } from '../list/columns'
import { forApi } from '../list/filters'
import type { ListState } from '../list/listState'
import { whereForApi } from '../list/where'
import { ApiError, type Api } from './client'
import type { components } from './schema'

export type Meta = components['schemas']['ApiMeta']
export type NavigationItem = components['schemas']['ApiNavigationItem']
export type Preferences = components['schemas']['ApiPreferences']

export type View = components['schemas']['ApiView']
type Views = components['schemas']['ApiViews']
export type FormSchema = components['schemas']['ApiForm']
export type FormField = components['schemas']['ApiFormField']
export type FormNode = components['schemas']['ApiFormNode']
export type RecordDetail = components['schemas']['ApiRecordDetail']
export type ApiAction = components['schemas']['ApiAction']
export type ActionResult = components['schemas']['ApiActionResult']
export type Counted = components['schemas']['ApiCounted']
type Inputs = components['schemas']['ApiInputs']
export type DetailSchema = components['schemas']['ApiDetail']
export type ApiExport = components['schemas']['ApiExport']
export type ApiRun = components['schemas']['ApiRun']
/** Where a picker's records come from: a form, one type of a morph_to field, a filter or an action's form. */
export type OptionSource = 'options' | 'filters' | { type: string } | { action: string } | { link: LinkedTo }

/** A parent's relationship, whose links are changed. */
export interface LinkedTo {
  resource: string
  key: string
  relation: string
}

export function createQueryClient(onSessionEnd: () => void): QueryClient {
  const onError = (error: Error) => {
    // 419 is a stale token: the session is no longer the one this page has.
    if (error instanceof ApiError && (error.status === 401 || error.status === 419)) {
      onSessionEnd()
    }
  }

  const queries = new QueryClient({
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
  // The reader's column choices, which no answer may replace.
  queries.setQueryDefaults(['columns'], { gcTime: Infinity })

  return queries
}

export const ApiContext = createContext<Api | null>(null)

export function useApi(): Api {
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

const unchanging = () => () => {}

// The day presets such as "today" count from. It is read again on each render.
function useToday(): Date {
  return new Date(useSyncExternalStore(unchanging, () => new Date().toDateString()))
}

/** What a resource offers to narrow its list by. */
type Offered = Pick<components['schemas']['ApiResource'], 'filters' | 'conditions'>

// What narrows a list, as the API takes it.
function narrowedBy(state: ListState, offered: Offered | undefined, today: Date) {
  const where = whereForApi(state.where, offered?.conditions ?? [], today)

  return {
    tab: state.tab,
    search: state.search,
    filter: forApi(state.filters, offered?.filters ?? [], today),
    ...(where !== '' && { where }),
  }
}

// A narrowed list waits to know what is on offer.
const askable = (state: ListState, offered: Offered | undefined) =>
  offered !== undefined || (Object.keys(state.filters).length === 0 && state.where === '')

// What a list leaves out, whatever its page and order.
const narrowing = (query: ReturnType<typeof narrowedBy>) => JSON.stringify([query.tab, query.search, query.filter, query.where])

/**
 * The rows last seen stay until the next ones arrive. A filtered list is asked
 * for once the filters on offer are known.
 */
export function useRecords(slug: string, state: ListState, offered: Offered | undefined, via?: string) {
  const api = useApi()
  const today = useToday()
  const query = {
    ...narrowedBy(state, offered, today),
    page: state.page,
    per_page: state.perPage,
    sort: state.sort,
    ...(state.cursor !== '' && { cursor: state.cursor }),
    ...(via !== undefined && { via }),
  }

  return useQuery({
    enabled: askable(state, offered),
    queryKey: ['records', slug, query],
    // readAt is what "3 days ago" is counted from.
    queryFn: async ({ signal }) => ({
      ...(await api.get('/resources/{resource}/records', { params: { resource: slug }, query, signal })),
      readAt: Date.now(),
      narrowed: narrowing(query),
    }),
    placeholderData: keepPreviousData,
  })
}

/**
 * The totals of every record the list matches, whatever the page and order. Old
 * ones are never kept: they would stand under rows they don't add up.
 */
export function useTotals(slug: string, state: ListState, offered: Offered | undefined, enabled: boolean) {
  const api = useApi()
  const today = useToday()
  const query = narrowedBy(state, offered, today)

  const totals = useQuery({
    enabled: enabled && askable(state, offered),
    queryKey: ['totals', slug, query],
    queryFn: ({ signal }) => api.get('/resources/{resource}/totals', { params: { resource: slug }, query, signal }),
  })

  return { ...totals, narrowed: narrowing(query) }
}

/** What a list shows, as a run over all of it asks for it. */
export function useMatching(state: ListState, offered: Offered | undefined) {
  const today = useToday()

  return narrowedBy(state, offered, today)
}

/** Counts what a run over all that match would take, for a list that has no number. */
export function useCountMatching(slug: string) {
  const api = useApi()
  // A mutation, so that a session's end is noticed.
  const count = useMutation({
    mutationFn: (matching: ReturnType<typeof useMatching>) => api.get('/resources/{resource}/matching', { params: { resource: slug }, query: matching }),
  })

  return count.mutateAsync
}

type SelectionPart = { keys?: string[]; matching?: components['schemas']['ApiMatching'] }

/** Runs one part of an action over many records. settle is for when the run is over. */
export function useRunSelection(slug: string) {
  const api = useApi()
  const queries = useQueryClient()
  // A mutation, so that a session's end is noticed.
  const run = useMutation({
    mutationFn: ({ action, values, part }: { action: string; values: Inputs; part: SelectionPart }) =>
      api.post(
        '/resources/{resource}/actions/{action}/selection',
        { ...values, ...(part.keys ? { _keys: part.keys } : { _matching: part.matching }) },
        { params: { resource: slug, action } },
      ),
  })

  const later = useMutation({
    mutationFn: ({ action, values, matching }: { action: string; values: Inputs; matching: components['schemas']['ApiMatching'] }) =>
      api.post('/resources/{resource}/actions/{action}/queue', { ...values, _matching: matching }, { params: { resource: slug, action } }),
    onSuccess: () => {
      void queries.invalidateQueries({ queryKey: ['runs'] })
      // The menu may have had no way to Background tasks until now.
      void queries.invalidateQueries({ queryKey: ['meta'] })
    },
  })

  return {
    send: (action: string, values: Inputs, part: SelectionPart) => run.mutateAsync({ action, values, part }),
    /** Leaves the run to the queue. */
    queue: (action: string, values: Inputs, matching: components['schemas']['ApiMatching']) => later.mutateAsync({ action, values, matching }),
    settle: () => changed(queries),
  }
}

/** Reads again what a run that ended may have changed. */
export function useSettle() {
  const queries = useQueryClient()

  return useCallback(() => changed(queries), [queries])
}

/** Whatever the filters and search, within what the user may see. */
export function useTabCounts(slug: string, enabled: boolean) {
  const api = useApi()

  return useQuery({
    queryKey: ['tabs', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}/tabs', { params: { resource: slug }, signal }),
    enabled,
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

const unfinished = ({ state }: { state: ApiExport['state'] | ApiRun['state'] }) => state === 'waiting' || state === 'running'

/**
 * The user's exports, asked again every so often while one is unfinished and the
 * page is looked at, and every idle milliseconds otherwise.
 */
export function useExports(every: number, idle: number | false = false) {
  const api = useApi()

  return useQuery({
    queryKey: ['exports'],
    // Without a queue and without files there is no list, which is an empty one.
    queryFn: ({ signal }) =>
      api.get('/exports', { signal }).catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 404) return { exports: [] }
        throw error
      }),
    staleTime: 0,
    refetchInterval: ({ state }) => (state.data?.exports.some(unfinished) ? every : idle),
  })
}

export function useRuns(every: number, idle: number | false = false) {
  const api = useApi()

  return useQuery({
    queryKey: ['runs'],
    queryFn: ({ signal }) => api.get('/runs', { signal }),
    staleTime: 0,
    refetchInterval: ({ state }) => (state.data?.runs.some(unfinished) ? every : idle),
  })
}

export function useStopRun() {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (id: number) => api.post('/runs/{run}/stop', undefined, { params: { run: id } }),
    onSettled: () => queries.invalidateQueries({ queryKey: ['runs'] }),
  })
}

export function useRemoveRun() {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (id: number) => api.delete('/runs/{run}', { params: { run: id } }),
    // Also after a failure: it may be gone already.
    onSettled: () => queries.invalidateQueries({ queryKey: ['runs'] }),
  })
}

export function useRemoveExport() {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (id: number) => api.delete('/exports/{export}', { params: { export: id } }),
    // Also after a failure: it may be gone already.
    onSettled: () => queries.invalidateQueries({ queryKey: ['exports'] }),
  })
}

/** The page a resource's records are read on. */
export function useDetail(slug: string, enabled = true) {
  const api = useApi()

  return useQuery({
    queryKey: ['detail', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}/detail', { params: { resource: slug }, signal }),
    enabled,
  })
}

export function useFormSchema(slug: string, enabled = true) {
  const api = useApi()

  return useQuery({
    queryKey: ['form', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}/form', { params: { resource: slug }, signal }),
    enabled,
  })
}

/**
 * The records the palette finds. An answer is kept under its own text, so one
 * for earlier text is never read as this one's.
 */
export function useSearch(search: string) {
  const api = useApi()

  return useQuery({
    queryKey: ['search', search],
    enabled: search !== '',
    queryFn: ({ signal }) => api.get('/search', { query: { search }, signal }),
    // The palette offers it, so that a failure shows at once.
    retry: false,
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

/** One record in the trash, to read. */
export function useTrashed(slug: string, key: string, frozen: boolean) {
  const api = useApi()

  return useQuery({
    queryKey: ['trashed', slug, key],
    queryFn: ({ signal }) => api.get('/resources/{resource}/trash/{key}', { params: { resource: slug, key }, signal }),
    enabled: !frozen,
  })
}

// What a write may have changed, wherever it is shown.
function changed(queries: QueryClient) {
  for (const name of ['records', 'totals', 'counts', 'tabs', 'record', 'trashed', 'options']) {
    void queries.invalidateQueries({ queryKey: [name] })
  }
  forgetFound(queries)
}

// An old answer of the palette's could show, and open, what is no longer there.
function forgetFound(queries: QueryClient) {
  queries.removeQueries({ queryKey: ['search'] })
}

// The parent's relationship a record is made or saved under.
const under = (via: string | undefined) => (via === undefined ? {} : { query: { via } })

export function useCreate(slug: string, via?: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (values: Inputs) => api.post('/resources/{resource}/records', values, { params: { resource: slug }, ...under(via) }),
    onSuccess: () => changed(queries),
  })
}

export function useSave(slug: string, key: string, via?: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (values: Inputs) => api.put('/resources/{resource}/records/{key}', values, { params: { resource: slug, key }, ...under(via) }),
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

/** Reads again what a change made elsewhere may have changed. */
export function useReread() {
  const queries = useQueryClient()

  return () => changed(queries)
}

/** One field of a record, saved where it is shown. */
export function useEditRecord(slug: string, key: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (edit: components['schemas']['ApiFieldEdit']) =>
      api.patch('/resources/{resource}/records/{key}', edit, { params: { resource: slug, key } }),
    onSuccess: (record) => {
      changed(queries)
      queries.setQueryData(['record', slug, key], record)
    },
    // Saved or not, when no answer says: what is shown is read again.
    onError: (error) => {
      if (error instanceof ApiError && (error.status === 0 || error.status >= 500)) changed(queries)
    },
  })
}

export function useDelete(slug: string, key: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: () => api.delete('/resources/{resource}/records/{key}', { params: { resource: slug, key } }),
    // Not the record itself: it is still on screen, and asking for it again would answer 404.
    onSuccess: () => removed(queries),
  })
}

// What a deleted record was shown in.
function removed(queries: QueryClient) {
  for (const name of ['records', 'totals', 'counts', 'tabs', 'options']) {
    void queries.invalidateQueries({ queryKey: [name] })
  }
  forgetFound(queries)
}

export function useRestoreRecord(slug: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (key: string) =>
      api.post('/resources/{resource}/trash/{key}/restore', undefined, { params: { resource: slug, key } }),
    // A refused one too: what is on screen may be out of date.
    onSettled: () => changed(queries),
  })
}

export function useForceDelete(slug: string, key: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: () => api.delete('/resources/{resource}/trash/{key}', { params: { resource: slug, key } }),
    // Done, the record isn't read again. Refused, what is on screen is out of date.
    onSuccess: () => removed(queries),
    onError: () => changed(queries),
  })
}

export function useActionForm(slug: string, action: string, enabled: boolean) {
  const api = useApi()

  return useQuery({
    queryKey: ['actionForm', slug, action],
    enabled,
    queryFn: ({ signal }) => api.get('/resources/{resource}/actions/{action}/form', { params: { resource: slug, action }, signal }),
  })
}

/** Runs an action on the record with this key, or on none. */
export function useRunAction(slug: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: ({ action, key, values }: { action: string; key?: string | undefined; values: Inputs }) =>
      key === undefined
        ? api.post('/resources/{resource}/actions/{action}', values, { params: { resource: slug, action } })
        : api.post('/resources/{resource}/records/{key}/actions/{action}', values, { params: { resource: slug, key, action } }),
    // A refused one too: what is on screen may be out of date.
    onSettled: () => changed(queries),
  })
}

/** Checks the named input against the server's rules, writing nothing. */
export function useCheck(slug: string, key?: string, via?: string) {
  const api = useApi()

  return async (values: Inputs, name: string, signal: AbortSignal) => {
    const options = { validateOnly: name, signal, ...under(via) }
    if (key === undefined) {
      await api.post('/resources/{resource}/records', values, { ...options, params: { resource: slug } })
    } else {
      await api.put('/resources/{resource}/records/{key}', values, { ...options, params: { resource: slug, key } })
    }
  }
}

/** What a form's picker, or a filter's, offers. */
export function useOptions(slug: string, name: string, search: string, enabled: boolean, source: OptionSource = 'options') {
  const api = useApi()

  return useQuery({
    // An answer is kept under its own search, so a late one replaces nothing.
    queryKey: ['options', slug, source, name, search],
    enabled,
    queryFn: ({ signal }) => {
      const query = search === '' ? {} : { search }

      if (source === 'filters') {
        return api.get('/resources/{resource}/filters/{filter}/options', { params: { resource: slug, filter: name }, query, signal })
      }

      if (source === 'options') {
        return api.get('/resources/{resource}/options/{field}', { params: { resource: slug, field: name }, query, signal })
      }

      if ('type' in source) {
        return api.get('/resources/{resource}/options/{field}', { params: { resource: slug, field: name }, query: { ...query, type: source.type }, signal })
      }

      return 'link' in source
        ? api.get('/resources/{resource}/records/{key}/relations/{relation}/options', { params: source.link, query, signal })
        : api.get('/resources/{resource}/actions/{action}/options/{field}', {
            params: { resource: slug, action: source.action, field: name },
            query,
            signal,
          })
    },
    placeholderData: keepPreviousData,
  })
}

/** The reader's saved views and column choices. A list opens without them. */
export function useViews(slug: string) {
  const api = useApi()

  return useQuery({
    queryKey: ['views', slug],
    queryFn: ({ signal }) => api.get('/resources/{resource}/views', { params: { resource: slug }, signal }),
    // The list waits for this, so it isn't tried twice.
    retry: false,
  })
}

// As the server orders them.
const byName = (a: View, b: View) => {
  const [first, second] = [a.name.toLowerCase(), b.name.toLowerCase()]

  return first < second ? -1 : first > second ? 1 : a.id - b.id
}

export function useViewWrites(slug: string) {
  const api = useApi()
  const queries = useQueryClient()
  const keep = (change: (views: View[]) => View[]) =>
    queries.setQueryData<Views>(['views', slug], (old) => old && { ...old, views: change(old.views).sort(byName) })

  return {
    add: useMutation({
      mutationFn: (view: components['schemas']['ApiViewInput']) => api.post('/resources/{resource}/views', view, { params: { resource: slug } }),
      onSuccess: (added) => keep((views) => [...views, added]),
    }),
    change: useMutation({
      mutationFn: ({ id, name, query }: View) =>
        api.put('/resources/{resource}/views/{view}', { name, query }, { params: { resource: slug, view: id } }),
      onSuccess: (next) => keep((views) => views.map((view) => (view.id === next.id ? next : view))),
    }),
    remove: useMutation({
      mutationFn: (id: number) => api.delete('/resources/{resource}/views/{view}', { params: { resource: slug, view: id } }),
      onSuccess: (_, id) => keep((views) => views.filter((view) => view.id !== id)),
    }),
  }
}

/**
 * The columns the reader turned on or off. What they changed on this page is
 * kept apart from the server's answer, so it shows at once and stays when it
 * can't be saved. It is saved after the last click, on top of what was saved
 * before, and not at all while that is unknown.
 */
export function useColumnChoice(slug: string, saved: ColumnChoice | undefined, onFailure: () => void) {
  const api = useApi()
  const queries = useQueryClient()
  // A checkbox has to change in the same turn, which the cache's own notice is too late for.
  const [, redraw] = useState(0)
  const here = queries.getQueryData<ColumnChoice>(['columns', slug])
  const save = useMutation({
    // One at a time, so the last choice is the one kept.
    scope: { id: 'columns' },
    mutationFn: async (resource: string) => {
      const key = ['views', resource]
      const known = queries.getQueryData<Views>(key)
      if (!known) {
        throw new Error('wheelhouse: the saved columns are unknown')
      }
      const sent = { ...queries.getQueryData<ColumnChoice>(['columns', resource]) }
      const columns = { ...known.columns, ...sent }
      await api.put('/resources/{resource}/columns', { columns }, { params: { resource } })
      await queries.cancelQueries({ queryKey: key })
      queries.setQueryData<Views>(key, (old) => old && { ...old, columns })
      // What is saved now is the server's to say again.
      queries.setQueryData<ColumnChoice>(['columns', resource], (old = {}) =>
        Object.fromEntries(Object.entries(old).filter(([name, on]) => sent[name] !== on)),
      )
    },
    onError: onFailure,
  })
  const waiting = useRef(new Map<string, number>())
  const choose = (more: ColumnChoice) => {
    queries.setQueryData<ColumnChoice>(['columns', slug], (old) => ({ ...old, ...more }))
    redraw((turn) => turn + 1)
    window.clearTimeout(waiting.current.get(slug))
    waiting.current.set(slug, window.setTimeout(() => save.mutate(slug), 500))
  }

  return [{ ...saved, ...here } as ColumnChoice, choose] as const
}

export function useAttach(parent: LinkedTo) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (input: components['schemas']['ApiAttachInput']) =>
      api.post('/resources/{resource}/records/{key}/relations/{relation}/attach', input, { params: parent }),
    // A refused one too: what is on screen may be out of date.
    onSettled: () => changed(queries),
  })
}

export function useDetach(parent: LinkedTo) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (keys: string[]) => api.post('/resources/{resource}/records/{key}/relations/{relation}/detach', { keys }, { params: parent }),
    onSettled: () => changed(queries),
  })
}

/** What the join row of one link holds, asked for as its dialog opens. */
export function useLinkValues(parent: LinkedTo, related: string | undefined) {
  const api = useApi()

  return useQuery({
    queryKey: ['link', parent, related],
    enabled: related !== undefined,
    queryFn: ({ signal }) =>
      api.get('/resources/{resource}/records/{key}/relations/{relation}/links/{related}', { params: { ...parent, related: related ?? '' }, signal }),
    // The dialog starts from what is stored now.
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
  })
}

export function useEditLink(parent: LinkedTo, related: string) {
  const api = useApi()
  const queries = useQueryClient()

  return useMutation({
    mutationFn: (values: Inputs) =>
      api.patch('/resources/{resource}/records/{key}/relations/{relation}/links/{related}', { values }, { params: { ...parent, related } }),
    onSettled: () => changed(queries),
  })
}
