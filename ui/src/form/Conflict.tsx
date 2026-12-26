import { AlertDialog } from '@base-ui/react/alert-dialog'
import { type ReactNode, useRef } from 'react'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { backdropClass, popupClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'

export interface ConflictProps {
  open: boolean
  rows: { name: string; label: string; mine: ReactNode; theirs: ReactNode }[]
  onMine: () => void
  onTheirs: () => void
  onCancel: () => void
}

/** Asks which values stay where two people changed the same field. */
export default function Conflict({ open, rows, onMine, onTheirs, onCancel }: ConflictProps) {
  // Enter, pressed again after Save, must not choose.
  const way = useRef<HTMLButtonElement>(null)
  const arrived = useArrived()

  return (
    <AlertDialog.Root open={arrived && open} onOpenChange={(next) => !next && onCancel()}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup initialFocus={way} className={popupClass}>
          <AlertDialog.Title className="text-base font-semibold">{m('conflictTitle')}</AlertDialog.Title>
          <AlertDialog.Description className="text-muted">{m('conflictHint')}</AlertDialog.Description>
          {rows.map((row) => (
            <section key={row.name} className="rounded-lg border border-line p-3">
              <h3 className="font-semibold wrap-anywhere">{row.label}</h3>
              <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 wrap-anywhere">
                <dt className="text-muted">{m('yours')}</dt>
                <dd className="whitespace-pre-line">{row.mine}</dd>
                <dt className="text-muted">{m('theirs')}</dt>
                <dd className="whitespace-pre-line">{row.theirs}</dd>
              </dl>
            </section>
          ))}
          <div className="mt-2 flex flex-wrap justify-end gap-2">
            <AlertDialog.Close ref={way} className={buttonClass('quiet')}>
              {m('cancel')}
            </AlertDialog.Close>
            <button type="button" className={buttonClass()} onClick={onTheirs}>
              {m('useTheirs')}
            </button>
            <button type="button" className={buttonClass('primary')} onClick={onMine}>
              {m('keepMine')}
            </button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
