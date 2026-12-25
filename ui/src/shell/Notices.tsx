import { XIcon } from 'lucide-react'
import { createContext, type ReactNode, useCallback, useContext, useState } from 'react'
import { useLocation } from 'wouter'
import { m } from '../messages'
import { samePath } from './path'

const Notice = createContext<(text: string) => void>(() => {})

/** Says what just happened, until it is closed or the page changes. */
export const useNotice = () => useContext(Notice)

export function Notices({ children }: { children: ReactNode }) {
  // Renders again when the page changes.
  useLocation()
  const [notice, setNotice] = useState<{ text: string; at: string }>()
  // Called after moving to the page the notice belongs to.
  const say = useCallback((text: string) => setNotice({ text, at: window.location.pathname }), [])

  if (notice && !samePath(notice.at, window.location.pathname)) {
    setNotice(undefined)
  }

  return (
    <Notice value={say}>
      {children}
      {/* Always there, so that what appears in it is read out. */}
      <output className="fixed end-3 top-15 z-20 max-w-[min(24rem,calc(100vw-1.5rem))]">
        {notice && (
          <div className="flex items-center gap-2 rounded-md border border-line bg-panel py-1 ps-3 pe-1 shadow-lg">
            <p className="min-w-0 grow wrap-anywhere">{notice.text}</p>
            <button
              type="button"
              aria-label={m('close')}
              onClick={() => setNotice(undefined)}
              className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md hover:bg-sunken"
            >
              <XIcon aria-hidden="true" className="size-4" />
            </button>
          </div>
        )}
      </output>
    </Notice>
  )
}
