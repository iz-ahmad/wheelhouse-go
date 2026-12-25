import { createContext, type RefObject, useContext, useEffect, useRef } from 'react'
import { useLocation } from 'wouter'

export interface PageContext {
  brand: string
  /** Where the reader landed, and whether they have moved since. */
  visitRef: RefObject<{ landing: string; moved: boolean }>
  /** What the breadcrumb ends with, below a resource. */
  setCrumb: (text: string | undefined) => void
}

export const Page = createContext<PageContext>({ brand: '', visitRef: { current: { landing: '/', moved: false } }, setCrumb: () => {} })

/** Titles the document and, after a change of page, moves focus to the heading. */
export function useHeading(title: string | undefined) {
  const { brand, visitRef } = useContext(Page)
  const [location] = useLocation()
  const heading = useRef<HTMLHeadingElement>(null)
  // Once for each page: a record renamed by a save keeps the focus where it is.
  const focused = useRef<string>(undefined)

  useEffect(() => {
    if (title === undefined) {
      return
    }
    document.title = `${title} · ${brand}`
    const visit = visitRef.current
    visit.moved ||= location !== visit.landing
    if (visit.moved && focused.current !== location && heading.current) {
      focused.current = location
      heading.current.focus()
    }
  }, [title, brand, location, visitRef])

  return heading
}

export function useCrumb(text: string | undefined) {
  const { setCrumb } = useContext(Page)

  useEffect(() => {
    setCrumb(text)

    return () => setCrumb(undefined)
  }, [text, setCrumb])
}
