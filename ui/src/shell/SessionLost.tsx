import { useEffect, useEffectEvent, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ApiError } from '../api/client'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { moved } from '../ui/motion'
import { release } from './unsaved'

interface Props {
  /** Answers with who is signed in. */
  whoami: () => Promise<string>
  user: string
  /** The panel's own page, which holds the session's token. */
  page: string
  /** The sign-in page, or '' when the panel doesn't know one. */
  signIn: string
  onResume: () => void
}

/** Covers a form with unsaved changes until the same user is signed in again. */
export function SessionLost({ whoami, user, page, signIn, onResume }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const title = useId()
  const [said, setSaid] = useState('')
  // A native modal dialog sits above every popup, and makes the rest inert.
  const show = () => {
    if (!dialog.current?.open) dialog.current?.showModal()
  }
  useEffect(show, [])

  // One check at a time: coming back to the window and Continue share it.
  const running = useRef<Promise<void>>(undefined)
  const check = () => {
    running.current ??= (async () => {
      if ((await whoami()) !== user) {
        // Someone else's session must not see what was typed.
        release()
        window.location.reload()

        return
      }
      await renewToken(page)
      // It fades while it is still on the page.
      if (dialog.current) {
        dialog.current.dataset.leaving = ''
        await moved(dialog.current)
      }
      onResume()
    })().finally(() => {
      running.current = undefined
    })

    return running.current
  }

  const resume = async () => {
    setSaid('')
    try {
      await check()
    } catch (error) {
      const signedOut = error instanceof ApiError && error.status === 401
      setSaid(signedOut ? m('stillSignedOut') : error instanceof Error ? error.message : String(error))
    }
  }

  const look = useEffectEvent(() => {
    // Nobody asked, so a failure says nothing: Continue is there to hear why.
    if (document.visibilityState === 'visible') void check().catch(() => {})
  })
  useEffect(() => {
    window.addEventListener('focus', look)
    document.addEventListener('visibilitychange', look)

    return () => {
      window.removeEventListener('focus', look)
      document.removeEventListener('visibilitychange', look)
    }
  }, [])

  // In the body: an open popup hides the panel's root from screen readers.
  return createPortal(
    <dialog
      ref={dialog}
      aria-labelledby={title}
      onCancel={(event) => event.preventDefault()}
      // A popup underneath would take Escape, and lose what it holds.
      onKeyDown={(event) => event.key === 'Escape' && event.stopPropagation()}
      // A second Escape closes a dialog whatever it says.
      onClose={show}
      className="appear m-0 h-dvh max-h-none w-screen max-w-none bg-tint p-4 text-ink"
    >
      <div className="card mx-auto mt-[12vh] flex max-w-100 flex-col items-center gap-3 p-6 text-center sm:p-8">
        <h2 id={title} className="text-xl font-semibold tracking-tight">
          {m('sessionLost')}
        </h2>
        <p>{m('sessionLostHint')}</p>
        <output className="text-danger">{said}</output>
        {signIn !== '' && (
          <a href={signIn} target="_blank" rel="noopener" className={buttonClass('primary')}>
            {m('signIn')}
          </a>
        )}
        <button type="button" className={buttonClass(signIn === '' ? 'primary' : 'secondary')} onClick={() => void resume()}>
          {m('continue')}
        </button>
      </div>
    </dialog>,
    document.body,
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
