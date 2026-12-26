import { SlidersHorizontalIcon } from 'lucide-react'
import { type ComponentProps, type Ref, useCallback, useImperativeHandle, useRef, useState } from 'react'
import { m } from '../messages'
import { useOnDemand } from '../shell/onDemand'
import { buttonClass } from '../ui/Button'
import type { FilterPanelProps } from './FilterPanel'

const load = () => import('./FilterPanel')

type Props = Omit<FilterPanelProps, 'trigger' | 'face' | 'triggerRef' | 'defaultOpen'> & {
  ref: Ref<HTMLButtonElement | null>
}

/** The Filters button, which stands in for the panel until its script is here. */
export function Filters({ ref, ...panel }: Props) {
  const [wanted, setWanted] = useState(false)
  const button = useRef<HTMLButtonElement | null>(null)
  const focused = useRef(false)
  const arrive = useCallback(() => {
    focused.current ||= button.current !== null && document.activeElement === button.current
  }, [])
  const [Panel, fetch] = useOnDemand(load, arrive)
  const take = useCallback((trigger: HTMLButtonElement | null) => {
    button.current = trigger
    if (trigger && focused.current) {
      focused.current = false
      trigger.focus()
    }
  }, [])
  useImperativeHandle(ref, () => ({
    // Whichever button is on the page now.
    focus: () => button.current?.focus(),
  }) as HTMLButtonElement)

  const count = panel.filters.filter((filter) => Object.hasOwn(panel.values, filter.name)).length
  const trigger: ComponentProps<'button'> = { type: 'button', className: `${buttonClass()} shrink-0` }
  const face = (
    <>
      <SlidersHorizontalIcon aria-hidden="true" className="size-4" />
      {m('filters')}
      {count > 0 && (
        <>
          <span aria-hidden="true" className="badge tone-info tabular-nums">
            {count}
          </span>
          <span className="sr-only">{m('filtersUsed', { count })}</span>
        </>
      )}
    </>
  )

  if (Panel) {
    return <Panel {...panel} trigger={trigger} face={face} triggerRef={take} defaultOpen={wanted} />
  }
  const open = () => {
    setWanted(true)
    void fetch().then((arrived) => arrived || setWanted(false))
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
