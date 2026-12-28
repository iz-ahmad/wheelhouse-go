import { ChevronDownIcon } from 'lucide-react'
import type { ApiAction } from '../api/queries'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { entry } from './entries'
import { LazyMenu } from './LazyMenu'

interface Props {
  actions: ApiAction[]
  busy: boolean
  /** from is what the focus goes back to. */
  onPick: (action: ApiAction, from: HTMLElement | null) => void
}

/** One action is a button, and more are in a menu. */
export function ActionButtons({ actions, busy, onPick }: Props) {
  const only = actions.length === 1 ? actions[0] : undefined
  if (only) {
    return (
      <button
        type="button"
        aria-disabled={busy || undefined}
        className={`${buttonClass()} ${only.danger ? 'text-danger' : ''}`}
        onClick={(event) => onPick(only, event.currentTarget)}
      >
        {only.label}
      </button>
    )
  }

  return actions.length > 1 ? (
    <LazyMenu
      entries={actions.map((action) => entry(action, (from) => onPick(action, from)))}
      trigger={{ type: 'button', className: buttonClass(), 'aria-disabled': busy || undefined }}
      face={
        <>
          {m('actions')}
          <ChevronDownIcon aria-hidden="true" className="size-4" />
        </>
      }
    />
  ) : null
}
