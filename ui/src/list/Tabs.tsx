import { Trash2Icon } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { Link } from 'wouter'
import type { Counted } from '../api/queries'
import type { components } from '../api/schema'
import { formatCounted } from './format'

const none: Counted = { count: 0, more: false }

interface Props {
  /** The list's name. */
  label: string
  tabs: components['schemas']['ApiTab'][]
  current: string
  /** Undefined until they arrive. */
  counts: Record<string, Counted> | undefined
  href: (name: string) => string
  locale: string
  /** The tab named "trash" is the panel's view of the trash. */
  trash: boolean
}

export function Tabs({ label, tabs, current, counts, href, locale, trash }: Props) {
  const row = useRef<HTMLUListElement>(null)

  // The line under the current tab, as under a form's.
  useLayoutEffect(() => {
    const list = row.current
    const link = [...(list?.querySelectorAll('a') ?? [])].find((one) => one.dataset.tab === current)
    if (!list || !link) return
    const place = () => {
      list.style.setProperty('--active-tab-left', `${link.offsetLeft}px`)
      list.style.setProperty('--active-tab-right', `${list.clientWidth - link.offsetLeft - link.offsetWidth}px`)
      list.style.setProperty('--active-tab-width', `${link.offsetWidth}px`)
    }
    place()
    link.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    // A count that arrives, or the font, changes a tab's width.
    const watch = new ResizeObserver(place)
    watch.observe(list)
    watch.observe(link)

    return () => watch.disconnect()
  }, [current])

  return (
    <nav aria-label={label} className="border-b border-line">
      <ul ref={row} className="relative flex gap-1 overflow-x-auto px-3">
        {tabs.map((tab) => (
          <li key={tab.name} className="shrink-0">
            <Link
              href={href(tab.name)}
              data-tab={tab.name}
              aria-current={tab.name === current ? 'page' : undefined}
              className="flex min-h-11 items-center gap-2 rounded-lg px-3 font-medium text-muted transition-colors hover:text-ink focus-visible:-outline-offset-2 aria-[current=page]:text-ink"
            >
              {trash && tab.name === 'trash' && <Trash2Icon aria-hidden="true" className="size-4" />}
              {tab.label}
              {tab.count && (
                <span className="min-w-7 rounded-md bg-sunken px-1.5 text-center text-xs tabular-nums">
                  {counts && formatCounted(counts[tab.name] ?? none, locale)}
                </span>
              )}
            </Link>
          </li>
        ))}
        <li aria-hidden="true" data-tab-line="" className="tab-line" />
      </ul>
    </nav>
  )
}
