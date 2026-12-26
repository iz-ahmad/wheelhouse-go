import { Dialog } from '@base-ui/react/dialog'
import { XIcon } from 'lucide-react'
import type { RefObject } from 'react'
import type { PanelConfig } from '../config'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { useArrived } from '../ui/motion'
import { Brand, Menu } from './Sidebar'

interface Props {
  open: boolean
  onClose: () => void
  /** Called as the drawer closes, for whether its button takes the focus back. */
  returnFocus: () => boolean
  button: RefObject<HTMLButtonElement | null>
  config: PanelConfig
  menu: Parameters<typeof Menu>[0]
}

export default function Drawer({ open, onClose, returnFocus, button, config, menu }: Props) {
  const arrived = useArrived()

  return (
    <Dialog.Root open={arrived && open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fade fixed inset-0 z-10 bg-black/50" />
        <Dialog.Popup
          finalFocus={() => (returnFocus() ? button.current : false)}
          className="slide-in fixed inset-y-0 start-0 z-10 flex w-72 max-w-[85vw] flex-col gap-4 overflow-y-auto bg-page p-3 shadow-pop"
        >
          <Dialog.Title className="sr-only">{m('menu')}</Dialog.Title>
          <div className="flex items-center justify-between gap-2">
            <Brand config={config} onNavigate={menu.onNavigate} />
            <Dialog.Close className={buttonClass('quiet')} aria-label={m('closeMenu')}>
              <XIcon aria-hidden="true" className="size-4" />
            </Dialog.Close>
          </div>
          <Menu {...menu} />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
