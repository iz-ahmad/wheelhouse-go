import { createContext, type RefObject, useContext, useEffect, useRef, useCallback } from 'react'
import { useLocation } from 'wouter'
import { draftKey } from '../form/draft'

/** What the breadcrumb ends with. With an address, it leads there from the form. */
export interface Crumb {
  text: string
  href?: string | undefined
}

export interface PageContext {
  brand: string
  /** Where the reader landed, and whether they have moved since. */
  visitRef: RefObject<{ landing: string; moved: boolean }>
  /** The panel's path and the user's ID, which keep drafts apart. */
  owner: { path: string; user: string }
  /** What the breadcrumb ends with, below a resource. */
  setCrumb: (crumb: Crumb | undefined) => void
}

export const Page = createContext<PageContext>({
  brand: '',
  visitRef: { current: { landing: '/', moved: false } },
  owner: { path: '', user: '' },
  setCrumb: () => {},
})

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

export function useCrumb(text: string | undefined, href?: string) {
  const { setCrumb } = useContext(Page)

  useEffect(() => {
    setCrumb(text === undefined ? undefined : { text, href })

    return () => setCrumb(undefined)
  }, [text, href, setCrumb])
}

/** Where a form's draft is kept, or undefined for a resource that keeps none. */
export function useDraftKey(drafts: boolean | undefined, resource: string, key: string | null): string | undefined {
  const { owner } = useContext(Page)

  return drafts ? draftKey(owner.path, owner.user, resource, key) : undefined
}

/** Answers whether the page that asks is still on screen. */
export function useStillHere(): () => boolean {
  const here = useRef(true)
  useEffect(() => {
    here.current = true

    return () => {
      here.current = false
    }
  }, [])

  return useCallback(() => here.current, [])
}
