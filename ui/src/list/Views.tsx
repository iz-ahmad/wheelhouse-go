import { BookmarkIcon } from 'lucide-react'
import { type ComponentProps, useState } from 'react'
import { m } from '../messages'
import { useKeptFocus, useOnDemand } from '../shell/onDemand'
import { buttonClass } from '../ui/Button'
import type { ViewsMenuProps } from './ViewsMenu'

const load = () => import('./ViewsMenu')

type Props = Omit<ViewsMenuProps, 'trigger' | 'face' | 'triggerRef' | 'defaultOpen'>

/** The Views button, which stands in for the menu until its script is here. */
export function Views(menu: Props) {
  const [wanted, setWanted] = useState(false)
  const [Menu, fetch, ask] = useOnDemand(load)
  const keep = useKeptFocus()
  const selected = menu.selected?.name
  const trigger: ComponentProps<'button'> & { 'data-views': string } = {
    type: 'button',
    'data-views': '',
    'aria-label': selected === undefined ? undefined : m('viewsNamed', { name: selected }),
    className: `${buttonClass()} max-w-56`,
  }
  const face = (
    <>
      <BookmarkIcon aria-hidden="true" className="size-4 shrink-0" />
      <span className="truncate">{selected ?? m('views')}</span>
    </>
  )

  if (Menu) {
    return <Menu {...menu} trigger={trigger} face={face} triggerRef={keep} defaultOpen={wanted} />
  }
  const open = () => {
    setWanted(true)
    void ask().then((arrived) => arrived || setWanted(false))
  }

  return (
    <button
      {...trigger}
      ref={keep}
      aria-haspopup="menu"
      aria-expanded="false"
      onPointerEnter={() => void fetch()}
      onFocus={() => void fetch()}
      onClick={open}
    >
      {face}
    </button>
  )
}
