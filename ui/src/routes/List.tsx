import { Tooltip } from '@base-ui/react/tooltip'
import { useRef } from 'react'
import { Link, useLocation } from 'wouter'
import { useSearch } from 'wouter/use-browser-location'
import { ApiError } from '../api/client'
import { type NavigationItem, useRecords, useResource } from '../api/queries'
import { inSentence } from '../form/words'
import { formatRange } from '../list/format'
import { ListTable } from '../list/ListTable'
import { firstPage, type ListState, nextSort, readState, writeState } from '../list/listState'
import { Pagination } from '../list/Pagination'
import { SearchBox } from '../list/SearchBox'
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
  const records = useRecords(slug, { page: state.page, per_page: state.perPage, sort: state.sort, search: state.search })
  const search = useRef<HTMLInputElement>(null)
  const table = useRef<HTMLElement>(null)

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

  const go = (change: Partial<ListState>, replace = false) => {
    const defaults = { ...firstPage, sort: resource.data?.sort ?? '' }
    const next = writeState({ ...state, ...change }, defaults)
    // A second press before the answer arrives would add the same entry again.
    if (next !== writeState(state, defaults)) {
      navigate(`/${slug}${next}`, { replace })
    }
  }
  const page = records.data
  const none = page !== undefined && page.data.length === 0 && !records.isPlaceholderData
  const waiting = page === undefined || (page.data.length === 0 && records.isPlaceholderData)
  const name = label ?? ''
  const emptyTitle =
    state.page > 1
      ? m('pageEmpty')
      : state.search !== ''
        ? m('noMatch', { name, search: state.search })
        : m('noneYet', { name })
  const range = page && !waiting ? formatRange(page.page, page.per_page, page.data.length, page.total, locale) : ''
  const announcement = error || !resource.data ? '' : none ? emptyTitle : range
  const clear = () => {
    go({ search: '', page: 1 }, true)
    search.current?.focus()
  }
  const retry = () => {
    // The button goes away while the next try runs.
    heading.current?.focus()
    void (resource.isError ? resource.refetch() : records.refetch())
  }

  return (
    <div className="flex flex-col gap-4">
      {label !== undefined && (
        <div className="flex flex-wrap items-center gap-3">
          <h1 ref={heading} tabIndex={-1} className="grow text-xl font-semibold wrap-anywhere">
            {label}
          </h1>
          {resource.data?.can_create && (
            <Link href={`/${slug}/new`} className={buttonClass('primary')}>
              {m('newOne', { name: inSentence(resource.data.singular, locale) })}
            </Link>
          )}
        </div>
      )}
      {resource.data?.searchable && (
        <SearchBox ref={search} value={state.search} onSearch={(text) => go({ search: text, page: 1 }, true)} />
      )}
      {kept && (
        <div role="alert" className="flex flex-wrap items-center gap-3 rounded-md border border-line bg-sunken px-3 py-2">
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
        <output>{m('loading')}</output>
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
      ) : none && state.search !== '' ? (
        <State
          kind="missing"
          title={emptyTitle}
          action={<Button onClick={clear}>{m('clearSearch')}</Button>}
        />
      ) : none ? (
        <State kind="empty" title={emptyTitle} />
      ) : (
        <Tooltip.Provider delay={200}>
          <ListTable
            ref={table}
            label={resource.data.label}
            columns={resource.data.columns}
            records={waiting ? undefined : page.data}
            expected={state.perPage}
            sort={page?.sort ?? resource.data.sort}
            onSort={(column) => go({ sort: nextSort(column, state.sort, resource.data.sort), page: 1 })}
            busy={waiting || records.isPlaceholderData}
            locale={locale}
            now={new Date(page?.readAt ?? 0)}
            href={resource.data.can_view ? (key) => `/${slug}/${encodeURIComponent(key)}` : undefined}
          />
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
        </Tooltip.Provider>
      )}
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
