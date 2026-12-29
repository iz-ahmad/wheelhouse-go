import { createContext, useContext, useEffect, useEffectEvent } from 'react'

export type Key = '?' | '/' | 'n' | 'e'

/** Also the shortcut that saves a form, which holds a key with it. */
export type Shortcut = Key | 'save'

export const apple = /Mac|iPhone|iPad/.test(navigator.platform)

interface Registry {
  /** Whether single keys answer. */
  on: boolean
  /** How many parts of the page answer each shortcut. */
  here: Map<Shortcut, number>
}

export const Shortcuts = createContext<Registry>({ on: true, here: new Map() })

// Inputs that nothing is typed into.
const pressable = '[type="checkbox"], [type="radio"], [type="button"], [type="submit"], [type="reset"]'
const typing = `input:not(${pressable}), textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="combobox"]`
const overlay = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]'

/** Whether a press is meant for something else than a shortcut of one key. */
export function ignored(event: KeyboardEvent, on: boolean): boolean {
  if (!on || event.defaultPrevented || event.ctrlKey || event.altKey || event.metaKey || event.isComposing || event.repeat) {
    return true
  }

  return (event.target instanceof Element && event.target.closest(typing) !== null) || document.querySelector(overlay) !== null
}

/** With Caps Lock on, a letter arrives as a capital and without Shift. */
export function pressed(event: KeyboardEvent, key: Key): boolean {
  return event.key === key || (!event.shiftKey && event.key.toLowerCase() === key)
}

/** Also by where the key is, for layouts that type no Latin letter there. */
export function letter(event: KeyboardEvent, key: 's' | 'k'): boolean {
  return event.key.toLowerCase() === key || (event.key.length === 1 && event.key > '~' && event.code === `Key${key.toUpperCase()}`)
}

// Keeps count of what answers on the page, for the list of shortcuts, and
// listens while it does.
function useKeydown(shortcut: Shortcut, handle: (event: KeyboardEvent) => void, on: boolean): void {
  const { here } = useContext(Shortcuts)
  const handled = useEffectEvent(handle)

  useEffect(() => {
    if (!on) return
    const listen = (event: KeyboardEvent) => handled(event)
    here.set(shortcut, (here.get(shortcut) ?? 0) + 1)
    addEventListener('keydown', listen)

    return () => {
      here.set(shortcut, (here.get(shortcut) ?? 1) - 1)
      removeEventListener('keydown', listen)
    }
  }, [shortcut, on, here])
}

/**
 * Runs while mounted. Answers with what to put in aria-keyshortcuts, which is
 * nothing when the key wouldn't do anything.
 */
export function useShortcut(key: Key, run: () => void, on = true): Key | undefined {
  const { on: enabled } = useContext(Shortcuts)

  useKeydown(
    key,
    (event) => {
      if (!pressed(event, key) || ignored(event, enabled)) return
      event.preventDefault()
      run()
    },
    on,
  )

  return on && enabled ? key : undefined
}

/** Control+S, or Command+S on a Mac. The browser's own dialog never opens. */
export function useSaveKey(save: () => void): void {
  useKeydown(
    'save',
    (event) => {
      const held = apple ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey
      if (!held || event.altKey || event.shiftKey || !letter(event, 's')) return
      event.preventDefault()
      if (!event.repeat && !event.isComposing && !document.querySelector(overlay)) save()
    },
    true,
  )
}
