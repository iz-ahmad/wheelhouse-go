import { SlidersHorizontalIcon } from 'lucide-react'
import { type ComponentProps, type Ref, useCallback, useImperativeHandle, useRef, useState } from 'react'
import { m } from '../messages'
import { useKeptFocus, useOnDemand } from '../shell/onDemand'
import { buttonClass } from '../ui/Button'
import type { FilterPanelProps } from './FilterPanel'

const load = () => import('./FilterPanel')

type Props = Omit<FilterPanelProps, 'trigger' | 'face' | 'triggerRef' | 'defaultOpen'> & {
  ref: Ref<HTMLButtonElement | null>
  /** How many the server narrowed the list by, which an old link may not match. */
  used: number
}

/** The Filters button, which stands in for the panel until its script is here. */
export function Filters({ ref, used, ...panel }: Props) {
  const [wanted, setWanted] = useState(false)
  const button = useRef<HTMLButtonElement | null>(null)
  const [Panel, fetch, ask] = useOnDemand(load)
  const keep = useKeptFocus()
  const take = useCallback(
    (trigger: HTMLButtonElement | null) => {
      button.current = trigger

      return keep(trigger)
    },
    [keep],
  )
  useImperativeHandle(ref, () => ({
    // Whichever button is on the page now.
    focus: () => button.current?.focus(),
  }) as HTMLButtonElement)

  const trigger: ComponentProps<'button'> = { type: 'button', className: `${buttonClass()} shrink-0` }
  const face = (
    <>
      <SlidersHorizontalIcon aria-hidden="true" className="size-4" />
      {m('filters')}
      {used > 0 && (
        <>
          <span aria-hidden="true" className="badge tone-info tabular-nums">
            {used}
          </span>
          <span className="sr-only">{m('filtersUsed', { count: used })}</span>
        </>
      )}
    </>
  )

  if (Panel) {
    return <Panel {...panel} trigger={trigger} face={face} triggerRef={take} defaultOpen={wanted} />
  }
  const open = () => {
    setWanted(true)
    void ask().then((arrived) => arrived || setWanted(false))
  }

  return (
    <button
      {...trigger}
      ref={take}
      aria-haspopup="dialog"
      aria-expanded="false"
      onPointerEnter={() => void fetch()}
      onFocus={() => void fetch()}
      onClick={open}
    >
      {face}
    </button>
  )
}
