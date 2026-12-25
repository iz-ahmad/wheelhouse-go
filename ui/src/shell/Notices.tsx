import { CircleCheckIcon, XIcon } from 'lucide-react'
import { createContext, type ReactNode, useCallback, useContext, useState } from 'react'
import { useLocation } from 'wouter'
import { m } from '../messages'
import { samePath } from './path'

const Say = createContext<(text: string | undefined) => void>(() => {})
const Said = createContext<{ text: string | undefined; close: () => void }>({ text: undefined, close: () => {} })

/** Says what just happened, until it is closed, replaced or the page changes. Nothing takes it away. */
export const useNotice = () => useContext(Say)

export function Notices({ children }: { children: ReactNode }) {
  // Renders again when the page changes.
  useLocation()
  const [notice, setNotice] = useState<{ text: string; at: string }>()
  // Called after moving to the page the notice belongs to.
  const say = useCallback((text: string | undefined) => setNotice(text === undefined ? undefined : { text, at: window.location.pathname }), [])

  if (notice && !samePath(notice.at, window.location.pathname)) {
    setNotice(undefined)
  }

  return (
    <Say value={say}>
      <Said value={{ text: notice?.text, close: () => setNotice(undefined) }}>{children}</Said>
    </Say>
  )
}

// In the page's flow, so that it covers nothing until the reader scrolls.
export function NoticeArea() {
  const { text, close } = useContext(Said)

  return (
    // Always there, so that what appears in it is read out.
    <output className="pointer-events-none sticky top-2 z-10 flex justify-end">
      {text !== undefined && (
        <div data-notice className="card appear pointer-events-auto mb-3 flex max-w-sm items-center gap-2 py-1.5 ps-3 pe-1.5 shadow-pop">
          <CircleCheckIcon aria-hidden="true" className="size-4 shrink-0 text-positive" />
          <p className="min-w-0 grow wrap-anywhere">{text}</p>
          <button
            type="button"
            aria-label={m('close')}
            onClick={close}
            className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-sunken"
          >
            <XIcon aria-hidden="true" className="size-4" />
          </button>
        </div>
      )}
    </output>
  )
}
