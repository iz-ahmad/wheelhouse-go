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
    <Link href="/" onClick={() => onNavigate?.('/')} className="flex min-h-9 min-w-0 shrink-0 items-center gap-2.5 rounded-lg px-1 font-semibold">
      {config.logo && !collapsed ? (
        <>
          <img src={config.logo} alt={config.brand} className={`max-h-7 ${config.darkLogo ? 'brand-light' : ''}`} />
          {config.darkLogo && <img src={config.darkLogo} alt={config.brand} className="brand-dark max-h-7" />}
        </>
      ) : (
        <>
          <span aria-hidden="true" className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent text-on-accent">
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
    <nav aria-label={m('resources')} className="flex flex-col gap-5">
      {grouped(items).map(([group, members], index) => (
        <div key={group}>
          {group !== '' && (
            <p
              id={`${id}-${index}`}
              className={props.collapsed ? 'sr-only' : 'px-[11px] pb-1.5 text-xs font-medium text-muted wrap-anywhere'}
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
    </nav>
  )
}

function Item({ item, counts, locale, collapsed, onNavigate }: Omit<Props, 'items'> & { item: NavigationItem }) {
  const [location] = useLocation()
  const here = samePath(location, `/${item.slug}`)
  const current = here || within(location, `/${item.slug}`)
  const count = item.count ? counts[item.slug] : undefined

  return (
    <Link
      href={`/${item.slug}`}
      aria-current={here ? 'page' : current ? 'true' : undefined}
      onClick={() => onNavigate?.(`/${item.slug}`)}
      data-tip={collapsed ? item.label : undefined}
      data-tip-side="end"
      // An icon keeps its place while the sidebar folds.
      className={`flex min-h-9 items-center gap-2.5 rounded-lg px-[11px] transition-colors ${current ? 'bg-tint font-semibold' : 'hover:bg-sunken'}`}
    >
      <Icon name={item.icon} className={`size-4.5 ${current ? 'text-mark' : 'text-muted'}`} />
      <span className={collapsed ? 'sr-only' : 'min-w-0 grow truncate'}>{item.label}</span>
      {count !== undefined && (
        <span className={collapsed ? 'sr-only' : 'rounded-md bg-sunken px-1.5 text-xs leading-5 font-medium text-muted tabular-nums'}>
          {formatNumber(String(count), locale)}
        </span>
      )}
    </Link>
  )
}
