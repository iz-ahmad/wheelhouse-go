import { type ComponentProps, type ReactNode, useCallback, useRef, useState } from 'react'
import { useKeptFocus, useOnDemand } from '../shell/onDemand'
import type { MenuEntry } from './ActionMenu'

const loadMenu = () => import('./ActionMenu')

interface Props {
  entries: MenuEntry[]
  note?: string
  trigger: ComponentProps<'button'>
  face: ReactNode
  /** True as the menu is pointed at or asked for, false as it closes. */
  onWanted?: (wanted: boolean) => void
}

/** A menu whose button stands in for it until its script is here. */
export function LazyMenu({ entries, note, trigger, face, onWanted }: Props) {
  const [Menu, fetch, ask] = useOnDemand(loadMenu)
  const [asked, setAsked] = useState(false)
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
  const from = () => button.current

  if (Menu) {
    return <Menu entries={entries} note={note} from={from} trigger={trigger} face={face} triggerRef={take} defaultOpen={asked} onOpenChange={onWanted} />
  }

  return (
    <button
      {...trigger}
      ref={take}
      aria-haspopup="menu"
      aria-expanded="false"
      onPointerEnter={() => {
        onWanted?.(true)
        void fetch()
      }}
      onFocus={() => void fetch()}
      onClick={() => {
        onWanted?.(true)
        setAsked(true)
        void ask().then((arrived) => arrived || setAsked(false))
      }}
    >
      {face}
    </button>
  )
}
