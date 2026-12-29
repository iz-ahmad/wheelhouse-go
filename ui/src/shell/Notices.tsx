import { CircleCheckIcon, InfoIcon, XIcon } from 'lucide-react'
import { createContext, type ReactNode, useCallback, useContext, useEffect, useEffectEvent, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { m } from '../messages'
import { moved, useLast } from '../ui/motion'
import { partMissing } from './onDemand'
import { samePath } from './path'

interface Notice {
  /** Which one it is, so that each new one moves in. */
  id: number
  text: string
  at: string
  /** It asks the reader to do something, so it waits to be closed. */
  asks: boolean
  /** Where to go about it, or with download a file to save, under that name. */
  link?: { href: string; label: string; download?: string }
  /** What can be done about it, such as taking it back. It stays longer, as one with a link does. */
  action?: { label: string; run: () => void }
}

type Say = (text: string | undefined, options?: { asks: boolean; link?: Notice['link']; action?: Notice['action'] }) => void

// Long enough to read the notice and reach its button.
const acting = 8000

const Said = createContext<{ notice: Notice | undefined; lasts: number; close: () => void }>({ notice: undefined, lasts: 0, close: () => {} })
const Saying = createContext<Say>(() => {})

/** Says what just happened, until the time set for it is up, or it is closed, replaced or the page changes. */
export const useNotice = () => useContext(Saying)

/** Lasts is in milliseconds, and 0 keeps a notice until it is closed. */
export function Notices({ lasts, children }: { lasts: number; children: ReactNode }) {
  // Renders again when the page changes.
  useLocation()
  const [notice, setNotice] = useState<Notice>()
  const said = useRef(0)
  // Called after moving to the page the notice belongs to.
  const say = useCallback<Say>((text, options) => {
    said.current += 1
    setNotice(
      text === undefined
        ? undefined
        : { id: said.current, text, at: window.location.pathname, asks: options?.asks ?? false, link: options?.link, action: options?.action },
    )
  }, [])

  useEffect(() => {
    const tell = () => say(m('partMissing'), { asks: true })
    addEventListener(partMissing, tell)

    return () => removeEventListener(partMissing, tell)
  }, [say])

  if (notice && !samePath(notice.at, window.location.pathname)) {
    setNotice(undefined)
  }

  return (
    <Saying value={say}>
      <Said value={{ notice, lasts, close: () => setNotice(undefined) }}>{children}</Said>
    </Saying>
  )
}

// Floats under the top bar, so that the page doesn't move for it.
export function NoticeArea() {
  const { notice, lasts, close } = useContext(Said)
  // The one that was closed stays to be drawn as it leaves.
  const last = useLast(notice)
  const [gone, setGone] = useState<number>()

  return (
    // Always there, so that what appears in it is read out. A dialog hides what
    // has no aria-live from screen readers.
    <output aria-live="polite" className="pointer-events-none fixed inset-x-4 top-16 z-40 flex justify-end">
      {last && last.id !== gone && (
        <Toast key={last.id} notice={last} leaving={!notice} lasts={lasts} close={close} onGone={() => setGone(last.id)} />
      )}
    </output>
  )
}

function Led({ link: { href, label, download } }: { link: NonNullable<Notice['link']> }) {
  const className = 'shrink-0 rounded-sm font-medium underline underline-offset-2'

  // A file is the server's to answer, not the router's.
  return download === undefined ? (
    <Link href={href} className={className}>
      {label}
    </Link>
  ) : (
    <a href={href} download={download} className={className}>
      {label}
    </a>
  )
}

interface ToastProps {
  notice: Notice
  leaving: boolean
  lasts: number
  close: () => void
  onGone: () => void
}

function Toast({ notice, leaving, lasts, close, onGone }: ToastProps) {
  const card = useRef<HTMLDivElement>(null)
  const [pointed, setPointed] = useState(false)
  const [focused, setFocused] = useState(false)
  const leave = useEffectEvent(close)
  const goneNow = useEffectEvent(onGone)
  // The time runs only while nobody is reading or using it.
  const stays = leaving || notice.asks || lasts === 0 || pointed || focused
  const Drawn = notice.asks ? InfoIcon : CircleCheckIcon
  const time = notice.action || notice.link ? Math.max(lasts, acting) : lasts

  useEffect(() => {
    if (stays) {
      return
    }
    const timer = setTimeout(leave, time)

    return () => clearTimeout(timer)
  }, [time, stays])

  useEffect(() => {
    if (!leaving || !card.current) {
      return
    }
    let replaced = false
    void moved(card.current).then(() => replaced || goneNow())

    return () => {
      replaced = true
    }
  }, [leaving])

  return (
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions -- these only hold the time back
    <div
      ref={card}
      data-notice
      data-leaving={leaving ? '' : undefined}
      inert={leaving}
      onPointerEnter={() => setPointed(true)}
      onPointerLeave={() => setPointed(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => setFocused(event.currentTarget.contains(event.relatedTarget))}
      className="card toast pointer-events-auto flex max-w-sm items-center gap-2 py-1.5 ps-3 pe-1.5 shadow-pop"
    >
      <Drawn aria-hidden="true" className={`size-4 shrink-0 ${notice.asks ? 'text-mark' : 'text-positive'}`} />
      <p className="min-w-0 grow wrap-anywhere">{notice.text}</p>
      {notice.link && <Led link={notice.link} />}
      {notice.action && (
        <button
          type="button"
          onClick={() => {
            // The button leaves with its notice.
            document.querySelector<HTMLElement>('#main h1')?.focus()
            close()
            notice.action?.run()
          }}
          className="shrink-0 cursor-pointer rounded-sm font-medium underline underline-offset-2"
        >
          {notice.action.label}
        </button>
      )}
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
