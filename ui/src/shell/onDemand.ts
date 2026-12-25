import { type ComponentType, useCallback, useEffect, useState } from 'react'

/**
 * A part of the shell whose script is fetched ahead when there is time, and
 * again on request if that failed. fetch answers whether the part arrived.
 */
export function useOnDemand<Props>(load: () => Promise<{ default: ComponentType<Props> }>, onArrive?: () => void) {
  const [Part, setPart] = useState<ComponentType<Props>>()
  const fetch = useCallback(
    () =>
      load().then(
        (module) => {
          onArrive?.()
          setPart(() => module.default)

          return true
        },
        () => false,
      ),
    [load, onArrive],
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

  return [Part, fetch] as const
}
