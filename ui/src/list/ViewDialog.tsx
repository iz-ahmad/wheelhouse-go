import { Dialog } from '@base-ui/react/dialog'
import { type RefObject, useId, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { backdropClass, popupClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'

interface Props {
  open: boolean
  title: string
  /** What the input starts with. */
  name: string
  returnTo: RefObject<HTMLButtonElement | null>
  onClose: () => void
  /** Called once it has moved out. */
  onClosed: () => void
  onSave: (name: string) => Promise<void>
}

/** Asks for a view's name, and says on the input what the server refuses. */
export default function ViewDialog({ open, title, name, returnTo, onClose, onClosed, onSave }: Props) {
  const [draft, setDraft] = useState(name)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<Error>()
  const input = useRef<HTMLInputElement>(null)
  const arrived = useArrived()
  const id = useId()
  const wrong = failure instanceof ApiError ? failure.errors.name?.join(' ') : undefined

  const save = () => {
    if (busy) return
    setBusy(true)
    onSave(draft).catch((error: unknown) => {
      setBusy(false)
      setFailure(error as Error)
      input.current?.focus()
    })
  }

  return (
    <Dialog.Root open={arrived && open} onOpenChange={(next) => !next && onClose()} onOpenChangeComplete={(next) => !next && onClosed()}>
      <Dialog.Portal>
        <Dialog.Backdrop className={backdropClass} />
        <Dialog.Popup initialFocus={input} finalFocus={returnTo} className={popupClass}>
          <Dialog.Title className="text-base font-semibold">{title}</Dialog.Title>
          <form
            noValidate
            className="flex flex-col gap-1"
            onSubmit={(event) => {
              event.preventDefault()
              save()
            }}
          >
            <label htmlFor={id} className="font-medium">
              {m('viewName')}
            </label>
            <input
              ref={input}
              id={id}
              value={draft}
              maxLength={60}
              dir="auto"
              autoComplete="off"
              aria-invalid={wrong ? true : undefined}
              aria-describedby={wrong ? `${id}-error` : undefined}
              onChange={(event) => setDraft(event.target.value)}
              className="field"
            />
            {wrong && (
              <p id={`${id}-error`} className="text-[0.8125rem] text-danger wrap-anywhere">
                {wrong}
              </p>
            )}
            {failure && !wrong && (
              <p role="alert" className="text-danger wrap-anywhere">
                {failure.message}
              </p>
            )}
            <div className="mt-3 flex flex-wrap justify-end gap-2">
              <Dialog.Close className={buttonClass()}>{m('cancel')}</Dialog.Close>
              <button type="submit" aria-disabled={busy || undefined} className={buttonClass('primary')}>
                {m('save')}
              </button>
            </div>
          </form>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
