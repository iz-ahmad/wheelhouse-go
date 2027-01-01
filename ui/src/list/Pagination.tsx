import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react'
import { m } from '../messages'
import { Button } from '../ui/Button'
import { SelectBox } from '../ui/SelectBox'
import { formatNumber } from './format'
import { pageSizes } from './listState'

interface Props {
  range: string
  /** The size asked for, which the rows on screen may not have yet. */
  perPage: number
  locale: string
  /** Each is absent at that end of the list. */
  onPrevious: (() => void) | undefined
  onNext: (() => void) | undefined
  /** Absent where the size can't be chosen. */
  onPerPage?: (perPage: number) => void
}

export function Pagination({ range, perPage, locale, onPrevious, onNext, onPerPage }: Props) {
  return (
    <nav aria-label={m('pagination')} className="flex flex-wrap items-center justify-between gap-3 border-t border-line px-4 py-3">
      <p className="text-muted tabular-nums">{range}</p>
      <div className="flex items-center gap-2 max-sm:w-full">
        {onPerPage ? (
          <label className="flex grow items-center gap-2 text-muted">
            {m('rowsPerPage')}
            <SelectBox value={perPage} onChange={(event) => onPerPage(Number(event.target.value))}>
              {pageSizes.map((size) => (
                <option key={size} value={size}>
                  {formatNumber(String(size), locale)}
                </option>
              ))}
            </SelectBox>
          </label>
        ) : (
          <span className="grow" />
        )}
        {/* aria-disabled keeps the focus on a button that has just run out. */}
        <Button aria-disabled={!onPrevious} onClick={onPrevious}>
          <ChevronLeftIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
          <span className="max-sm:sr-only">{m('previous')}</span>
        </Button>
        <Button aria-disabled={!onNext} onClick={onNext}>
          <span className="max-sm:sr-only">{m('next')}</span>
          <ChevronRightIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
        </Button>
      </div>
    </nav>
  )
}
