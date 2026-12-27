import { type ComponentType, useCallback, useEffect, useRef, useState } from 'react'

/** Sent when a part the reader asked for didn't arrive. */
export const partMissing = 'wheelhouse:part-missing'

let pressed = false
for (const [type, down] of [['pointerdown', true], ['pointerup', false], ['pointercancel', false]] as const) {
  addEventListener(type, () => (pressed = down), true)
}

// Swapping a part for the button that stands in for it during a press would
// lose the press's click.
function released(): Promise<void> {
  return new Promise((done) => {
    if (!pressed) {
      done()

      return
    }
    const end = () => {
      removeEventListener('pointerup', end, true)
      removeEventListener('pointercancel', end, true)
      // The click follows the release in the same turn.
      setTimeout(done)
    }
    addEventListener('pointerup', end, true)
    addEventListener('pointercancel', end, true)
  })
}

/**
 * A part of the shell whose script is fetched ahead when there is time, and
 * again on request if that failed. fetch and ask answer whether the part
 * arrived. ask is for what the reader waits for, and says that it didn't.
 */
export function useOnDemand<Props>(load: () => Promise<{ default: ComponentType<Props> }>) {
  const [Part, setPart] = useState<ComponentType<Props>>()
  const fetch = useCallback(
    () =>
      load().then(
        async (module) => {
          await released()
          setPart(() => module.default)

          return true
        },
        () => false,
      ),
    [load],
  )

  useEffect(() => {
    const ahead = () => void fetch()
    // Safari has no requestIdleCallback.
    if (!('requestIdleCallback' in window)) {
      const timer = setTimeout(ahead, 200)

      return () => clearTimeout(timer)
    }
    const idle = requestIdleCallback(ahead)

    return () => cancelIdleCallback(idle)
  }, [fetch])

  const ask = useCallback(
    () =>
      fetch().then((arrived) => {
        if (!arrived) dispatchEvent(new Event(partMissing))

        return arrived
      }),
    [fetch],
  )

  return [Part, fetch, ask] as const
}

/**
 * Keeps focus on a button that its part replaces. Give the ref to the stand-in
 * and to the button that takes its place.
 */
export function useKeptFocus() {
  const focused = useRef(false)

  return useCallback((button: HTMLButtonElement | null) => {
    if (!button) return
    if (focused.current) {
      focused.current = false
      button.focus()
    }

    // Read as the button leaves: focus can come after the part's script has.
    return () => {
      focused.current = document.activeElement === button
    }
  }, [])
}
