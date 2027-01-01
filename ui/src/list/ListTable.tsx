import { ArrowDownIcon, ArrowUpIcon, ChevronsUpDownIcon } from 'lucide-react'
import { type MouseEvent, type ReactNode, type Ref, useId } from 'react'
import { Link } from 'wouter'
import { has, pageState, type Row, type Selection } from '../actions/selection'
import type { components } from '../api/schema'
import { m } from '../messages'
import { Cell } from './Cell'
import { EditCell, type Editing } from './EditCell'
import { type Footer, Totals } from './Totals'

type Column = components['schemas']['ApiColumn']

interface Props {
  label: string
  columns: Column[]
  /** Undefined until the first answer arrives. */
  records: components['schemas']['ApiRecord'][] | undefined
  /** How many rows to hold the place of. */
  expected: number
  sort: string
  onSort: (column: string) => void
  busy: boolean
  locale: string
  now: Date
  /** Where a record's first cell leads, when records can be opened. */
  href: ((key: string) => string) | undefined
  /** Opens a record from a click on its row, when records can be opened. */
  onOpen: ((key: string) => void) | undefined
  /** A row's menu, when there is anything to offer. name is how the row names its record. */
  menu: ((key: string, name: string) => ReactNode) | undefined
  /** Checkboxes, when something can be done to many records. */
  pick:
    | {
        selection: Selection
        onToggle: (rows: Row[], key: string, range: boolean) => void
        onPage: (rows: Row[]) => void
        disabled: boolean
      }
    | undefined
  /** What the row under the list says, when a column here has totals. */
  totals: Pick<Footer, 'data' | 'error' | 'name' | 'onRetry'> | undefined
  /** For the columns whose values can be changed in place. Absent where none can. */
  editing?: Editing
  ref: Ref<HTMLElement>
}

const numeric = new Set<Column['kind']>(['number', 'decimal', 'money'])
// The first column stays in sight while the others scroll, after the checkboxes.
// A phone is too narrow to hold it there as well as them and the menu.
const pinned = 'sm:first:sticky first:start-0 first:z-1 first:bg-inherit'
const beside = 'sm:[&:nth-child(2)]:sticky [&:nth-child(2)]:start-11 [&:nth-child(2)]:z-1 [&:nth-child(2)]:bg-inherit'
const stuckStart = 'sticky start-0 z-1 bg-inherit'
const stuckEnd = 'sticky end-0 z-1 bg-inherit'
const atStart = `${stuckStart} w-11 min-w-11 border-b border-line p-0 select-none`
// And the menu's, at the other end.
const atEnd = `${stuckEnd} w-px border-b border-line`
const box = 'size-4 cursor-pointer accent-mark'

export function ListTable({ label, columns, records, expected, sort, onSort, busy, locale, now, href, onOpen, menu, pick, totals, editing, ref }: Props) {
  const caption = useId()
  const rows = records?.map((record) => ({ key: record.key, title: named(record, columns[0]) })) ?? []
  const whole = pick ? pageState(pick.selection, rows) : 'none'
  const first = pick ? beside : pinned

  return (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a region that scrolls has to take the keyboard
    <section ref={ref} aria-labelledby={caption} tabIndex={0} // What is scrolled to for the keyboard stops short of the menus' column.
      className={`overflow-x-auto focus-visible:-outline-offset-2 ${menu ? 'scroll-pe-14' : ''}`}>
      <table aria-busy={busy} className="w-full border-separate border-spacing-0 whitespace-nowrap">
        <caption id={caption} className="sr-only">
          {label}
        </caption>
        <thead>
          <tr className="bg-hover">
            {pick && (
              <th scope="col" className={atStart}>
                <label className="grid size-11 cursor-pointer place-items-center">
                  <input
                    type="checkbox"
                    aria-label={m('selectPage')}
                    className={box}
                    checked={whole === 'all'}
                    ref={(input) => {
                      if (input) input.indeterminate = whole === 'some'
                    }}
                    disabled={pick.disabled || rows.length === 0}
                    onChange={() => pick.onPage(rows)}
                  />
                </label>
              </th>
            )}
            {columns.map((column) => {
              const order = sort === column.name ? 'ascending' : sort === `-${column.name}` ? 'descending' : undefined
              const Arrow = order === 'ascending' ? ArrowUpIcon : order === 'descending' ? ArrowDownIcon : ChevronsUpDownIcon
              const end = numeric.has(column.kind)

              return (
                <th
                  key={column.name}
                  scope="col"
                  aria-sort={order}
                  title={column.help || undefined}
                  className={`border-b border-line px-4 py-2 text-xs font-medium text-muted ${end ? 'text-end' : 'text-start'} ${first}`}
                >
                  {column.sortable ? (
                    <button
                      type="button"
                      onClick={() => onSort(column.name)}
                      className={`-mx-1.5 inline-flex min-h-6 cursor-pointer items-center gap-1 rounded-sm px-1.5 font-medium transition-colors hover:text-ink ${order ? 'text-ink' : ''}`}
                    >
                      {column.label}
                      <Arrow aria-hidden="true" className={`size-3.5 ${order ? '' : 'opacity-50'}`} />
                    </button>
                  ) : (
                    column.label
                  )}
                </th>
              )
            })}
            {menu && (
              <th scope="col" className={atEnd}>
                <span className="sr-only">{m('actions')}</span>
              </th>
            )}
          </tr>
        </thead>
        {records ? (
          <tbody>
            {records.map((record, at) => (
              // oxlint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-noninteractive-element-interactions -- the first cell's link is the way in for everyone else
              <tr
                key={record.key}
                onClick={onOpen && ((event) => plain(event) && onOpen(record.key))}
                className={`group transition-colors hover:bg-hover ${pick && has(pick.selection, record.key) ? 'bg-hover' : 'bg-card'} ${onOpen ? 'cursor-pointer' : ''}`}
              >
                {pick && (
                  <td data-menu className={`group-last:border-b-0 ${atStart}`}>
                    <label className="grid size-11 cursor-pointer place-items-center">
                      <input
                        type="checkbox"
                        aria-label={m('selectRecord', { name: rows[at]?.title ?? record.key })}
                        className={box}
                        checked={has(pick.selection, record.key)}
                        disabled={pick.disabled}
                        // A change tells the keys held, being a click underneath.
                        onChange={(event) => pick.onToggle(rows, record.key, (event.nativeEvent as globalThis.MouseEvent).shiftKey)}
                      />
                    </label>
                  </td>
                )}
                {columns.map((column, index) => {
                  const cell = record.cells[column.name]
                  const drawn = <Cell column={column} cell={cell} locale={locale} now={now} />
                  // A date told as time ago has its own button.
                  const leads = index === 0 && href && !column.since ? href(record.key) : undefined

                  const edited = editing && column.edits ? editing : undefined

                  return (
                    <td
                      key={column.name}
                      // A click beside an editable value doesn't open the record.
                      data-menu={edited ? true : undefined}
                      className={`border-b border-line px-4 py-2.5 group-last:border-b-0 ${numeric.has(column.kind) ? 'text-end tabular-nums' : 'text-start'} ${first}`}
                    >
                      {edited ? (
                        <EditCell
                          editing={edited}
                          column={column}
                          recordKey={record.key}
                          name={rows[at]?.title ?? record.key}
                          cell={cell}
                          locale={locale}
                          now={now}
                          end={index > 0 && index >= columns.length / 2}
                          href={leads}
                        />
                      ) : leads !== undefined ? (
                        <Link href={leads} className="block w-fit rounded-sm font-medium underline-offset-2 hover:underline">
                          {cell?.value ? drawn : record.key}
                        </Link>
                      ) : (
                        drawn
                      )}
                    </td>
                  )
                })}
                {menu && (
                  <td data-menu className={`px-2 py-0.5 text-end group-last:border-b-0 ${atEnd}`}>
                    {menu(record.key, named(record, columns[0]))}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        ) : (
          <tbody aria-hidden="true">
            {Array.from({ length: expected }, (_, row) => (
              <tr key={row}>
                {pick && <td aria-hidden="true" className="border-b border-line" />}
                {columns.map((column) => (
                  <td key={column.name} aria-hidden="true" className="border-b border-line px-4 py-2.5">
                    <span className="skeleton wait my-1 h-3 w-24 max-w-full" />
                  </td>
                ))}
                {menu && <td aria-hidden="true" className="border-b border-line" />}
              </tr>
            ))}
          </tbody>
        )}
        {records && totals && (
          <Totals {...totals} columns={columns} locale={locale} first={first} pick={pick && stuckStart} menu={menu && stuckEnd} />
        )}
      </table>
      {!records && <output className="sr-only">{m('loading')}</output>}
    </section>
  )
}

function named(record: components['schemas']['ApiRecord'], column: Column | undefined): string {
  const cell = column && record.cells[column.name]

  return cell?.label || cell?.value || record.key
}

/** Whether a click means the row, and not a control in it, its text or a new tab. */
function plain(event: MouseEvent<HTMLElement>): boolean {
  // A menu's popup is elsewhere in the page, though its clicks pass through the row.
  const inside = event.target instanceof Node && event.currentTarget.contains(event.target)
  const used = !inside || (event.target instanceof Element && event.target.closest('a, button, [data-menu]'))
  const modified = event.metaKey || event.ctrlKey || event.shiftKey || event.altKey

  return !used && !modified && (getSelection()?.isCollapsed ?? true)
}
