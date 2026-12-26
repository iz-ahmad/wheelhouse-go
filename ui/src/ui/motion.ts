import { useEffect, useState } from 'react'

/** False on the first render, so that a popup which arrives open still moves in. */
export function useArrived() {
  const [arrived, setArrived] = useState(false)
  useEffect(() => {
    const frame = requestAnimationFrame(() => setArrived(true))

    return () => cancelAnimationFrame(frame)
  }, [])

  return arrived
}

/** The last value there was, for a popup to go on showing as it leaves. */
export function useLast<T>(value: T | undefined) {
  const [last, setLast] = useState(value)
  if (value !== undefined && value !== last) {
    setLast(value)
  }

  return last
}

/** Resolves when what is moving the element has finished, at once if nothing is. */
export function moved(element: Element) {
  return Promise.allSettled(element.getAnimations().map((one) => one.finished))
}
