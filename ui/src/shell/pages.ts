import type { NavigationItem } from '../api/queries'

/** The ungrouped come first, then each group as it first appears. */
export function grouped(items: NavigationItem[]): [string, NavigationItem[]][] {
  const groups = new Map<string, NavigationItem[]>([['', []]])
  for (const item of items) {
    groups.set(item.group, [...(groups.get(item.group) ?? []), item])
  }

  return [...groups].filter(([, members]) => members.length > 0)
}

export const inMenuOrder = (items: NavigationItem[]): NavigationItem[] => grouped(items).flatMap(([, members]) => members)

const plain = (text: string) => text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

/** The pages whose label or group holds the text, those starting with it first. */
export function matchingPages(items: NavigationItem[], text: string): NavigationItem[] {
  const wanted = plain(text.trim())
  const ordered = inMenuOrder(items)
  if (wanted === '') {
    return ordered
  }
  const starts = ordered.filter((item) => plain(item.label).startsWith(wanted))
  const holds = ordered.filter(
    (item) => !starts.includes(item) && (plain(item.label).includes(wanted) || plain(item.group).includes(wanted)),
  )

  return [...starts, ...holds]
}

export interface FoundAction {
  slug: string
  label: string
  resource: string
  icon: string
  /** None opens the form for a new record. */
  action?: string
}

/** New records and page actions whose label or resource holds the text, those starting with it first. */
export function matchingActions(items: NavigationItem[], text: string, create: (item: NavigationItem) => string): FoundAction[] {
  const wanted = plain(text.trim())
  // With nothing typed the palette lists pages, and stays short.
  if (wanted === '') {
    return []
  }
  const all = inMenuOrder(items).flatMap((item): FoundAction[] => {
    const about = { slug: item.slug, resource: item.label, icon: item.icon }

    return [
      ...(item.can_create ? [{ ...about, label: create(item) }] : []),
      ...item.actions.map((action) => ({ ...about, label: action.label, action: action.name })),
    ]
  })
  const starts = all.filter((one) => plain(one.label).startsWith(wanted))
  const holds = all.filter((one) => !starts.includes(one) && [one.label, one.resource].some((said) => plain(said).includes(wanted)))

  return [...starts, ...holds]
}
