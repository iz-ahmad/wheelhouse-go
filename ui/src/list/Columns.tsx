import { Columns3Icon } from 'lucide-react'
import { type ComponentProps, useState } from 'react'
import { m } from '../messages'
import { useKeptFocus, useOnDemand } from '../shell/onDemand'
import { buttonClass } from '../ui/Button'
import type { ColumnPanelProps } from './ColumnPanel'

const load = () => import('./ColumnPanel')

type Props = Omit<ColumnPanelProps, 'trigger' | 'face' | 'triggerRef' | 'defaultOpen'>

/** The Columns button, which stands in for the panel until its script is here. */
export function Columns(panel: Props) {
  const [wanted, setWanted] = useState(false)
  const [Panel, fetch, ask] = useOnDemand(load)
  const keep = useKeptFocus()
  const trigger: ComponentProps<'button'> = { type: 'button', className: `${buttonClass()} shrink-0` }
  const face = (
    <>
      <Columns3Icon aria-hidden="true" className="size-4" />
      <span className="max-sm:sr-only">{m('columns')}</span>
    </>
  )

  if (Panel) {
    return <Panel {...panel} trigger={trigger} face={face} triggerRef={keep} defaultOpen={wanted} />
  }
  const open = () => {
    setWanted(true)
    void ask().then((arrived) => arrived || setWanted(false))
  }

  return (
    <button
      {...trigger}
      ref={keep}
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
