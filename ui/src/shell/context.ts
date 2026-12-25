import { createContext, type RefObject, useContext, useEffect, useRef } from 'react'
import { useLocation } from 'wouter'

export interface PageContext {
  brand: string
  /** Where the reader landed, and whether they have moved since. */
  visitRef: RefObject<{ landing: string; moved: boolean }>
}

export const Page = createContext<PageContext>({ brand: '', visitRef: { current: { landing: '/', moved: false } } })

/** Titles the document and, after a change of page, moves focus to the heading. */
export function useHeading(title: string | undefined) {
  const { brand, visitRef } = useContext(Page)
  const [location] = useLocation()
  const heading = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    if (title === undefined) {
      return
    }
    document.title = `${title} · ${brand}`
    const visit = visitRef.current
    visit.moved ||= location !== visit.landing
    if (visit.moved) {
      heading.current?.focus()
    }
  }, [title, brand, location, visitRef])

  return heading
}
