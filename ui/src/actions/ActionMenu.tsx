import { Menu } from '@base-ui/react/menu'
import { type ComponentProps, type ReactNode, type Ref, useCallback, useEffect, useRef, useState } from 'react'
import { useArrived } from '../ui/motion'

export interface MenuEntry {
  label: string
  icon?: ReactNode
  danger?: boolean
  /** None shows the entry as something that can't be chosen. from is the menu's button. */
  pick?: (from: HTMLElement | null) => void
}

export interface ActionMenuProps {
  entries: MenuEntry[]
  from: () => HTMLElement | null
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
  /** True as it opens or is pointed at, false as it closes. */
  onOpenChange: ((open: boolean) => void) | undefined
}

export default function ActionMenu({ entries, from, trigger, face, triggerRef, defaultOpen, onOpenChange }: ActionMenuProps) {
  const [open, setOpen] = useState(false)
  const arrived = useArrived()
  const button = useRef<HTMLButtonElement | null>(null)
  const take = useCallback(
    (element: HTMLButtonElement | null) => {
      button.current = element

      return typeof triggerRef === 'function' ? triggerRef(element) : undefined
    },
    [triggerRef],
  )
  // Asked for before this was here: pressed now, so that the first item has the focus.
  useEffect(() => {
    if (arrived && defaultOpen) button.current?.click()
  }, [arrived, defaultOpen])

  return (
    <Menu.Root
      open={open}
      onOpenChange={(next) => {
        onOpenChange?.(next)
        setOpen(next)
      }}
    >
      <Menu.Trigger {...trigger} ref={take} onPointerEnter={() => onOpenChange?.(true)}>
        {face}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={4} className="z-20">
          <Menu.Popup className="menu pop max-h-(--available-height) w-60 max-w-[calc(100vw-1rem)] overflow-y-auto p-1 text-start font-normal whitespace-normal">
            {entries.map((entry, index) => (
              // By place, so that the focused row stays the focused row when what it says arrives.
              <Menu.Item
                key={index}
                disabled={!entry.pick}
                className={`menu-item data-disabled:cursor-default data-disabled:text-muted ${entry.danger ? 'text-danger' : ''}`}
                onClick={() => entry.pick?.(from())}
              >
                {entry.icon}
                <span className="wrap-anywhere">{entry.label}</span>
              </Menu.Item>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  )
}
