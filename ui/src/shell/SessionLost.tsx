import { useEffect, useId, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { release } from './unsaved'

interface Props {
  /** Answers with who is signed in. */
  whoami: () => Promise<string>
  user: string
  /** The panel's own page, which holds the session's token. */
  page: string
  onResume: () => void
}

/** Covers a form with unsaved changes until the same user is signed in again. */
export function SessionLost({ whoami, user, page, onResume }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const title = useId()
  const [said, setSaid] = useState('')
  // A native modal dialog sits above every popup, and makes the rest inert.
  const show = () => {
    if (!dialog.current?.open) dialog.current?.showModal()
  }
  useEffect(show, [])

  const resume = async () => {
    setSaid('')
    try {
      if ((await whoami()) !== user) {
        // Someone else's session must not see what was typed.
        release()
        window.location.reload()

        return
      }
      await renewToken(page)
      onResume()
    } catch (error) {
      const signedOut = error instanceof ApiError && error.status === 401
      setSaid(signedOut ? m('stillSignedOut') : error instanceof Error ? error.message : String(error))
    }
  }

  return (
    <dialog
      ref={dialog}
      aria-labelledby={title}
      onCancel={(event) => event.preventDefault()}
      // A second Escape closes a dialog whatever it says.
      onClose={show}
      className="m-0 h-dvh max-h-none w-screen max-w-none bg-page text-ink"
    >
      <div className="mx-auto flex max-w-sm flex-col items-center gap-3 p-6 text-center">
        <h2 id={title} className="text-lg font-semibold">
          {m('sessionLost')}
        </h2>
        <p>{m('sessionLostHint')}</p>
        <output className="text-danger">{said}</output>
        <button type="button" className={buttonClass('primary')} onClick={() => void resume()}>
          {m('continue')}
        </button>
      </div>
    </dialog>
  )
}

// Signing in changes the token, and this page still holds the old one.
async function renewToken(page: string) {
  const html = await (await fetch(page, { credentials: 'same-origin' })).text()
  const fresh = new DOMParser().parseFromString(html, 'text/html').querySelector<HTMLMetaElement>('meta[name="csrf-token"]')
  const held = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')
  if (fresh && held) {
    held.content = fresh.content
  }
}
