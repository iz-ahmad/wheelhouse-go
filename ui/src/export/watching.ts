import { createContext } from 'react'

/** Follows a queued export, to say when it is ready. */
export const Watching = createContext<(id: number) => void>(() => {})
