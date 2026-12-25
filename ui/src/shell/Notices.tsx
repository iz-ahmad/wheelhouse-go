import { CircleCheckIcon, InfoIcon, XIcon } from 'lucide-react'
import { createContext, type ReactNode, useCallback, useContext, useEffect, useEffectEvent, useState } from 'react'
import { useLocation } from 'wouter'
import { m } from '../messages'
import { samePath } from './path'

interface Notice {
  text: string
  at: string
  /** It asks the reader to do something, so it waits to be closed. */
  asks: boolean
}

type Say = (text: string | undefined, options?: { asks: boolean }) => void

const Said = createContext<{ notice: Notice | undefined; lasts: number; close: () => void }>({ notice: undefined, lasts: 0, close: () => {} })
const Saying = createContext<Say>(() => {})

/** Says what just happened, until the time set for it is up, or it is closed, replaced or the page changes. */
export const useNotice = () => useContext(Saying)

/** Lasts is in milliseconds, and 0 keeps a notice until it is closed. */
export function Notices({ lasts, children }: { lasts: number; children: ReactNode }) {
  // Renders again when the page changes.
  useLocation()
  const [notice, setNotice] = useState<Notice>()
  // Called after moving to the page the notice belongs to.
  const say = useCallback<Say>(
    (text, options) => setNotice(text === undefined ? undefined : { text, at: window.location.pathname, asks: options?.asks ?? false }),
    [],
  )

  if (notice && !samePath(notice.at, window.location.pathname)) {
    setNotice(undefined)
  }

  return (
    <Saying value={say}>
      <Said value={{ notice, lasts, close: () => setNotice(undefined) }}>{children}</Said>
    </Saying>
  )
}

// In the page's flow, so that it covers nothing until the reader scrolls.
export function NoticeArea() {
  const { notice, lasts, close } = useContext(Said)

  return (
    // Always there, so that what appears in it is read out.
    <output className="pointer-events-none sticky top-2 z-10 flex justify-end">
      {notice && <Toast notice={notice} lasts={lasts} close={close} />}
    </output>
  )
}

function Toast({ notice, lasts, close }: { notice: Notice; lasts: number; close: () => void }) {
  const [pointed, setPointed] = useState(false)
  const [focused, setFocused] = useState(false)
  const leave = useEffectEvent(close)
  // The time runs only while nobody is reading or using it.
  const stays = notice.asks || lasts === 0 || pointed || focused
  const Drawn = notice.asks ? InfoIcon : CircleCheckIcon

  useEffect(() => {
    // Each new notice has the whole time.
    if (stays || !notice) {
      return
    }
    const timer = setTimeout(leave, lasts)

    return () => clearTimeout(timer)
  }, [notice, lasts, stays])

  return (
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions -- these only hold the time back
    <div
      data-notice
      onPointerEnter={() => setPointed(true)}
      onPointerLeave={() => setPointed(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => setFocused(event.currentTarget.contains(event.relatedTarget))}
      className="card appear pointer-events-auto mb-3 flex max-w-sm items-center gap-2 py-1.5 ps-3 pe-1.5 shadow-pop"
    >
      <Drawn aria-hidden="true" className={`size-4 shrink-0 ${notice.asks ? 'text-mark' : 'text-positive'}`} />
      <p className="min-w-0 grow wrap-anywhere">{notice.text}</p>
      <button
        type="button"
        aria-label={m('close')}
        onClick={close}
        className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-sunken"
      >
        <XIcon aria-hidden="true" className="size-4" />
      </button>
    </div>
  )
}
