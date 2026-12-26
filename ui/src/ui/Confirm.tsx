import { AlertDialog } from '@base-ui/react/alert-dialog'
import { type ReactNode, useRef } from 'react'
import { buttonClass } from './Button'

export const popupClass =
  'fixed inset-x-4 top-20 z-30 mx-auto flex max-h-[calc(100dvh-6rem)] max-w-md flex-col gap-3 overflow-y-auto rounded-md border border-line bg-page p-4 shadow-lg'
export const backdropClass = 'fixed inset-0 z-30 bg-black/40'

export interface ConfirmProps {
  open: boolean
  title: string
  hint: ReactNode
  cancel: string
  confirm: string
  danger?: boolean
  busy?: boolean
  /** Why it couldn't be done. */
  failure?: string | undefined
  onCancel: () => void
  onConfirm: () => void
}

/** A question to answer before going on. Focus starts on the way out. */
export default function Confirm({ open, title, hint, cancel, confirm, danger, busy, failure, onCancel, onConfirm }: ConfirmProps) {
  const way = useRef<HTMLButtonElement>(null)

  return (
    <AlertDialog.Root open={open} onOpenChange={(next) => !next && onCancel()}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup initialFocus={way} className={popupClass}>
          <AlertDialog.Title className="text-base font-semibold wrap-anywhere">{title}</AlertDialog.Title>
          <AlertDialog.Description className="text-muted">{hint}</AlertDialog.Description>
          {failure !== undefined && (
            <p role="alert" className="text-danger wrap-anywhere">
              {failure}
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            <AlertDialog.Close ref={way} className={buttonClass()}>
              {cancel}
            </AlertDialog.Close>
            <button type="button" aria-disabled={busy || undefined} className={buttonClass(danger ? 'danger' : 'primary')} onClick={onConfirm}>
              {confirm}
            </button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
