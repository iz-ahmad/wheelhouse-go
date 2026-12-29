import { Dialog } from '@base-ui/react/dialog'
import { XIcon } from 'lucide-react'
import { useRef } from 'react'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { backdropClass, popupClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'
import { apple, type Shortcut } from './shortcuts'

const rows = [
  { id: '?', keys: ['?'], does: 'shortcutList', single: true },
  { id: '/', keys: ['/'], does: 'shortcutSearch', single: true },
  { id: 'n', keys: ['N'], does: 'shortcutNew', single: true },
  { id: 'e', keys: ['E'], does: 'shortcutEdit', single: true },
  { id: 'palette', keys: [apple ? '⌘K' : 'Ctrl K'], does: 'shortcutPalette', single: false },
  { id: 'save', keys: [apple ? '⌘S' : 'Ctrl S'], does: 'shortcutSave', single: false },
] as const

export interface ShortcutsProps {
  open: boolean
  onClose: () => void
  on: boolean
  onSwitch: (on: boolean) => void
  /** What answers on the page under the list. */
  here: ReadonlySet<Shortcut>
  notSaved: boolean
}

/** Every shortcut, which of them work here, and the switch for the single keys. */
export default function ShortcutList({ open, onClose, on, onSwitch, here, notSaved }: ShortcutsProps) {
  const close = useRef<HTMLButtonElement>(null)
  const arrived = useArrived()

  return (
    <Dialog.Root open={arrived && open} onOpenChange={(next) => !next && onClose()}>
      <Dialog.Portal>
        <Dialog.Backdrop className={backdropClass} />
        <Dialog.Popup initialFocus={close} className={popupClass}>
          <div className="flex items-center gap-2">
            <Dialog.Title className="grow text-base font-semibold">{m('keyboardShortcuts')}</Dialog.Title>
            <Dialog.Close ref={close} aria-label={m('close')} className={`${buttonClass('quiet')} px-2`}>
              <XIcon aria-hidden="true" className="size-4" />
            </Dialog.Close>
          </div>
          <ul className="flex flex-col divide-y divide-line">
            {rows.map(({ id, keys, does, single }) => {
              const off = single && !on
              // The list and the palette answer everywhere.
              const away = id !== '?' && id !== 'palette' && !here.has(id)

              return (
                <li key={id} className="flex items-center gap-3 py-2">
                  <span className="flex w-16 shrink-0 gap-1">
                    {keys.map((key) => (
                      <kbd key={key} className="rounded border border-line px-1.5 font-sans text-xs">
                        {key}
                      </kbd>
                    ))}
                  </span>
                  <span className={`grow ${off || away ? 'text-muted' : ''}`}>{m(does)}</span>
                  {(off || away) && <span className="text-xs text-muted">{m(off ? 'shortcutOff' : 'notHere')}</span>}
                </li>
              )
            })}
          </ul>
          <label className="flex min-h-10 cursor-pointer items-center gap-3 border-t border-line pt-3">
            {/* oxlint-disable-next-line jsx-a11y/role-has-required-aria-props -- a checkbox says by itself whether it is on */}
            <input type="checkbox" role="switch" className="switch" checked={on} onChange={(event) => onSwitch(event.target.checked)} />
            <span>{m('singleKeys')}</span>
          </label>
          {notSaved && <output className="block text-danger">{m('notSaved')}</output>}
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
