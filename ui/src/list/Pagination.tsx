import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react'
import { m } from '../messages'
import { Button } from '../ui/Button'
import { formatNumber } from './format'
import { pageSizes } from './listState'

interface Props {
  page: number
  perPage: number
  shown: number
  total: number | null
  hasMore: boolean
  locale: string
  onPage: (page: number) => void
  onPerPage: (perPage: number) => void
}

export function Pagination({ page, perPage, shown, total, hasMore, locale, onPage, onPerPage }: Props) {
  const written = (value: number) => formatNumber(String(value), locale)
  const before = (page - 1) * perPage
  const range = { from: written(before + 1), to: written(before + shown) }

  return (
    <nav aria-label={m('pagination')} className="flex flex-wrap items-center justify-between gap-3">
      <output aria-live="polite" className="text-muted tabular-nums">
        {total === null ? m('range', range) : m('rangeOf', { ...range, total: written(total) })}
      </output>
      <div className="flex flex-wrap items-center gap-2">
        <label className="flex items-center gap-2 text-muted">
          {m('rowsPerPage')}
          <select
            value={perPage}
            onChange={(event) => onPerPage(Number(event.target.value))}
            className="min-h-8 rounded-md border border-line bg-page px-2 text-ink"
          >
            {pageSizes.map((size) => (
              <option key={size} value={size}>
                {written(size)}
              </option>
            ))}
          </select>
        </label>
        {/* aria-disabled keeps the focus on a button that has just run out. */}
        <Button aria-disabled={page <= 1} onClick={() => page > 1 && onPage(page - 1)}>
          <ChevronLeftIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
          {m('previous')}
        </Button>
        <Button aria-disabled={!hasMore} onClick={() => hasMore && onPage(page + 1)}>
          {m('next')}
          <ChevronRightIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
        </Button>
      </div>
    </nav>
  )
}
