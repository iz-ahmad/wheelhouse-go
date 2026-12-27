import { ChevronDownIcon } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import type { ApiAction } from '../api/queries'
import { m } from '../messages'
import { useKeptFocus, useOnDemand } from '../shell/onDemand'
import { buttonClass } from '../ui/Button'

const loadMenu = () => import('./ActionMenu')

interface Props {
  actions: ApiAction[]
  busy: boolean
  /** from is what the focus goes back to. */
  onPick: (action: ApiAction, from: HTMLElement | null) => void
}

/** One action is a button, and more are in a menu. */
export function ActionButtons(props: Props) {
  const only = props.actions.length === 1 ? props.actions[0] : undefined
  if (only) {
    return (
      <button
        type="button"
        aria-disabled={props.busy || undefined}
        className={`${buttonClass()} ${only.danger ? 'text-danger' : ''}`}
        onClick={(event) => props.onPick(only, event.currentTarget)}
      >
        {only.label}
      </button>
    )
  }

  return props.actions.length > 1 ? <Several {...props} /> : null
}

function Several({ actions, busy, onPick }: Props) {
  const [Menu, fetch] = useOnDemand(loadMenu)
  const [wanted, setWanted] = useState(false)
  const keep = useKeptFocus()
  const button = useRef<HTMLButtonElement | null>(null)
  // One function for good, so that the focus is read only when the button leaves.
  const take = useCallback(
    (element: HTMLButtonElement | null) => {
      button.current = element

      return keep(element)
    },
    [keep],
  )
  const trigger = { type: 'button' as const, className: buttonClass(), 'aria-disabled': busy || undefined }
  const face = (
    <>
      {m('actions')}
      <ChevronDownIcon aria-hidden="true" className="size-4" />
    </>
  )

  if (Menu) {
    return (
      <Menu
        actions={actions}
        trigger={trigger}
        face={face}
        triggerRef={take}
        defaultOpen={wanted}
        onPick={(action) => onPick(action, button.current)}
      />
    )
  }

  return (
    <button
      {...trigger}
      ref={take}
      aria-haspopup="menu"
      aria-expanded="false"
      onPointerEnter={() => void fetch()}
      onFocus={() => void fetch()}
      onClick={() => {
        setWanted(true)
        void fetch().then((arrived) => arrived || setWanted(false))
      }}
    >
      {face}
    </button>
  )
}
