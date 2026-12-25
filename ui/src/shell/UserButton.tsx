import { useCallback, useRef, useState } from 'react'
import type { Meta } from '../api/queries'
import { buttonClass } from '../ui/Button'
import { useOnDemand } from './onDemand'
import type { UserMenuProps } from './UserMenu'

const load = () => import('./UserMenu')

export const userButtonClass = `${buttonClass('quiet')} min-h-10 px-1.5`

export function UserFace({ user }: { user: Meta['user'] }) {
  const name = user.name || user.email

  return (
    <>
      <span aria-hidden="true" className="flex size-8 items-center justify-center rounded-full bg-tint text-xs font-semibold">
        {initials(name)}
      </span>
      <span className="max-w-40 truncate max-sm:sr-only">{name}</span>
    </>
  )
}

/** The user menu's button, which stands in for the menu until its script is here. */
export function UserButton(props: Omit<UserMenuProps, 'defaultOpen' | 'triggerRef'>) {
  const [wanted, setWanted] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const focused = useRef(false)
  const arrive = useCallback(() => {
    focused.current ||= button.current !== null && document.activeElement === button.current
  }, [])
  const [Menu, fetch] = useOnDemand(load, arrive)
  const takeFocus = useCallback((trigger: HTMLButtonElement | null) => {
    if (focused.current) {
      focused.current = false
      trigger?.focus()
    }
  }, [])
  const open = () => {
    setWanted(true)
    void fetch().then((arrived) => arrived || setWanted(false))
  }

  if (Menu) {
    return <Menu {...props} defaultOpen={wanted} triggerRef={takeFocus} />
  }

  return (
    <button
      ref={button}
      type="button"
      className={userButtonClass}
      aria-haspopup="menu"
      aria-expanded="false"
      onPointerEnter={() => void fetch()}
      onFocus={() => void fetch()}
      // A menu opens as the button goes down, and it may be replaced before the click.
      onPointerDown={(event) => event.button === 0 && open()}
      onClick={open}
    >
      <UserFace user={props.user} />
    </button>
  )
}

function initials(name: string): string {
  return name
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => Array.from(word)[0]?.toUpperCase() ?? '')
    .join('')
}
