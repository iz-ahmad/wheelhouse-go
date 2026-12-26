import { useEffect, useRef } from 'react'
import { moved } from './motion'

const wait = 200
const grace = 100
const gap = 6
const edge = 8

/**
 * Shows the data-tip of what is pointed at or focused, above it or, with
 * data-tip-side="end", beside its end. Screen readers get the text from the
 * element itself.
 */
export function Tips() {
  const bubble = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const tip = bubble.current
    if (!tip) return
    const listening = new AbortController()
    let shown: Element | undefined
    let timer = 0

    const later = (run: () => void, after: number) => {
      clearTimeout(timer)
      timer = window.setTimeout(run, after)
    }
    const hide = () => {
      clearTimeout(timer)
      shown = undefined
      if (!tip.matches(':popover-open')) return
      // It fades while it is still shown: not every browser can fade it afterwards.
      tip.dataset.leaving = ''
      void moved(tip).then(() => {
        if ('leaving' in tip.dataset && tip.matches(':popover-open')) tip.hidePopover()
      })
    }
    const show = (owner: Element) => {
      clearTimeout(timer)
      if (!owner.isConnected) return
      shown = owner
      delete tip.dataset.leaving
      tip.textContent = owner.getAttribute('data-tip')
      if (!tip.matches(':popover-open')) tip.showPopover()
      place(tip, owner)
    }
    const owner = (event: Event) => (event.target instanceof Element ? event.target.closest('[data-tip]') : null)
    const inside = (target: EventTarget | null) => target instanceof Node && (tip.contains(target) || shown?.contains(target))

    const on = <K extends keyof DocumentEventMap>(type: K, run: (event: DocumentEventMap[K]) => void, capture = false) =>
      document.addEventListener(type, run, { signal: listening.signal, capture })

    on('pointerover', (event) => {
      if (event.pointerType === 'touch') return
      const found = owner(event)
      if (found && found !== shown) later(() => show(found), wait)
      else if (inside(event.target)) clearTimeout(timer)
    })
    on('pointerout', (event) => {
      if (inside(event.relatedTarget)) return
      if (shown) later(hide, grace)
      else clearTimeout(timer)
    })
    on('focusin', (event) => {
      const found = owner(event)
      if (found?.matches(':focus-visible')) show(found)
    })
    on('focusout', hide)
    on('pointerdown', hide)
    on('keydown', (event) => event.key === 'Escape' && hide())
    // Reaching something with the keyboard scrolls to it.
    on('scroll', () => (shown?.isConnected && shown.matches(':focus-visible') ? place(tip, shown) : hide()), true)

    return () => {
      clearTimeout(timer)
      listening.abort()
    }
  }, [])

  return (
    <div
      ref={bubble}
      data-tooltip
      popover="manual"
      aria-hidden="true"
      className="appear data-leaving:pointer-events-none fixed inset-auto m-0 max-w-xs rounded-md bg-ink px-2 py-1 text-xs text-page wrap-anywhere"
    />
  )
}

function place(tip: HTMLElement, owner: Element) {
  // Measured from the corner: where the last one stood could squeeze this one.
  tip.style.left = '0'
  tip.style.top = '0'
  const at = owner.getBoundingClientRect()
  const { width, height } = tip.getBoundingClientRect()
  const room = { x: document.documentElement.clientWidth, y: document.documentElement.clientHeight }
  let x = at.left + (at.width - width) / 2
  let y = at.top - gap - height

  if (owner.getAttribute('data-tip-side') === 'end') {
    const right = at.right + gap
    const left = at.left - gap - width
    const mirrored = getComputedStyle(owner).direction === 'rtl'
    x = mirrored ? (left < edge ? right : left) : right + width > room.x - edge ? left : right
    y = at.top + (at.height - height) / 2
  } else if (y < edge) {
    y = at.bottom + gap
  }

  tip.style.left = `${Math.max(edge, Math.min(x, room.x - width - edge))}px`
  tip.style.top = `${Math.max(edge, Math.min(y, room.y - height - edge))}px`
}
