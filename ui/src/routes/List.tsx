import { ApiError } from '../api/client'
import { type NavigationItem, useResource } from '../api/queries'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { Button } from '../ui/Button'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

export default function List({ slug, items }: { slug: string; items: NavigationItem[] }) {
  const resource = useResource(slug)
  const status = resource.error instanceof ApiError ? resource.error.status : 0
  const label = resource.data?.label ?? items.find((item) => item.slug === slug)?.label
  const title = status === 403 ? m('denied', { name: label ?? words(slug) }) : status === 404 ? undefined : label
  const heading = useHeading(title)

  if (status === 404) {
    return <NotFound />
  }
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }

  return (
    <>
      {label !== undefined && (
        <h1 ref={heading} tabIndex={-1} className="text-xl font-semibold wrap-anywhere">
          {label}
        </h1>
      )}
      {resource.isError && (
        <State
          kind="error"
          title={m('loadFailed')}
          hint={resource.error.message}
          action={<Button onClick={() => resource.refetch()}>{m('retry')}</Button>}
        />
      )}
      {resource.isPending && <output>{m('loading')}</output>}
    </>
  )
}

// A refused resource is in no menu, so its address names it.
function words(slug: string): string {
  const text = slug.replaceAll('-', ' ')

  return text.charAt(0).toUpperCase() + text.slice(1)
}
