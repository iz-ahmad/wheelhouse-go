import { Link2Icon, PlusIcon } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { useLocation } from 'wouter'
import { RowActions } from '../actions/RowActions'
import type { useAction } from '../actions/useAction'
import type { useRowDelete } from '../actions/useRowDelete'
import { ApiError } from '../api/client'
import { useFormSchema, useRecords, useResource } from '../api/queries'
import type { components } from '../api/schema'
import { inSentence } from '../form/words'
import { shownColumn } from '../list/columns'
import { formatRange, formatShown } from '../list/format'
import { ListTable } from '../list/ListTable'
import { firstPage, nextSort } from '../list/listState'
import { Pagination } from '../list/Pagination'
import { SearchBox } from '../list/SearchBox'
import { m } from '../messages'
import { Button } from '../ui/Button'
import { State } from '../ui/State'
import { type TableState, tableSearch } from './tableState'

// A record's page has more on it than its table.
const perPage = 10

interface Props {
  table: components['schemas']['ApiTable']
  /** The parent's relationship, as the API takes it. */
  via: string
  state: TableState
  /** Whether a tab already names the table on screen. */
  tabbed: boolean
  locale: string
  /** Held outside, so that their dialogs stay while another table shows. */
  actions: ReturnType<typeof useAction>
  remove: ReturnType<typeof useRowDelete>
  /** Opens the dialog of a new record, or of the one called key. */
  onDialog: (key: string | undefined, returnTo: () => HTMLElement | null) => void
  /** Set where the user may change the parent's links. */
  onLink?: ((change: LinkChange, returnTo: () => HTMLElement | null) => void) | undefined
}

/** Attaching, or changing or removing the link to one record. */
export type LinkChange = { related?: { key: string; title: string }; detaching?: boolean }

export function RelationTable({ table, via, state, tabbed, locale, actions, remove, onDialog, onLink }: Props) {
  const { slug } = table
  const [path, navigate] = useLocation()
  const resource = useResource(slug)
  // A resource without a form has nothing to edit.
  const form = useFormSchema(slug)
  const editable = (form.data?.fields.length ?? 0) > 0
  const records = useRecords(
    slug,
    { ...firstPage, perPage, page: state.page, sort: state.sort, search: state.q, cursor: state.cursor },
    resource.data,
    via,
  )
  const heading = useRef<HTMLHeadingElement>(null)
  const list = useRef<HTMLElement>(null)
  const search = useRef<HTMLInputElement>(null)
  // A search typed just before leaving must not call the person back.
  const shown = useRef(false)
  useLayoutEffect(() => {
    shown.current = true

    return () => {
      shown.current = false
    }
  }, [])

  const go = (change: Partial<TableState>, replace = false) => {
    // A cursor is for one order of one set of rows.
    const next = tableSearch({ ...state, cursor: '', ...change })
    if (shown.current && next !== tableSearch(state)) {
      navigate(`${path}${next}`, { replace })
    }
  }
  const page = records.data
  const failure = resource.error ?? records.error
  const status = failure instanceof ApiError ? failure.status : 0
  // Rows already on screen outlast a server that can't answer for a while.
  const passing = status === 0 || status === 429 || status >= 500
  const kept = failure && passing && resource.data && page && !records.isPlaceholderData ? failure : null
  const error = kept ? null : failure
  const columns = resource.data && [
    ...resource.data.columns
      .filter((column) => !table.hidden.includes(column.name))
      .filter((column, index) => shownColumn(column, index, {})),
    ...table.pivot_columns,
  ]
  const cursors = resource.data?.paging === 'cursor'
  const later = cursors ? state.cursor !== '' : state.page > 1
  const none = page !== undefined && page.data.length === 0 && !records.isPlaceholderData
  const waiting = page === undefined || (page.data.length === 0 && records.isPlaceholderData)
  const busy = waiting || records.isPlaceholderData
  const total = page && page.total !== null ? { count: page.total, more: page.total_capped } : null
  const noun = { one: inSentence(table.singular, locale), many: inSentence(table.label, locale) }
  const range =
    !page || waiting ? '' : cursors ? formatShown(page.data.length, total, noun, locale) : formatRange(page.page, page.per_page, page.data.length, total, locale)
  const emptyTitle = later ? m('pageEmpty') : state.q !== '' ? m('noMatch', { name: table.label, search: state.q }) : m('noRelatedYet', { name: noun.many })
  const retry = () => {
    // The button goes away while the next try runs.
    heading.current?.focus()
    void (resource.isError ? resource.refetch() : records.refetch())
  }
  const toTable = () => (list.current ?? heading.current)?.focus()
  const address = (key: string) => `/${slug}/${encodeURIComponent(key)}`
  const opens = resource.data?.can_view === true
  const menu =
    resource.data && opens && (editable || onLink !== undefined || resource.data.actions.length > 0 || resource.data.can_delete)
      ? (key: string, name: string) => {
          // The row may have left by the time there is focus to give back.
          const back = (from: HTMLElement | null) => () => (from?.isConnected ? from : (list.current ?? heading.current))

          return (
            <RowActions
              slug={slug}
              recordKey={key}
              name={name}
              actions={resource.data.actions}
              onPick={(action, of, from) => actions.start(action, { kind: 'record', key, title: of }, back(from))}
              onDelete={(of, from, restorable) => remove.ask(key, of, back(from), restorable)}
              onEdit={editable ? (from) => onDialog(key, back(from)) : undefined}
              link={
                onLink && {
                  onEdit:
                    table.pivot_form.fields.length > 0 ? (title, from) => onLink({ related: { key, title } }, back(from)) : undefined,
                  onDetach: (title, from) => onLink({ related: { key, title }, detaching: true }, back(from)),
                }
              }
              onLost={toTable}
            />
          )
        }
      : undefined

  // One that holds a single record offers another only once it has none.
  const creates = table.creates && (!table.one || (page?.data.length === 0 && state.q === ''))
  const bare = tabbed && !resource.data?.searchable && !creates && !onLink

  return (
    <div>
      <div className={bare ? 'sr-only' : 'flex flex-wrap items-center gap-2 border-b border-line p-3'}>
        <h2 ref={heading} tabIndex={-1} className={tabbed ? 'sr-only' : 'grow ps-1 text-base font-semibold'}>
          {table.label}
        </h2>
        {resource.data?.searchable && <SearchBox ref={search} shortcut={undefined} value={state.q} onSearch={(q) => go({ q, page: 1 }, true)} />}
        {onLink && (
          <Button
            className="ms-auto"
            onClick={(event) => {
              const from = event.currentTarget
              onLink({}, () => from)
            }}
          >
            <Link2Icon aria-hidden="true" className="size-4" />
            {m('attachOne', { name: noun.many })}
          </Button>
        )}
        {creates && (
          <Button
            variant="primary"
            className={onLink ? undefined : 'ms-auto'}
            onClick={(event) => {
              const from = event.currentTarget
              // A single record takes the button away with it.
              onDialog(undefined, () => (from.isConnected && !table.one ? from : heading.current))
            }}
          >
            <PlusIcon aria-hidden="true" className="size-4" />
            {m('newOne', { name: noun.one })}
          </Button>
        )}
      </div>
      {kept && (
        <div role="alert" className="flex flex-wrap items-center gap-3 border-b border-line bg-sunken px-4 py-2">
          <p className="grow">
            {m('refreshFailed')} {kept.message}
          </p>
          <Button onClick={retry}>{m('retry')}</Button>
        </div>
      )}
      {error ? (
        <State kind="error" title={m('listFailed')} hint={error.message} action={<Button onClick={retry}>{m('retry')}</Button>} />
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
      ) : none && state.q !== '' ? (
        <State
          kind="missing"
          title={emptyTitle}
          action={
            <Button
              onClick={() => {
                go({ q: '', page: 1 }, true)
                search.current?.focus()
              }}
            >
              {m('clearSearch')}
            </Button>
          }
        />
      ) : none ? (
        <State kind="empty" title={emptyTitle} />
      ) : (
        <>
          <div className="relative">
            {busy && !waiting && <progress aria-label={m('loading')} className="loading-bar wait" />}
            <ListTable
              ref={list}
              label={table.label}
              columns={columns}
              records={waiting ? undefined : page.data}
              expected={3}
              sort={page?.sort ?? resource.data.sort}
              onSort={(column) => go({ sort: nextSort(column, state.sort, page?.sort === '' ? '' : resource.data.sort), page: 1 })}
              busy={busy}
              locale={locale}
              now={new Date(page?.readAt ?? 0)}
              href={opens ? address : undefined}
              onOpen={opens ? (key) => navigate(address(key)) : undefined}
              menu={menu}
              pick={undefined}
              totals={undefined}
            />
          </div>
          {!waiting && (later || page.has_more || (total?.count ?? 0) > perPage) && (
            <Pagination
              range={range}
              perPage={perPage}
              locale={locale}
              onPrevious={
                cursors
                  ? page.previous_cursor === null
                    ? undefined
                    : () => go({ cursor: page.previous_cursor ?? '' })
                  : page.page > 1
                    ? () => go({ page: page.page - 1 })
                    : undefined
              }
              onNext={
                cursors
                  ? page.next_cursor === null
                    ? undefined
                    : () => go({ cursor: page.next_cursor ?? '' })
                  : page.has_more
                    ? () => go({ page: page.page + 1 })
                    : undefined
              }
            />
          )}
        </>
      )}
      {/* Always there, so that what changes in it is read out. */}
      <output className="sr-only">{error || !resource.data ? '' : none ? emptyTitle : range}</output>
    </div>
  )
}
