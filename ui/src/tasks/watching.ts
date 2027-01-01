import { createContext } from 'react'

/** The work queued from this page that hasn't ended. */
export type Watched = { exports: number[]; runs: number[] }

/** Follows a queued export or run, to say how it ended. */
export const Watching = createContext<(of: keyof Watched, id: number) => void>(() => {})
