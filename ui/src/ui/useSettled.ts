import { useEffect, useState } from 'react'

/** The text once nothing has been typed for a moment. */
export function useSettled(text: string): string {
  const [settled, setSettled] = useState(text)

  useEffect(() => {
    const timer = setTimeout(() => setSettled(text), 200)

    return () => clearTimeout(timer)
  }, [text])

  return settled
}
