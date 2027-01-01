import { Trash2Icon } from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import type { ApiAction, Counted } from '../api/queries'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import { ActionButtons } from './ActionButtons'
import { count, mostInPage, mostSelected, type Selection } from './selection'

export interface SelectionBarProps {
  selection: Selection
  /**
   * How many match, when every one of them could be selected too: 'over' is
   * more than a run takes, and 'uncounted' is asked for before it is offered.
   */
  matches: number | 'over' | 'uncounted' | undefined
  /** The most a run over all that match may hold. */
  most: number
  /** The actions that run on many records. */
  actions: ApiAction[]
  canDelete: boolean
  deleteLabel: string
  /** The button that exports what is selected, for those who may. */
  exporting?: ReactNode
  locale: string
  onCount: () => Promise<Counted>
  onAll: (count: number) => void
  onClear: () => void
  /** from is what the focus goes back to. */
  onPick: (action: ApiAction, from: HTMLElement | null) => void
  onDelete: (from: HTMLElement) => void
}

/** What may be done to the records picked on a list. It floats at the bottom. */
export default function SelectionBar({ selection, matches, most, actions, canDelete, deleteLabel, exporting, locale, onCount, onAll, onClear, onPick, onDelete }: SelectionBarProps) {
  const number = (value: number) => new Intl.NumberFormat(locale).format(value)
  const selected = count(selection)

  return (
    <section
      aria-label={m('selection')}
      data-selection
      className="card pop sticky bottom-4 z-2 flex flex-wrap items-center gap-3 px-4 py-3 shadow-pop"
    >
      <p className="font-medium tabular-nums">{m('selected', { count: number(selected) })}</p>
      {matches !== undefined && !selection.all && <SelectAll matches={matches} most={most} locale={locale} onCount={onCount} onAll={onAll} />}
      {!selection.all && selected >= mostSelected && matches === undefined && <p className="text-muted">{m('selectAtMost', { count: number(mostSelected) })}</p>}
      <div className="ms-auto flex flex-wrap gap-2">
        <ActionButtons
          actions={actions}
          busy={false}
          onPick={onPick}
          inPageOnly={selected > mostInPage ? m('onlyInPage', { count: number(mostInPage) }) : undefined}
        />
        {exporting}
        {canDelete && (
          <button type="button" className={`${buttonClass()} text-danger`} onClick={(event) => onDelete(event.currentTarget)}>
            <Trash2Icon aria-hidden="true" className="size-4" />
            {deleteLabel}
          </button>
        )}
        <Button variant="quiet" onClick={onClear}>
          {m('clear')}
        </Button>
      </div>
    </section>
  )
}

type SelectAllProps = Pick<SelectionBarProps, 'most' | 'locale' | 'onCount' | 'onAll'> & { matches: number | 'over' | 'uncounted' }

function SelectAll({ matches, most, locale, onCount, onAll }: SelectAllProps) {
  const [asked, setAsked] = useState<{ count?: number; over?: boolean; failed?: string; busy?: boolean }>({})
  const over = useRef<HTMLParagraphElement>(null)
  // The button that was pressed goes away with the answer.
  useEffect(() => {
    // The bar is always in view, and WebKit would scroll the page to it.
    if (asked.over) over.current?.focus({ preventScroll: true })
  }, [asked.over])
  const number = (value: number) => new Intl.NumberFormat(locale).format(value)
  const total = typeof matches === 'number' ? matches : asked.count

  if (matches === 'over' || asked.over || (total !== undefined && total > most)) {
    return (
      <p ref={over} tabIndex={-1} className="text-muted">
        {m('tooMany', { count: number(most) })}
      </p>
    )
  }
  const ask = async () => {
    setAsked({ busy: true })
    try {
      const counted = await onCount()
      setAsked(counted.more || counted.count > most ? { over: true } : { count: counted.count })
    } catch (error) {
      setAsked({ failed: error instanceof Error ? error.message : String(error) })
    }
  }

  return (
    <>
      <Button variant="quiet" aria-disabled={asked.busy} onClick={() => (total === undefined ? !asked.busy && void ask() : onAll(total))}>
        {total === undefined ? m('selectAllThatMatch') : m('selectAll', { count: number(total) })}
      </Button>
      {asked.failed !== undefined && (
        <p role="alert" className="text-danger">
          {asked.failed}
        </p>
      )}
    </>
  )
}
