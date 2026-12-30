import { PlusIcon } from 'lucide-react'
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { useHistoryState, useSearch } from 'wouter/use-browser-location'
import { ActionButtons } from '../actions/ActionButtons'
import { RowActions } from '../actions/RowActions'
import type { ApiMatching, Sum } from '../actions/bulk'
import { count, mostInPage, none as nothingPicked, type Row, type Selection, toggle, togglePage } from '../actions/selection'
import { useAction } from '../actions/useAction'
import { useRowDelete } from '../actions/useRowDelete'
import { useBringBack } from '../actions/useTrash'
import { ApiError } from '../api/client'
import { type ApiAction, type NavigationItem, type RecordDetail, useColumnChoice, useCountMatching, useMatching, useRecords, useResource, useTabCounts, useTotals, useViews } from '../api/queries'
import { ExportMenu } from '../export/ExportMenu'
import { mostExported, useExport, type Wanted } from '../export/useExport'
import { inSentence } from '../form/words'
import { Chips } from '../list/Chips'
import { Columns } from '../list/Columns'
import { shownColumn } from '../list/columns'
import { chipText } from '../list/filters'
import { Filters } from '../list/Filters'
import { formatCounted, formatNumber, formatRange, formatShown } from '../list/format'
import { ListTable } from '../list/ListTable'
import { changed, chosen, firstPage, type ListState, nextSort, readState, viewQuery, withFilter, writeState } from '../list/listState'
import { Pagination } from '../list/Pagination'
import { SearchBox } from '../list/SearchBox'
import { Tabs } from '../list/Tabs'
import { Views } from '../list/Views'
import { type ApiApplied, type Group, inWords, newGroup, readWhere } from '../list/where'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { useShortcut } from '../shell/shortcuts'
import { Button, buttonClass } from '../ui/Button'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

interface Props {
  slug: string
  items: NavigationItem[]
  locale: string
}

const loadBar = () => import('../actions/SelectionBar')
const loadBulk = () => import('../actions/BulkDialog')
const loadEditor = () => import('../edit/CellEditor')
const loadBuilder = () => import('../list/Builder')
// More of a sentence than a chip has room for.
const longestChip = 80

/** A run over picked records. `open` turns false while its dialog moves out. */
interface Running {
  id: number
  action: ApiAction
  selection: Selection
  matching: ApiMatching
  open: boolean
  from: HTMLElement | null
}

export default function List({ slug, items, locale }: Props) {
  const [, navigate] = useLocation()
  const state = readState(new URLSearchParams(useSearch()))
  const resource = useResource(slug)
  const records = useRecords(slug, state, resource.data)
  const search = useRef<HTMLInputElement>(null)
  const newLink = useRef<HTMLAnchorElement>(null)
  const table = useRef<HTMLElement>(null)
  const filtersButton = useRef<HTMLButtonElement>(null)
  // The address the open filter panel last wrote.
  const visit = useRef<string>(undefined)
  // While the next page's script loads, this list is hidden and still mounted:
  // a search or a filter typed just before must not call the person back. React
  // takes layout effects off what it hides.
  const shown = useRef(false)
  useLayoutEffect(() => {
    shown.current = true

    return () => {
      shown.current = false
    }
  }, [])
  const tabs = resource.data?.tabs ?? []
  const counts = useTabCounts(slug, tabs.some((tab) => tab.count))
  const views = useViews(slug)
  const actions = useAction(slug)
  const remove = useRowDelete(slug, resource.data?.singular ?? '', resource.data?.trash ?? false)
  const bringBack = useBringBack(slug)
  // A page action picked in the palette, which this list is to ask about or run.
  const request = useHistoryState<{ action?: string } | null>()?.action
  const notice = useNotice()
  const [choice, choose] = useColumnChoice(slug, views.data?.columns, () => notice(m('columnsNotSaved'), { asks: true }))
  // The view last opened, which the list may since have moved on from.
  const [last, setLast] = useState<number>()

  // Waiting for the reader's choice keeps the columns from jumping. Only the first
  // answer is waited for: a failed one is asked for again while the list is up.
  const columns = views.isFetched ? resource.data?.columns.filter((column, index) => shownColumn(column, index, choice)) : undefined
  // Totals are asked for only while a column that has them is in sight.
  const totalled = columns?.some((column) => column.totals.length > 0) ?? false
  const totals = useTotals(slug, state, resource.data, totalled)
  // Totals of other rows never stand under these, nor does the last answer
  // stand in for one that didn't come.
  const outdated = records.data?.narrowed !== totals.narrowed || (totals.isFetching && totals.dataUpdatedAt < records.dataUpdatedAt)
  const summed = outdated || totals.isError ? undefined : totals.data
  // The search service may answer the list and not the totals: they are left
  // out, and asked for once more.
  const odd = state.search !== '' && summed !== undefined && records.data !== undefined && summed.search_fallback !== records.data.search_fallback
  const askedAgain = useRef<string>(undefined)
  useEffect(() => {
    if (odd && !totals.isFetching && askedAgain.current !== totals.narrowed) {
      askedAgain.current = totals.narrowed
      void totals.refetch()
    }
  })
  const matched = useMatching(state, resource.data)
  const exporting = useExport(slug)
  const countMatching = useCountMatching(slug)
  // A selection is for the list it was made on: it lasts across pages and
  // sorting, and ends when the tab, search or filters change.
  const narrowedTo = JSON.stringify([state.tab, state.search, state.filters, state.where])
  const [picked, setPicked] = useState<{ on: string; selection: Selection; last?: string }>({ on: narrowedTo, selection: nothingPicked })
  const [running, setRunning] = useState<Running>()
  if (picked.on !== narrowedTo) {
    setPicked({ on: narrowedTo, selection: nothingPicked })
    // A question or a run is about the list it was started on.
    setRunning(undefined)
  }
  const selection = picked.on === narrowedTo ? picked.selection : nothingPicked
  const [Bar, , askBar] = useOnDemand(loadBar)
  const select = (next: Selection, ticked?: string) => {
    if (!Bar && count(next) > 0) void askBar()
    setPicked({ on: narrowedTo, selection: next, ...(ticked !== undefined && { last: ticked }) })
  }
  const [Bulk, , askBulk] = useOnDemand(loadBulk)
  const [Editor, , askEditor] = useOnDemand(loadEditor)
  const runs = useRef(0)
  const [Builder, , askBuilder] = useOnDemand(loadBuilder)
  // What was being built stays until the list is left, unless the address says otherwise.
  const [draft, setDraft] = useState<{ on: string; group: Group; named: ApiApplied[] }>()
  const [building, setBuilding] = useState<{ open: boolean; from: HTMLElement | null; applied?: boolean }>()
  const builtOn = JSON.stringify([slug, state.where])

  const failure = resource.error ?? records.error
  const status = failure instanceof ApiError ? failure.status : 0
  // Rows already on screen outlast a server that can't answer for a while.
  const passing = status === 0 || status === 429 || status >= 500
  const kept = failure && passing && resource.data && records.data && !records.isPlaceholderData ? failure : null
  const error = kept ? null : failure
  const label = resource.data?.label ?? items.find((item) => item.slug === slug)?.label
  const title = status === 403 ? m('denied', { name: label ?? words(slug) }) : status === 404 ? undefined : label
  const heading = useHeading(title)
  // What was last saved in a cell, to say where its row went if it leaves.
  const edited = useRef<{ key: string; title: string; total: number | null; at: number; on: string }>(undefined)
  useEffect(() => {
    const saved = edited.current
    if (!saved || !records.data || records.isFetching || records.isPlaceholderData || records.dataUpdatedAt <= saved.at) return
    edited.current = undefined
    const { data, total, per_page } = records.data
    if (saved.on !== JSON.stringify(state) || data.some((row) => row.key === saved.key)) return
    // With as many matching as before, it still matches and has moved to another page.
    const moved = total !== null && saved.total !== null && total >= saved.total && total > per_page
    notice(m(moved ? 'savedMoved' : 'savedGone', { name: saved.title }), { asks: false })
    if (document.activeElement === document.body) (table.current ?? heading.current)?.focus()
  })
  const onSaved = (record: RecordDetail) => {
    edited.current = {
      key: record.key,
      title: record.title,
      total: records.data?.total ?? null,
      at: records.dataUpdatedAt,
      on: JSON.stringify(state),
    }
  }
  const asked = useEffectEvent((name: string) => {
    // Cleared as it is read, so that neither a reload nor Back runs it again.
    window.history.replaceState(null, '')
    const action = resource.data?.page_actions.find((one) => one.name === name)
    if (!action) return
    // The palette has gone, and an action that asks nothing opens nothing.
    heading.current?.focus()
    actions.start(action, { kind: 'page' }, () => heading.current)
  })
  const loaded = resource.data !== undefined
  useEffect(() => {
    if (request !== undefined && loaded) asked(request)
  }, [request, loaded])

  const tab = (tabs.find((one) => one.name === state.tab) ?? tabs[0])?.name ?? ''
  // The panel's own tab: only a resource with a trash has it under this name.
  const inTrash = (resource.data?.trash ?? false) && tab === 'trash'
  const creatable = status !== 403 && status !== 404 && !inTrash && resource.data?.can_create === true
  // Both press what the page shows, as a click would.
  const newKey = useShortcut('n', () => newLink.current?.click(), creatable)
  const searchKey = useShortcut('/', () => search.current?.focus(), resource.data?.searchable === true)

  if (status === 404) {
    return <NotFound />
  }
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }

  const defaults = { ...firstPage, sort: resource.data?.sort ?? '' }
  const go = (change: Partial<ListState>, replace = false) => {
    const next = writeState(changed(state, change), defaults)
    // A second press before the answer arrives would add the same entry again.
    if (shown.current && next !== writeState(state, defaults)) {
      navigate(`/${slug}${next}`, { replace })
    }

    return next
  }
  // One visit to the panel is one step for Back, however many changes it makes.
  const filter = (of: string, values: string[]) => {
    const again = visit.current === writeState(state, defaults)
    visit.current = go({ filters: withFilter(state.filters, of, values), page: 1 }, again)
  }
  const toCursor = (cursor: string | null) => (cursor === null ? undefined : () => go({ cursor }))
  const current = viewQuery(state, defaults)
  const saved = views.data?.views ?? []
  const matching = saved.filter((view) => viewQuery(readState(new URLSearchParams(view.query)), defaults) === current)
  // Two views can hold one list: the one opened or saved is the one meant.
  const selected = matching.find((view) => view.id === last) ?? matching[0]
  if (selected && selected.id !== last) {
    setLast(selected.id)
  }
  const page = records.data
  const cursors = resource.data?.paging === 'cursor'
  // A cursor page has no number: any cursor is away from the start.
  const later = cursors ? state.cursor !== '' : state.page > 1
  const total = page && page.total !== null ? { count: page.total, more: page.total_capped } : null
  const offered = resource.data?.filters ?? []
  const conditions = resource.data?.conditions ?? []
  // What the server says it used, and the address still asks for.
  const chips = (page?.filters ?? []).flatMap((applied) => {
    const of = offered.find((one) => one.name === applied.name)
    const values = chosen(state.filters, applied.name)

    return of && values.length > 0
      ? [{ name: of.name, label: of.label, text: chipText(of, applied, values, locale, new Date(page?.readAt ?? 0)) }]
      : []
  })
  const openBuilder = (from: HTMLElement | null) => {
    if (draft?.on !== builtOn) {
      const read = readWhere(state.where)
      setDraft({ on: builtOn, group: read && read.of.length > 0 ? read : newGroup(), named: [] })
    }
    setBuilding({ open: true, from })
    void askBuilder().then((arrived) => arrived || setBuilding(undefined))
  }
  const advanced = (() => {
    if (state.where === '' || !resource.data) return undefined
    const read = readWhere(state.where)
    const said = read ? inWords(read, conditions, page?.where ?? [], locale) : ''
    const full = said === '' ? m('advancedFilter') : m('advancedChip', { words: said })
    const letters = Array.from(full)

    return {
      name: 'where',
      label: m('advancedFilter'),
      text: letters.length > longestChip ? `${letters.slice(0, longestChip).join('')}…` : full,
      full,
      // A list without the builder only clears one that a link carried.
      ...(conditions.length > 0 && {
        onOpen: () => openBuilder(document.activeElement instanceof HTMLElement ? document.activeElement : null),
      }),
    }
  })()
  const inUse = advanced ? [...chips, { ...advanced, name: '' }] : chips
  // The server refuses an advanced filter it can't apply whole.
  const refused = records.error instanceof ApiError && records.error.status === 422 && state.where !== ''
  const narrowing = inTrash ? undefined : tabs.find((one) => one.name === page?.tab && one.name !== 'all')
  const none = page !== undefined && page.data.length === 0 && !records.isPlaceholderData
  const waiting = page === undefined || (page.data.length === 0 && records.isPlaceholderData)
  const name = label ?? ''
  const emptyTitle =
    later
      ? m('pageEmpty')
      : inUse.length > 0
        ? m('noMatchFilters', { name })
        : state.search !== ''
          ? m('noMatch', { name, search: state.search })
          : inTrash
            ? m('trashEmpty')
            : narrowing
              ? m('noneOnTab', { name, tab: narrowing.label })
              : m('noneYet', { name })
  // What a search engine adds to a list: its order, or that it didn’t answer.
  const searched = page && state.search !== '' && !records.isPlaceholderData ? page : undefined
  const about = searched?.search_fallback ? m('searchDown') : searched?.sort === '' && !none ? m('bestFirst') : ''
  const noun = { one: inSentence(resource.data?.singular ?? '', locale), many: inSentence(name, locale) }
  const range =
    !page || waiting
      ? ''
      : cursors
        ? formatShown(page.data.length, total, noun, locale)
        : formatRange(page.page, page.per_page, page.data.length, total, locale)
  // A cursor page says the same as the one before it, so it goes quiet in between to be read out again.
  const turning = cursors && records.isPlaceholderData
  const announcement = error || !resource.data || turning ? '' : none ? emptyTitle : [range, ...inUse.map((chip) => chip.text), about].filter(Boolean).join('. ')
  const unfilter = () => go({ filters: {}, where: '', page: 1 })
  const clear = () => {
    go({ search: '', page: 1 }, true)
    search.current?.focus()
  }
  const retry = () => {
    // The button goes away while the next try runs.
    heading.current?.focus()
    void (resource.isError ? resource.refetch() : records.refetch())
  }

  const create = creatable && resource.data && (
    <Link ref={newLink} href={`/${slug}/new`} aria-keyshortcuts={newKey} className={buttonClass('primary')}>
      <PlusIcon aria-hidden="true" className="size-4" />
      {m('newOne', { name: inSentence(resource.data.singular, locale) })}
    </Link>
  )
  const address = (key: string) => `/${slug}/${inTrash ? 'trash/' : ''}${encodeURIComponent(key)}`
  const canView = resource.data?.can_view
  const busy = waiting || records.isPlaceholderData
  const footer =
    totalled && !odd && page && resource.data
      ? {
          data: summed?.data,
          error: outdated ? null : totals.error,
          name:
            page.total === null || page.total_capped
              ? m('totalsMatching')
              : page.total === 1
                ? m('totalsOne', { count: 1, name: inSentence(resource.data.singular, locale) })
                : m('totalsAll', { count: formatNumber(String(page.total), locale), name: inSentence(resource.data.label, locale) }),
          onRetry: () => {
            // The button goes away while the next try runs.
            table.current?.focus()
            void totals.refetch()
          },
        }
      : undefined
  const canRestore = resource.data?.can_restore ?? false
  const canPurge = resource.data?.can_force_delete ?? false
  const binned = inTrash && (canRestore || canPurge)
  const offers = !inTrash && canView && resource.data && (resource.data.actions.length > 0 || resource.data.can_delete) ? resource.data.actions : undefined
  const toTable = () => (table.current ?? heading.current)?.focus()
  const menu =
    offers || (binned && canView)
      ? (key: string, record: string) => {
          // The row may have left by the time there is focus to give back.
          const back = (from: HTMLElement | null) => () => (from?.isConnected ? from : (table.current ?? heading.current))

          return (
            <RowActions
              slug={slug}
              recordKey={key}
              name={record}
              actions={offers ?? []}
              onPick={(action, of, from) => actions.start(action, { kind: 'record', key, title: of }, back(from))}
              onDelete={(of, from, restorable) =>
                inTrash ? remove.askForGood(key, of, back(from)) : remove.ask(key, of, back(from), restorable)
              }
              trash={inTrash ? { onRestore: (of) => void bringBack(key, of) } : undefined}
              onLost={toTable}
            />
          )
        }
      : undefined

  // In the trash a selection is only restored, or deleted for good.
  // What a run over all that match may hold, and whether more than a page's worth is queued.
  const most = resource.data?.most_matching ?? mostInPage
  const queues = most > mostInPage
  const restoring: ApiAction = { name: 'restore', label: m('restore'), icon: '', confirm: '', danger: false, form: false, bulk: true, queue: queues }
  const bulk = inTrash ? (canRestore ? [restoring] : []) : (resource.data?.actions.filter((action) => action.bulk) ?? [])
  const canDelete = (inTrash ? resource.data?.bulk_force_delete : resource.data?.bulk_delete) ?? false
  const canExport = resource.data?.can_export ?? false
  const pick =
    bulk.length > 0 || canDelete || canExport
      ? {
          selection,
          onToggle: (rows: Row[], key: string, shift: boolean) => select(toggle(selection, rows, key, shift, picked.last), key),
          onPage: (rows: Row[]) => select(togglePage(selection, rows)),
          // Rows of the list before this one stay up while it loads.
          disabled: records.isPlaceholderData,
        }
      : undefined
  const picks = count(selection)
  // Every match can be selected once the whole page is, unless the search
  // service left its say out.
  const ticked =
    !selection.all && page && !waiting && !records.isPlaceholderData && !page.search_fallback && page.data.length > 0 && page.data.every((record) => selection.keys.has(record.key))
  const elsewhere = page !== undefined && (page.has_more || page.previous_cursor !== null || page.page > 1)
  // More than a capped total counts may still be within what the queue takes.
  const tooManyOrUnknown = queues ? 'uncounted' : 'over'
  const matches = !ticked
    ? undefined
    : total === null
      ? elsewhere
        ? 'uncounted'
        : undefined
      : total.more
        ? tooManyOrUnknown
        : total.count > page.data.length
          ? total.count
          : undefined
  const counted = (found: number, more = false) =>
    m('countNamed', { count: formatCounted({ count: found, more }, locale), name: found === 1 && !more ? noun.one : noun.many })
  // What the Export button of the toolbar, or of the selection, would write.
  const exportOf = (keys: string[] | undefined, what: string | undefined) => {
    if (!canExport || !columns) return undefined
    const wanted: Wanted = {
      query: { ...matched, sort: state.sort },
      columns: columns.map((column) => column.name),
      keys,
      done: what === undefined ? m('exportedAll', { name: noun.many }) : m('exported', { what }),
      // Only a number that is the whole of it is said.
      preparing: total && !total.more ? m('exportPreparing', { what: counted(total.count) }) : m('exportPreparingFile'),
    }

    const tooMany = keys !== undefined && keys.length > mostExported

    return (
      <ExportMenu
        busy={exporting.busy}
        holds={tooMany ? m('exportPicked', { count: mostExported }) : m('exportHolds', { what: what ?? m('allMatching', { name: noun.many }) })}
        onPick={tooMany ? undefined : (format) => void exporting.start(format, wanted)}
      />
    )
  }
  const runOn = (action: ApiAction, from: HTMLElement | null) => {
    notice(undefined)
    // Each run has a dialog of its own, also after one that never got to open.
    runs.current += 1
    setRunning({ id: runs.current, action, selection, matching: { ...matched, count: 0, left: 0 }, open: true, from })
    void askBulk().then((arrived) => arrived || setRunning(undefined))
  }
  const deleting: ApiAction = {
    ...(inTrash
      ? { name: 'force-delete', label: m('forceDelete'), confirm: m('deleteHint') }
      : resource.data?.trash
        ? { name: 'delete', label: m('moveToTrash'), confirm: m(canRestore ? 'restorableMany' : 'restorableLaterMany') }
        : { name: 'delete', label: m('delete'), confirm: m('deleteHint') }),
    icon: '',
    danger: true,
    form: false,
    bulk: true,
    queue: queues,
  }
  // What a run left undone or was refused stays selected, to be put right.
  const ran = (sum: Sum) => {
    const titles = running && !running.selection.all ? running.selection.keys : undefined
    const left = new Map(sum.failures.map((one) => [one.key, one.title || one.key]))
    for (const key of sum.pending) left.set(key, titles?.get(key) ?? key)
    select(left.size > 0 ? { all: false, keys: left } : nothingPicked)
  }

  return (
    <div className="flex flex-col gap-5">
      {label !== undefined && (
        <div className="flex min-h-9 flex-wrap items-center gap-3">
          <h1 ref={heading} tabIndex={-1} className="title grow">
            {label}
          </h1>
          <div className={`flex flex-wrap items-center gap-3 ${resource.data?.page_actions.length ? 'max-sm:basis-full' : ''}`}>
            <ActionButtons
              actions={inTrash ? [] : (resource.data?.page_actions ?? [])}
              busy={actions.busy}
              onPick={(action, from) => actions.start(action, { kind: 'page' }, () => from)}
            />
            {create}
          </div>
        </div>
      )}
      <div className="card overflow-clip">
        {resource.data && tabs.length > 0 && (
          <Tabs
            label={resource.data.label}
            tabs={tabs}
            current={tab}
            counts={counts.data?.counts}
            href={(to) => `/${slug}${writeState(changed(state, { tab: to === tabs[0]?.name ? '' : to, page: 1 }), defaults)}`}
            locale={locale}
            trash={resource.data.trash}
          />
        )}
        {resource.data && (
          <div className="flex flex-wrap items-center gap-2 border-b border-line p-3">
            {resource.data.searchable && (
              <SearchBox ref={search} shortcut={searchKey} value={state.search} onSearch={(text) => go({ search: text, page: 1 }, true)} />
            )}
            {(offered.length > 0 || conditions.length > 0) && (
              <Filters
                ref={filtersButton}
                slug={slug}
                filters={offered}
                values={state.filters}
                applied={page?.filters ?? []}
                used={inUse.length}
                onAdvanced={conditions.length > 0 ? () => openBuilder(null) : undefined}
                locale={locale}
                onChange={filter}
                // Not on closing: a number being typed still applies after it.
                onOpenChange={(open) => open && (visit.current = undefined)}
              />
            )}
            <div className="ms-auto flex min-w-0 gap-2">
              <Views
                slug={slug}
                views={views.data?.views}
                failed={views.isError && !views.data}
                selected={selected}
                left={selected ? undefined : saved.find((view) => view.id === last)}
                query={current}
                onSaved={(view) => setLast(view.id)}
                onOpen={(view) => {
                  setLast(view.id)
                  // Read and written again, so nothing in it leads off the list.
                  go({ ...readState(new URLSearchParams(view.query)), page: 1, cursor: '' })
                }}
              />
              <Columns columns={resource.data.columns} chosen={choice} ready={views.isFetched} onChoose={choose} />
              {exportOf(undefined, total ? counted(total.count, total.more) : undefined)}
            </div>
          </div>
        )}
        {inUse.length > 0 && (
          <Chips
            chips={inUse}
            // The advanced filter's chip has no name of its own.
            onRemove={(gone) => go(gone === '' ? { where: '', page: 1 } : { filters: withFilter(state.filters, gone, []), page: 1 })}
            onClear={unfilter}
            fallback={filtersButton}
          />
        )}
        {kept && (
          <div role="alert" className="flex flex-wrap items-center gap-3 border-b border-line bg-sunken px-4 py-2">
            <p className="grow">
              {m('refreshFailed')} {kept.message}
            </p>
            <Button onClick={retry}>{m('retry')}</Button>
          </div>
        )}
        {about !== '' && !error && <p className="border-b border-line px-4 py-2 text-xs text-muted">{about}</p>}
        {error && refused ? (
          <State
            kind="error"
            title={error.message}
            action={
              <div className="flex flex-wrap justify-center gap-2">
                <Button
                  onClick={() => {
                    go({ where: '', page: 1 })
                    heading.current?.focus()
                  }}
                >
                  {m('whereClear')}
                </Button>
                {conditions.length > 0 && <Button onClick={(event) => openBuilder(event.currentTarget)}>{m('whereChange')}</Button>}
              </div>
            }
          />
        ) : error ? (
          <State
            kind="error"
            title={m('listFailed')}
            hint={error.message}
            action={<Button onClick={retry}>{m('retry')}</Button>}
          />
        ) : !resource.data || !columns ? (
          <output className="wait block px-6 py-16 text-center text-muted">{m('loading')}</output>
        ) : none && later ? (
          <State
            kind="empty"
            title={emptyTitle}
            action={
              <Button
                onClick={() => {
                  go({ page: 1 })
                  heading.current?.focus()
                }}
              >
                {m(cursors ? 'goFirst' : 'goFirstPage')}
              </Button>
            }
          />
        ) : none && inUse.length > 0 ? (
          <State
            kind="missing"
            title={emptyTitle}
            action={
              <Button
                onClick={() => {
                  unfilter()
                  heading.current?.focus()
                }}
              >
                {m('clearFilters')}
              </Button>
            }
          />
        ) : none && state.search !== '' ? (
          <State kind="missing" title={emptyTitle} action={<Button onClick={clear}>{m('clearSearch')}</Button>} />
        ) : none ? (
          <State kind="empty" title={emptyTitle} action={create} />
        ) : (
          <>
            <div className="relative">
              {busy && !waiting && <progress aria-label={m('loading')} className="loading-bar wait" />}
              <ListTable
                ref={table}
                editing={{ slug, readAt: page?.readAt ?? 0, Editor, ask: askEditor, onSaved }}
                label={resource.data.label}
                // Nothing is changed in the trash.
                columns={inTrash ? columns.map((column) => ({ ...column, edits: '' })) : columns}
                records={waiting ? undefined : page.data}
                expected={state.perPage}
                sort={page?.sort ?? resource.data.sort}
                onSort={(column) => go({ sort: nextSort(column, state.sort, page?.sort === '' ? '' : resource.data.sort), page: 1 })}
                busy={busy}
                locale={locale}
                now={new Date(page?.readAt ?? 0)}
                href={canView ? address : undefined}
                onOpen={canView ? (key) => navigate(address(key)) : undefined}
                menu={menu}
                pick={pick}
                totals={footer}
              />
            </div>
            {!waiting && (
              <Pagination
                range={range}
                perPage={state.perPage}
                locale={locale}
                onPrevious={
                  cursors
                    ? toCursor(page.previous_cursor)
                    : page.page > 1
                      ? () => go({ page: page.page - 1 })
                      : undefined
                }
                onNext={cursors ? toCursor(page.next_cursor) : page.has_more ? () => go({ page: page.page + 1 }) : undefined}
                onPerPage={(perPage) => go({ perPage, page: 1 })}
              />
            )}
          </>
        )}
      </div>
      {picks > 0 && Bar && (
        <Bar
          selection={selection}
          matches={matches}
          most={most}
          actions={bulk}
          canDelete={canDelete}
          deleteLabel={m(inTrash ? 'forceDelete' : 'delete')}
          exporting={exportOf(selection.all ? undefined : [...selection.keys.keys()], counted(count(selection)))}
          locale={locale}
          onCount={() => countMatching(matched)}
          onAll={(found) => {
            select({ all: true, count: found })
            // The button that was pressed goes away.
            table.current?.focus()
          }}
          onClear={() => {
            select(nothingPicked)
            table.current?.focus()
          }}
          onPick={runOn}
          onDelete={(from) => runOn(deleting, from)}
        />
      )}
      {running && Bulk && resource.data && (
        <Bulk
          key={running.id}
          slug={slug}
          action={running.action}
          selection={running.selection}
          matching={running.matching}
          singular={resource.data.singular}
          plural={resource.data.label}
          locale={locale}
          open={running.open}
          // What ran it leaves with the bar when nothing stays selected.
          returnTo={() => (running.from?.isConnected ? running.from : heading.current)}
          onRan={ran}
          onClose={() => requestAnimationFrame(() => setRunning((now) => now && { ...now, open: false }))}
          onClosed={() => setRunning(undefined)}
        />
      )}
      {/* Said once for a selection, not for each part of a run. */}
      <output className="sr-only">{picks > 0 ? m('selected', { count: new Intl.NumberFormat(locale).format(picks) }) : ''}</output>
      {building && Builder && draft && resource.data && (
        <Builder
          open={building.open}
          slug={slug}
          fields={conditions}
          group={draft.group}
          named={[...(page?.where ?? []), ...draft.named]}
          locale={locale}
          onChange={(group) => setDraft((now) => now && { ...now, group })}
          onNamed={(justPicked) => setDraft((now) => now && { ...now, named: [...now.named, justPicked] })}
          onApply={(where) => {
            // The dialog stays until it has closed, which hands the focus back.
            setBuilding((now) => now && { ...now, open: false, applied: true })
            go({ where, page: 1 })
          }}
          onClose={() => setBuilding((now) => now && { ...now, open: false })}
          onClosed={() => {
            const from = building.from
            setBuilding(undefined)
            if (building.applied) setDraft(undefined)
            if (!from?.isConnected) filtersButton.current?.focus()
          }}
          returnTo={() => (building.from?.isConnected ? building.from : null)}
        />
      )}
      {actions.dialog}
      {remove.dialog}
      {/* Always there, so that what changes in it is read out. */}
      <output className="sr-only">{announcement}</output>
    </div>
  )
}

// A refused resource is in no menu, so its address names it.
function words(slug: string): string {
  const text = slug.replaceAll('-', ' ')

  return text.charAt(0).toUpperCase() + text.slice(1)
}
