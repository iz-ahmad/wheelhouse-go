import { Tooltip } from '@base-ui/react/tooltip'
import { useId } from 'react'
import { Link, useLocation } from 'wouter'
import type { NavigationItem } from '../api/queries'
import type { PanelConfig } from '../config'
import { formatNumber } from '../list/format'
import { m } from '../messages'
import { Icon } from '../ui/Icon'
import { samePath, within } from './path'

export function Brand({ config, collapsed, onNavigate }: { config: PanelConfig; collapsed?: boolean; onNavigate?: (to: string) => void }) {
  return (
    <Link href="/" onClick={() => onNavigate?.('/')} className="flex min-h-8 min-w-0 items-center gap-2 rounded-md px-2 font-semibold">
      {config.logo && !collapsed ? (
        <>
          <img src={config.logo} alt={config.brand} className={`max-h-7 ${config.darkLogo ? 'brand-light' : ''}`} />
          {config.darkLogo && <img src={config.darkLogo} alt={config.brand} className="brand-dark max-h-7" />}
        </>
      ) : (
        <>
          <span aria-hidden="true" className="flex size-6 shrink-0 items-center justify-center rounded-md bg-accent text-on-accent">
            {Array.from(config.brand)[0]?.toUpperCase()}
          </span>
          <span className={collapsed ? 'sr-only' : 'truncate'}>{config.brand}</span>
        </>
      )}
    </Link>
  )
}

interface Props {
  items: NavigationItem[]
  counts: Record<string, number>
  locale: string
  collapsed?: boolean
  onNavigate?: (to: string) => void
}

/** The ungrouped come first, then each group as it first appears. */
function grouped(items: NavigationItem[]): [string, NavigationItem[]][] {
  const groups = new Map<string, NavigationItem[]>([['', []]])
  for (const item of items) {
    groups.set(item.group, [...(groups.get(item.group) ?? []), item])
  }

  return [...groups].filter(([, members]) => members.length > 0)
}

export function Menu({ items, ...props }: Props) {
  const id = useId()

  return (
    <nav aria-label={m('resources')} className="flex flex-col gap-4">
      <Tooltip.Provider delay={200}>
        {grouped(items).map(([group, members], index) => (
          <div key={group}>
            {group !== '' && (
              <p
                id={`${id}-${index}`}
                className={props.collapsed ? 'sr-only' : 'px-2 pb-1 text-xs font-semibold text-muted wrap-anywhere'}
              >
                {group}
              </p>
            )}
            <ul aria-labelledby={group === '' ? undefined : `${id}-${index}`} className="flex flex-col gap-0.5">
              {members.map((item) => (
                <li key={item.slug}>
                  <Item item={item} {...props} />
                </li>
              ))}
            </ul>
          </div>
        ))}
      </Tooltip.Provider>
    </nav>
  )
}

function Item({ item, counts, locale, collapsed, onNavigate }: Omit<Props, 'items'> & { item: NavigationItem }) {
  const [location] = useLocation()
  const here = samePath(location, `/${item.slug}`)
  const current = here || within(location, `/${item.slug}`)
  const count = item.count ? counts[item.slug] : undefined
  const link = (
    <Link
      href={`/${item.slug}`}
      aria-current={here ? 'page' : current ? 'true' : undefined}
      onClick={() => onNavigate?.(`/${item.slug}`)}
      className={`relative flex min-h-8 items-center gap-2 rounded-md px-2 ${
        current ? 'bg-sunken font-semibold before:absolute before:inset-y-1.5 before:start-0 before:w-0.5 before:rounded-full before:bg-accent' : 'hover:bg-sunken'
      } ${collapsed ? 'justify-center' : ''}`}
    >
      <Icon name={item.icon} />
      <span className={collapsed ? 'sr-only' : 'min-w-0 grow truncate'}>{item.label}</span>
      {count !== undefined && (
        <span className={collapsed ? 'sr-only' : 'text-xs text-muted tabular-nums'}>
          {formatNumber(String(count), locale)}
        </span>
      )}
    </Link>
  )

  if (!collapsed) {
    return link
  }

  return (
    <Tooltip.Root>
      <Tooltip.Trigger render={link} />
      <Tooltip.Portal>
        <Tooltip.Positioner side="inline-end" sideOffset={8}>
          <Tooltip.Popup data-tooltip className="rounded-md bg-ink px-2 py-1 text-xs text-page">
            {item.label}
          </Tooltip.Popup>
        </Tooltip.Positioner>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}
