import type { ReactNode } from 'react'
import { useAction } from '../actions/useAction'
import { useRowDelete } from '../actions/useRowDelete'
import { useResource } from '../api/queries'

interface Props {
  /** The related resource's. */
  slug: string
  children: (actions: ReturnType<typeof useAction>, remove: ReturnType<typeof useRowDelete>) => ReactNode
}

/** What a table asks in a dialog, which outlasts the table being off screen. */
export function TableHost({ slug, children }: Props) {
  const resource = useResource(slug).data
  const actions = useAction(slug)
  const remove = useRowDelete(slug, resource?.singular ?? '', resource?.trash ?? false)

  return (
    <>
      {children(actions, remove)}
      {actions.dialog}
      {remove.dialog}
    </>
  )
}
