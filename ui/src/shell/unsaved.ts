// Whether a form holds changes that leaving would lose. This module is loaded
// before the router renders, so its Back listener runs before the router's.
import { useEffect } from 'react'
import type { AroundNavHandler } from 'wouter'
import { samePath } from './path'

let unsaved = false
let address = ''
let ask: ((leave: () => void, kept: boolean) => void) | undefined
// Stores the form's draft, and answers whether there now is one.
let keep: (() => boolean) | undefined

export const isUnsaved = () => unsaved

/** Lets the reader go: what the form held is saved, deleted or given up. */
export const release = () => {
  unsaved = false
}

export function useUnsaved(dirty: boolean, draft?: () => boolean): void {
  useEffect(() => {
    if (!dirty) {
      return
    }
    unsaved = true
    address = window.location.href
    keep = draft

    return () => {
      release()
      keep = undefined
    }
  }, [dirty, draft])
}

const asks = (leave: () => void) => ask?.(leave, keep?.() ?? false)

/** Runs leave, asking first when that would lose what a form holds. */
export function leaving(leave: () => void): void {
  if (!unsaved || !ask) {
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
  if (unsaved) {
    event.preventDefault()
  }
})

window.addEventListener(
  'popstate',
  (event) => {
    if (!unsaved || !ask) {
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
