import { EllipsisVerticalIcon, Trash2Icon } from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { type ApiAction, useRecord } from '../api/queries'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import type { MenuEntry } from './ActionMenu'
import { entry } from './entries'
import { LazyMenu } from './LazyMenu'

interface Props {
  slug: string
  recordKey: string
  /** The record as its row names it. */
  name: string
  /** The resource's actions; the record says which apply. */
  actions: ApiAction[]
  onPick: (action: ApiAction, title: string, from: HTMLElement | null) => void
  onDelete: (title: string, from: HTMLElement | null) => void
  /** Called when the row leaves with the focus. */
  onLost: () => void
}

/** What may be done to a row's record, read when the menu is pointed at or opened. */
export function RowActions({ slug, recordKey, name, actions, onPick, onDelete, onLost }: Props) {
  const [wanted, setWanted] = useState(false)
  const record = useRecord(slug, recordKey, !wanted)
  const box = useRef<HTMLSpanElement>(null)
  const lost = useRef(onLost)
  useLayoutEffect(() => {
    lost.current = onLost
  })
  // Read while the row is still on the page.
  useLayoutEffect(() => {
    const held = box.current

    return () => {
      if (held?.contains(document.activeElement)) queueMicrotask(() => lost.current())
    }
  }, [])

  const offered = (): MenuEntry[] => {
    // What was read before may offer what no longer applies.
    const found = record.isFetching ? undefined : record.data
    if (!found) return [{ label: (!record.isFetching && record.error?.message) || m('loading') }]
    const allowed = actions
      .filter((action) => found.actions.includes(action.name))
      .map((action) => entry(action, (from) => onPick(action, found.title, from)))
    if (found.can_delete) {
      allowed.push({
        label: m('delete'),
        icon: <Trash2Icon aria-hidden="true" className="size-4 shrink-0" />,
        danger: true,
        pick: (from) => onDelete(found.title, from),
      })
    }

    return allowed.length > 0 ? allowed : [{ label: m('nothingToDo') }]
  }

  return (
    <span ref={box}>
      <LazyMenu
        entries={offered()}
        // Closing stops watching, so that a record since deleted isn't asked for.
        onWanted={setWanted}
        trigger={{ type: 'button', className: buttonClass('quiet'), 'aria-label': m('actionsFor', { name }) }}
        face={<EllipsisVerticalIcon aria-hidden="true" className="size-4" />}
      />
    </span>
  )
}
