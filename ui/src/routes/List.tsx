import { PlusIcon } from 'lucide-react'
import { useRef } from 'react'
import { Link, useLocation } from 'wouter'
import { useSearch } from 'wouter/use-browser-location'
import { ApiError } from '../api/client'
import { type NavigationItem, useRecords, useResource, useTabCounts } from '../api/queries'
import { inSentence } from '../form/words'
import { Chips } from '../list/Chips'
import { chipText } from '../list/filters'
import { Filters } from '../list/Filters'
import { formatRange } from '../list/format'
import { ListTable } from '../list/ListTable'
import { chosen, firstPage, type ListState, nextSort, readState, withFilter, writeState } from '../list/listState'
import { Pagination } from '../list/Pagination'
import { SearchBox } from '../list/SearchBox'
import { Tabs } from '../list/Tabs'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { Button, buttonClass } from '../ui/Button'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

interface Props {
  slug: string
  items: NavigationItem[]
  locale: string
}

export default function List({ slug, items, locale }: Props) {
  const [, navigate] = useLocation()
  const state = readState(new URLSearchParams(useSearch()))
  const resource = useResource(slug)
  const records = useRecords(slug, state, resource.data?.filters)
  const search = useRef<HTMLInputElement>(null)
  const table = useRef<HTMLElement>(null)
  const filtersButton = useRef<HTMLButtonElement>(null)
  // The address the open filter panel last wrote.
  const visit = useRef<string>(undefined)
  const tabs = resource.data?.tabs ?? []
  const counts = useTabCounts(slug, tabs.some((tab) => tab.count))

  const failure = resource.error ?? records.error
  const status = failure instanceof ApiError ? failure.status : 0
  // Rows already on screen outlast a server that can't answer for a while.
  const passing = status === 0 || status === 429 || status >= 500
  const kept = failure && passing && resource.data && records.data && !records.isPlaceholderData ? failure : null
  const error = kept ? null : failure
  const label = resource.data?.label ?? items.find((item) => item.slug === slug)?.label
  const title = status === 403 ? m('denied', { name: label ?? words(slug) }) : status === 404 ? undefined : label
  const heading = useHeading(title)

  if (status === 404) {
    return <NotFound />
  }
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }

  const defaults = { ...firstPage, sort: resource.data?.sort ?? '' }
  const go = (change: Partial<ListState>, replace = false) => {
    const next = writeState({ ...state, ...change }, defaults)
    // A second press before the answer arrives would add the same entry again.
    if (next !== writeState(state, defaults)) {
      navigate(`/${slug}${next}`, { replace })
    }

    return next
  }
  // One visit to the panel is one step for Back, however many changes it makes.
  const filter = (changed: string, values: string[]) => {
    const again = visit.current === writeState(state, defaults)
    visit.current = go({ filters: withFilter(state.filters, changed, values), page: 1 }, again)
  }
  const page = records.data
  const offered = resource.data?.filters ?? []
  // What the server says it used, and the address still asks for.
  const chips = (page?.filters ?? []).flatMap((applied) => {
    const of = offered.find((one) => one.name === applied.name)
    const values = chosen(state.filters, applied.name)

    return of && values.length > 0
      ? [{ name: of.name, label: of.label, text: chipText(of, applied, values, locale, new Date(page?.readAt ?? 0)) }]
      : []
  })
  const tab = (tabs.find((one) => one.name === state.tab) ?? tabs[0])?.name ?? ''
  const narrowing = tabs.find((one) => one.name === page?.tab && one.name !== 'all')
  const none = page !== undefined && page.data.length === 0 && !records.isPlaceholderData
  const waiting = page === undefined || (page.data.length === 0 && records.isPlaceholderData)
  const name = label ?? ''
  const emptyTitle =
    state.page > 1
      ? m('pageEmpty')
      : chips.length > 0
        ? m('noMatchFilters', { name })
        : state.search !== ''
          ? m('noMatch', { name, search: state.search })
          : narrowing
            ? m('noneOnTab', { name, tab: narrowing.label })
            : m('noneYet', { name })
  const range = page && !waiting ? formatRange(page.page, page.per_page, page.data.length, page.total, locale) : ''
  const announcement = error || !resource.data ? '' : none ? emptyTitle : [range, ...chips.map((chip) => chip.text)].filter(Boolean).join('. ')
  const unfilter = () => go({ filters: {}, page: 1 })
  const clear = () => {
    go({ search: '', page: 1 }, true)
    search.current?.focus()
  }
  const retry = () => {
    // The button goes away while the next try runs.
    heading.current?.focus()
    void (resource.isError ? resource.refetch() : records.refetch())
  }

  const create = resource.data?.can_create && (
    <Link href={`/${slug}/new`} className={buttonClass('primary')}>
      <PlusIcon aria-hidden="true" className="size-4" />
      {m('newOne', { name: inSentence(resource.data.singular, locale) })}
    </Link>
  )
  const address = (key: string) => `/${slug}/${encodeURIComponent(key)}`
  const canView = resource.data?.can_view
  const busy = waiting || records.isPlaceholderData

  return (
    <div className="flex flex-col gap-5">
      {label !== undefined && (
        <div className="flex min-h-9 flex-wrap items-center gap-3">
          <h1 ref={heading} tabIndex={-1} className="title grow">
            {label}
          </h1>
          {create}
        </div>
      )}
      <div className="card overflow-clip">
        {resource.data && tabs.length > 0 && (
          <Tabs
            label={resource.data.label}
            tabs={tabs}
            current={tab}
            counts={counts.data?.counts}
            href={(to) => `/${slug}${writeState({ ...state, tab: to === tabs[0]?.name ? '' : to, page: 1 }, defaults)}`}
            locale={locale}
          />
        )}
        {(resource.data?.searchable || offered.length > 0) && (
          <div className="flex items-center gap-2 border-b border-line p-3">
            {resource.data?.searchable && (
              <SearchBox ref={search} value={state.search} onSearch={(text) => go({ search: text, page: 1 }, true)} />
            )}
            {offered.length > 0 && (
              <Filters
                ref={filtersButton}
                slug={slug}
                filters={offered}
                values={state.filters}
                applied={page?.filters ?? []}
                used={chips.length}
                locale={locale}
                onChange={filter}
                // Not on closing: a number being typed still applies after it.
                onOpenChange={(open) => open && (visit.current = undefined)}
              />
            )}
          </div>
        )}
        {chips.length > 0 && (
          <Chips chips={chips} onRemove={(gone) => go({ filters: withFilter(state.filters, gone, []), page: 1 })} onClear={unfilter} fallback={filtersButton} />
        )}
        {kept && (
          <div role="alert" className="flex flex-wrap items-center gap-3 border-b border-line bg-sunken px-4 py-2">
            <p className="grow">
              {m('refreshFailed')} {kept.message}
            </p>
            <Button onClick={retry}>{m('retry')}</Button>
          </div>
        )}
        {error ? (
          <State
            kind="error"
            title={m('listFailed')}
            hint={error.message}
            action={<Button onClick={retry}>{m('retry')}</Button>}
          />
        ) : !resource.data ? (
          <output className="wait block px-6 py-16 text-center text-muted">{m('loading')}</output>
        ) : none && state.page > 1 ? (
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
                {m('goFirstPage')}
              </Button>
            }
          />
        ) : none && chips.length > 0 ? (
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
                label={resource.data.label}
                columns={resource.data.columns}
                records={waiting ? undefined : page.data}
                expected={state.perPage}
                sort={page?.sort ?? resource.data.sort}
                onSort={(column) => go({ sort: nextSort(column, state.sort, resource.data.sort), page: 1 })}
                busy={busy}
                locale={locale}
                now={new Date(page?.readAt ?? 0)}
                href={canView ? address : undefined}
                onOpen={canView ? (key) => navigate(address(key)) : undefined}
              />
            </div>
            {!waiting && (
              <Pagination
                range={range}
                page={page.page}
                perPage={state.perPage}
                hasMore={page.has_more}
                locale={locale}
                onPage={(to) => go({ page: to })}
                onPerPage={(perPage) => go({ perPage, page: 1 })}
              />
            )}
          </>
        )}
      </div>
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
