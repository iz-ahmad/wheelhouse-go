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
