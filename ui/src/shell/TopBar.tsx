import { ChevronRightIcon, MenuIcon, PanelLeftCloseIcon, PanelLeftOpenIcon } from 'lucide-react'
import type { ReactNode, Ref } from 'react'
import { Link, useLocation } from 'wouter'
import type { NavigationItem } from '../api/queries'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import type { Crumb } from './context'
import { samePath, within } from './path'

interface Props {
  items: NavigationItem[]
  collapsed: boolean
  crumb: Crumb | undefined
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
    <header className="flex min-h-14 items-center gap-2 px-3 sm:px-5">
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
        {samePath(location, '/exports') && (
          <ol className="flex items-center gap-1.5">
            <li aria-current="page" className="truncate font-medium">
              {m('exportList')}
            </li>
          </ol>
        )}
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
                  <Link href={`/${current.slug}`} className="truncate rounded-sm text-muted transition-colors hover:text-ink">
                    {current.label}
                  </Link>
                  {crumb !== undefined && <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 text-muted rtl:-scale-x-100" />}
                </li>
                {crumb?.href !== undefined && (
                  <li className="flex min-w-0 items-center gap-1.5">
                    <Link href={crumb.href} className="truncate rounded-sm text-muted transition-colors hover:text-ink">
                      {crumb.text}
                    </Link>
                    <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 text-muted rtl:-scale-x-100" />
                  </li>
                )}
                {crumb !== undefined && (
                  <li aria-current="page" className="min-w-0 truncate font-medium">
                    {crumb.href === undefined ? crumb.text : m('edit')}
                  </li>
                )}
              </>
            ) : (
              <li aria-current="page" className="truncate font-medium">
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
