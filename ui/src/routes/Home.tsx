import { Redirect } from 'wouter'
import type { NavigationItem } from '../api/queries'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { State } from '../ui/State'

export function Home({ items }: { items: NavigationItem[] }) {
  const heading = useHeading(items.length === 0 ? m('nothingYet') : undefined)
  const first = items[0]

  if (first) {
    return <Redirect to={`/${first.slug}`} replace />
  }

  return <State kind="empty" as="h1" headingRef={heading} title={m('nothingYet')} hint={m('nothingYetHint')} />
}
