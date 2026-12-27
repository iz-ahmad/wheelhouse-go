import { type ReactNode, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { ApiError } from '../api/client'
import { type ActionResult, type ApiAction, useRunAction } from '../api/queries'
import type { Values } from '../form/state'
import { useStillHere } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'

const loadDialog = () => import('./ActionDialog')

export type Target = { kind: 'record'; key: string; title: string } | { kind: 'page' }

/** An action whose question is on screen. `open` turns false while it moves out. */
interface Asked {
  action: ApiAction
  target: Target
  open: boolean
  returnTo: () => HTMLElement | null
}

/** The session's end is said by the panel, not by what was being done. */
export const sessionEnded = (error: unknown) => error instanceof ApiError && (error.status === 401 || error.status === 419)

/**
 * Runs a resource's actions: at once, or after a question. reread is for a page
 * whose own data the answer may have changed.
 */
export function useAction(slug: string, reread?: () => Promise<unknown>) {
  const run = useRunAction(slug)
  const notice = useNotice()
  const [, navigate] = useLocation()
  const here = useStillHere()
  const [Dialog, fetch] = useOnDemand(loadDialog)
  const [asked, setAsked] = useState<Asked>()
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const answer = useRef<ActionResult>(undefined)
  const ran = useRef(false)

  const send = (action: ApiAction, target: Target, values: Values) =>
    run.mutateAsync({ action: action.name, key: target.kind === 'record' ? target.key : undefined, values })

  // Goes where the answer points, and says it there.
  const finish = ({ message, to }: ActionResult) => {
    if (to.startsWith('/')) {
      window.location.assign(to)

      return
    }
    if (to !== '' && here()) {
      const [page, key] = to.split('/')
      navigate(key === undefined ? `/${page}` : `/${page}/${encodeURIComponent(key)}`)
    }
    notice(message)
  }

  const atOnce = async (action: ApiAction, target: Target) => {
    running.current = true
    setBusy(true)
    notice(undefined)
    try {
      const result = await send(action, target, {})
      // First, so that what ran it is gone or stays as the record now says.
      if (result.to === '') await reread?.()
      finish(result)
    } catch (error) {
      if (!sessionEnded(error)) notice(error instanceof Error ? error.message : String(error), { asks: true })
      await reread?.()
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  const start = (action: ApiAction, target: Target, returnTo: () => HTMLElement | null) => {
    if (running.current) return
    if (action.confirm === '' && !action.danger && !action.form) {
      void atOnce(action, target)

      return
    }
    notice(undefined)
    setAsked({ action, target, open: true, returnTo })
    void fetch().then((arrived) => arrived || setAsked(undefined))
  }

  // A frame later: WebKit skips the fade when a dialog closes during its Escape.
  const close = () => requestAnimationFrame(() => setAsked((now) => now && { ...now, open: false }))

  const dialog: ReactNode = asked && Dialog && (
    <Dialog
      slug={slug}
      action={asked.action}
      about={asked.target.kind === 'record' ? asked.target.title : ''}
      open={asked.open}
      returnTo={asked.returnTo}
      onSubmit={async (values) => {
        ran.current = true
        answer.current = await send(asked.action, asked.target, values)
        close()
      }}
      onClose={close}
      onClosed={() => {
        const result = answer.current
        answer.current = undefined
        setAsked(undefined)
        if (result) finish(result)
        if (ran.current) {
          ran.current = false
          void reread?.()
        }
      }}
    />
  )

  return { start, dialog, busy }
}
