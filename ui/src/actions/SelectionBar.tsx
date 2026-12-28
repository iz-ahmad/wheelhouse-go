import { Trash2Icon } from 'lucide-react'
import type { ApiAction } from '../api/queries'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import { ActionButtons } from './ActionButtons'
import { count, mostSelected, type Selection } from './selection'

// What a run over all that match may hold.
const mostMatching = 10_000

export interface SelectionBarProps {
  selection: Selection
  /** How many match, when every one of them could be selected too. */
  matches: number | undefined
  /** The actions that run on many records. */
  actions: ApiAction[]
  canDelete: boolean
  deleteLabel: string
  locale: string
  onAll: () => void
  onClear: () => void
  /** from is what the focus goes back to. */
  onPick: (action: ApiAction, from: HTMLElement | null) => void
  onDelete: (from: HTMLElement) => void
}

/** What may be done to the records picked on a list. It floats at the bottom. */
export default function SelectionBar({ selection, matches, actions, canDelete, deleteLabel, locale, onAll, onClear, onPick, onDelete }: SelectionBarProps) {
  const number = (value: number) => new Intl.NumberFormat(locale).format(value)
  const selected = count(selection)

  return (
    <section
      aria-label={m('selection')}
      data-selection
      className="card pop sticky bottom-4 z-2 flex flex-wrap items-center gap-3 px-4 py-3 shadow-pop"
    >
      <p className="font-medium tabular-nums">{m('selected', { count: number(selected) })}</p>
      {matches !== undefined &&
        (matches > mostMatching ? (
          <p className="text-muted">{m('tooMany', { count: number(mostMatching) })}</p>
        ) : (
          <Button variant="quiet" onClick={onAll}>
            {m('selectAll', { count: number(matches) })}
          </Button>
        ))}
      {!selection.all && selected >= mostSelected && matches === undefined && <p className="text-muted">{m('selectAtMost', { count: number(mostSelected) })}</p>}
      <div className="ms-auto flex flex-wrap gap-2">
        <ActionButtons actions={actions} busy={false} onPick={onPick} />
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
