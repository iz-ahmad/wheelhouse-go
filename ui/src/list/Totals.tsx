import type { components } from '../api/schema'
import { m, type MessageKey } from '../messages'
import { Button } from '../ui/Button'
import { Cell } from './Cell'

type Column = components['schemas']['ApiColumn']
type Total = components['schemas']['ApiTotal']

export interface Footer {
  columns: Column[]
  /** Undefined while they are on their way. */
  data: components['schemas']['ApiTotals']['data'] | undefined
  error: Error | null
  onRetry: () => void
  /** Which records these add up, such as "All 214 products". */
  name: string
  locale: string
  /** What keeps the first column in sight. */
  first: string
  /** Whether rows have a checkbox and a menu, which the row below leaves room for. */
  pick: boolean
  menu: boolean
}

const labels: Record<Total['of'], MessageKey> = {
  sum: 'totalSum',
  avg: 'totalAvg',
  min: 'totalMin',
  max: 'totalMax',
  count: 'totalCount',
}
const numeric = new Set<Column['kind']>(['number', 'decimal', 'money'])
const unread = new Date(0)

export function Totals({ columns, data, error, onRetry, name, locale, first, pick, menu }: Footer) {
  if (error && !data) {
    return (
      <tfoot>
        <tr className="bg-hover">
          <td colSpan={columns.length + Number(pick) + Number(menu)} className="border-t border-line px-4 py-2">
            {/* In sight however far the table is scrolled. */}
            <div role="alert" className="sticky start-4 flex w-fit flex-wrap items-center gap-3">
              <span>{m('totalsFailed')}</span>
              <Button onClick={onRetry}>{m('retry')}</Button>
            </div>
          </td>
        </tr>
      </tfoot>
    )
  }

  return (
    <tfoot>
      <tr className="bg-hover align-top">
        {pick && <td aria-hidden="true" className="border-t border-line" />}
        {columns.map((column, index) => {
          const lines = data
            ? data[column.name]?.map((total) => <Lines key={total.of} total={total} locale={locale} />)
            : column.totals.map((of) => (
                <span key={of} aria-hidden="true" className="skeleton wait my-1 ms-auto block h-3 w-20 max-w-full" />
              ))
          const className = `border-t border-line px-4 py-2 font-normal ${numeric.has(column.kind) ? 'text-end tabular-nums' : 'text-start'} ${first}`

          return index === 0 ? (
            <th key={column.name} scope="row" className={className}>
              <span className="block text-xs font-medium text-muted">{name}</span>
              {lines}
              {!data && <span className="sr-only">{m('loading')}</span>}
            </th>
          ) : (
            <td key={column.name} className={className}>
              {lines}
            </td>
          )
        })}
        {menu && <td aria-hidden="true" className="border-t border-line" />}
      </tr>
    </tfoot>
  )
}

function Lines({ total, locale }: { total: Total; locale: string }) {
  // Money of no records has no currency to be written in.
  const values = total.values.length > 0 ? total.values : [undefined]

  return (
    <>
      {values.map((value, at) => (
        <span key={value?.currency ?? at} className="block">
          {at === 0 && (
            <>
              <span className="text-xs text-muted">{m(labels[total.of])}</span>{' '}
            </>
          )}
          <Cell
            column={{ kind: total.kind, since: false }}
            cell={value && { value: value.value, currency: value.currency, decimals: value.decimals }}
            locale={locale}
            now={unread}
          />
        </span>
      ))}
      {total.more && <span className="block text-xs text-muted">{m('moreCurrencies')}</span>}
    </>
  )
}
