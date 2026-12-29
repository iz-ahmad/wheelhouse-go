import { ChevronDownIcon } from 'lucide-react'
import { useId } from 'react'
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
  /** Why an action that isn't queued can't be chosen now. */
  inPageOnly?: string | undefined
}

/** One action is a button, and more are in a menu. */
export function ActionButtons({ actions, busy, onPick, inPageOnly }: Props) {
  const about = useId()
  const reason = (action: ApiAction) => (action.queue ? undefined : inPageOnly)
  const only = actions.length === 1 ? actions[0] : undefined
  if (only) {
    const unable = reason(only)

    return (
      <>
        <button
          type="button"
          aria-disabled={busy || unable !== undefined || undefined}
          aria-describedby={unable === undefined ? undefined : about}
          className={`${buttonClass()} ${only.danger ? 'text-danger' : ''}`}
          onClick={(event) => unable === undefined && onPick(only, event.currentTarget)}
        >
          {only.label}
        </button>
        {unable !== undefined && (
          <p id={about} className="self-center text-xs text-muted">
            {unable}
          </p>
        )}
      </>
    )
  }

  return actions.length > 1 ? (
    <LazyMenu
      entries={actions.map((action) => entry(action, (from) => onPick(action, from), reason(action)))}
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
