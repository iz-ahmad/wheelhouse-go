import { Menu } from '@base-ui/react/menu'
import { type ComponentProps, type ReactNode, type Ref, useCallback, useEffect, useRef, useState } from 'react'
import type { ApiAction } from '../api/queries'
import { Icon } from '../ui/Icon'
import { useArrived } from '../ui/motion'

export interface ActionMenuProps {
  actions: ApiAction[]
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
  onPick: (action: ApiAction) => void
}

export default function ActionMenu({ actions, trigger, face, triggerRef, defaultOpen, onPick }: ActionMenuProps) {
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
    <Menu.Root open={open} onOpenChange={setOpen}>
      <Menu.Trigger {...trigger} ref={take}>
        {face}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner align="end" sideOffset={4} className="z-20">
          <Menu.Popup className="menu pop max-h-(--available-height) w-60 max-w-[calc(100vw-1rem)] overflow-y-auto p-1">
            {actions.map((action) => (
              <Menu.Item key={action.name} className={`menu-item ${action.danger ? 'text-danger' : ''}`} onClick={() => onPick(action)}>
                {action.icon !== '' && <Icon name={action.icon} className="size-4 shrink-0" />}
                <span className="wrap-anywhere">{action.label}</span>
              </Menu.Item>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  )
}
