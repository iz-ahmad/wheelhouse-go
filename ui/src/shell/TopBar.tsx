import { ChevronRightIcon, MenuIcon, PanelLeftCloseIcon, PanelLeftOpenIcon } from 'lucide-react'
import type { ReactNode, Ref } from 'react'
import { Link, useLocation } from 'wouter'
import type { NavigationItem } from '../api/queries'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import { samePath, within } from './path'

interface Props {
  items: NavigationItem[]
  collapsed: boolean
  crumb: string | undefined
  onCollapse: (collapsed: boolean) => void
  menu: { open: boolean; button: Ref<HTMLButtonElement>; onOpen: () => void; onIntent: () => void }
  children: ReactNode
}

export function TopBar({ items, collapsed, crumb, onCollapse, menu, children }: Props) {
  const [location] = useLocation()
  const current = items.find((item) => samePath(location, `/${item.slug}`) || within(location, `/${item.slug}`))
  const deeper = current !== undefined && !samePath(location, `/${current.slug}`)
  const Toggle = collapsed ? PanelLeftOpenIcon : PanelLeftCloseIcon

  return (
    <header className="flex min-h-13 items-center gap-2 border-b border-line px-3">
      <button
        ref={menu.button}
        type="button"
        className={`${buttonClass('quiet')} lg:hidden`}
        aria-label={m('openMenu')}
        aria-haspopup="dialog"
        aria-expanded={menu.open}
        onPointerEnter={menu.onIntent}
        onFocus={menu.onIntent}
        onClick={menu.onOpen}
      >
        <MenuIcon aria-hidden="true" className="size-4" />
      </button>
      <Button
        variant="quiet"
        className="max-lg:hidden"
        aria-label={m(collapsed ? 'expandSidebar' : 'collapseSidebar')}
        onClick={() => onCollapse(!collapsed)}
      >
        <Toggle aria-hidden="true" className="size-4 rtl:-scale-x-100" />
      </Button>
      <nav aria-label={m('breadcrumb')} className="min-w-0 grow">
        {current && (
          <ol className="flex items-center gap-1.5">
            {current.group !== '' && (
              <li className="flex min-w-0 items-center gap-1.5 text-muted max-sm:hidden">
                <span className="truncate">{current.group}</span>
                <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 rtl:-scale-x-100" />
              </li>
            )}
            {deeper ? (
              <>
                <li className="flex min-w-0 items-center gap-1.5">
                  <Link href={`/${current.slug}`} className="truncate rounded-sm underline-offset-2 hover:underline">
                    {current.label}
                  </Link>
                  <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 text-muted rtl:-scale-x-100" />
                </li>
                <li aria-current="page" className="min-w-0 truncate">
                  {crumb}
                </li>
              </>
            ) : (
              <li aria-current="page" className="truncate">
                {current.label}
              </li>
            )}
          </ol>
        )}
      </nav>
      {children}
    </header>
  )
}
