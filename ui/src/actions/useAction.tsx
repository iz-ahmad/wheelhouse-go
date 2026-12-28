import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { ApiError } from '../api/client'
import { type ActionResult, type ApiAction, useRunAction } from '../api/queries'
import type { Values } from '../form/state'
import { m } from '../messages'
import { useStillHere } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { leaving } from '../shell/unsaved'

const loadDialog = () => import('./ActionDialog')

// Longer than this, an action that asks nothing says it is still at work.
const slow = 500

export type Target = { kind: 'record'; key: string; title: string } | { kind: 'page' }

/** A page whose own record an action may change. */
export interface RecordPage {
  /** Reads it again, and says when it is gone or can't be changed any more. */
  reread: () => Promise<'gone' | 'locked' | undefined>
  /** Whether it holds changes that aren't saved. */
  unsaved: () => boolean
}

/** An action whose question is on screen. `open` turns false while it moves out. */
interface Asked {
  action: ApiAction
  target: Target
  open: boolean
  returnTo: () => HTMLElement | null
}

/** The session's end is said by the panel, not by what was being done. */
export const sessionEnded = (error: unknown) => error instanceof ApiError && (error.status === 401 || error.status === 419)

export const said = (error: unknown) => (error instanceof Error ? error.message : String(error))

/** Runs a resource's actions: at once, or after a question. */
export function useAction(slug: string, page?: RecordPage) {
  const run = useRunAction(slug)
  const notice = useNotice()
  const [, navigate] = useLocation()
  const here = useStillHere()
  const [Dialog, , ask] = useOnDemand(loadDialog)
  const [asked, setAsked] = useState<Asked>()
  // What runs now, so that the same isn't run beside itself.
  const running = useRef(new Set<string>())
  const [busy, setBusy] = useState(false)
  const ran = useRef(false)
  // The page as it is when the answer arrives.
  const latest = useRef(page)
  useEffect(() => {
    latest.current = page
  })

  const id = (action: ApiAction, target: Target) => `${action.name} ${target.kind === 'record' ? target.key : ''}`
  const began = (action: ApiAction, target: Target) => {
    running.current.add(id(action, target))
    setBusy(true)
  }
  const ended = (action: ApiAction, target: Target) => {
    running.current.delete(id(action, target))
    setBusy(running.current.size > 0)
  }

  const send = (action: ApiAction, target: Target, values: Values) =>
    run.mutateAsync({ action: action.name, key: target.kind === 'record' ? target.key : undefined, values })

  // Says what happened, and goes where the answer points.
  const finish = async ({ message, to }: ActionResult) => {
    // Someone who has moved on stays where they are.
    if (!here()) {
      notice(message)

      return
    }
    if (to !== '') {
      const typed = latest.current?.unsaved() ?? false
      // Said now as well: they may choose to stay.
      if (typed) notice(message)
      leaving(() => {
        if (to.startsWith('/')) {
          window.location.assign(to)

          return
        }
        // A record's page, or its form.
        const [list, key, form] = to.split('/')
        navigate(key === undefined ? `/${list}` : `/${list}/${encodeURIComponent(key)}${form === 'edit' ? '/edit' : ''}`)
        notice(message)
      })
      if (typed) await latest.current?.reread()

      return
    }
    const standing = await latest.current?.reread()
    const stuck = standing !== undefined && (latest.current?.unsaved() ?? false)
    if (standing === 'gone' && !stuck && here()) navigate(`/${slug}`)
    notice(stuck ? `${message} ${m('cantSave')}` : message, stuck ? { asks: true } : undefined)
  }

  // Outlasting its page, a failure has to say what failed.
  const fail = (action: ApiAction, error: unknown) => {
    if (!sessionEnded(error)) notice(here() ? said(error) : m('actionFailed', { action: action.label, message: said(error) }), { asks: true })
  }

  const atOnce = async (action: ApiAction, target: Target) => {
    began(action, target)
    notice(undefined)
    const waiting = setTimeout(() => notice(m('working', { action: action.label }), { asks: true }), slow)
    try {
      const result = await send(action, target, {})
      clearTimeout(waiting)
      await finish(result)
    } catch (error) {
      clearTimeout(waiting)
      fail(action, error)
      if (here()) await latest.current?.reread()
    } finally {
      ended(action, target)
    }
  }

  const start = (action: ApiAction, target: Target, returnTo: () => HTMLElement | null) => {
    if (running.current.has(id(action, target))) return
    if (action.confirm === '' && !action.danger && !action.form) {
      void atOnce(action, target)

      return
    }
    notice(undefined)
    setAsked({ action, target, open: true, returnTo })
    void ask().then((arrived) => arrived || setAsked(undefined))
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
        const { action, target } = asked
        ran.current = true
        began(action, target)
        let result: ActionResult
        try {
          result = await send(action, target, values)
        } catch (error) {
          ended(action, target)
          // The dialog shows it, unless it went with its page.
          if (here()) throw error
          fail(action, error)

          return
        }
        ran.current = false

        return () => {
          close()
          void finish(result).finally(() => ended(action, target))
        }
      }}
      onClose={close}
      onClosed={() => {
        setAsked(undefined)
        // After a refusal the page may be out of date.
        if (ran.current) {
          ran.current = false
          void latest.current?.reread()
        }
      }}
    />
  )

  return { start, dialog, busy }
}
