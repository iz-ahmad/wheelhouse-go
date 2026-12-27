// Whether a form holds changes that leaving would lose. This module is loaded
// before the router renders, so its Back listener runs before the router's.
import { useEffect } from 'react'
import type { AroundNavHandler } from 'wouter'
import { samePath } from './path'

// One for each part that holds changes: a form, and a dialog over it.
const holders = new Set<{ keep: (() => boolean) | undefined }>()
let address = ''
let ask: ((leave: () => void, kept: boolean) => void) | undefined

export const isUnsaved = () => holders.size > 0

/** Lets the reader go: what was held is saved, deleted or given up. */
export const release = () => holders.clear()

/** draft stores what is held, and answers whether there now is a draft. */
export function useUnsaved(dirty: boolean, draft?: () => boolean): void {
  useEffect(() => {
    if (!dirty) {
      return
    }
    const mine = { keep: draft }
    holders.add(mine)
    address = window.location.href

    return () => {
      holders.delete(mine)
    }
  }, [dirty, draft])
}

const keep = () => [...holders].map((one) => one.keep?.() ?? false).includes(true)
const asks = (leave: () => void) => ask?.(leave, keep())

/** Runs leave, asking first when that would lose what a form holds. */
export function leaving(leave: () => void): void {
  if (!isUnsaved() || !ask) {
    leave()

    return
  }
  asks(() => {
    release()
    leave()
  })
}

/** Sets who asks the reader whether to leave. */
export function onLeaving(asking: typeof ask) {
  ask = asking
}

export const guardNavigation: AroundNavHandler = (navigate, to, options) => {
  const go = () => navigate(to, options)
  if (samePath(to, window.location.pathname)) {
    go()

    return
  }
  leaving(go)
}

window.addEventListener('beforeunload', (event) => {
  if (isUnsaved()) {
    event.preventDefault()
  }
})

window.addEventListener(
  'popstate',
  (event) => {
    if (!isUnsaved() || !ask) {
      return
    }
    // Back has happened by now: the form's address goes back before asking.
    event.stopImmediatePropagation()
    window.history.pushState(null, '', address)
    asks(() => {
      release()
      window.history.back()
    })
  },
  true,
)
