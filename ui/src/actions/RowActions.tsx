import { EllipsisVerticalIcon, Link2Icon, PencilIcon, RotateCcwIcon, Trash2Icon, UnlinkIcon } from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { type ApiAction, useRecord, useTrashed } from '../api/queries'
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
  onDelete: (title: string, from: HTMLElement | null, restorable: boolean) => void
  /** Set where a record can be edited from its row. */
  onEdit?: ((from: HTMLElement | null) => void) | undefined
  /** Set for a row of a parent whose links the user may change. */
  link?:
    | {
        onEdit: ((title: string, from: HTMLElement | null) => void) | undefined
        onDetach: (title: string, from: HTMLElement | null) => void
      }
    | undefined
  /** Set for a row of the trash, which only restoring and deleting apply to. */
  trash?: { onRestore: (title: string) => void } | undefined
  /** Called when the row leaves with the focus. */
  onLost: () => void
}

/** What may be done to a row's record, read when the menu is pointed at or opened. */
export function RowActions({ slug, recordKey, name, actions, onPick, onDelete, onEdit, link, trash, onLost }: Props) {
  const [wanted, setWanted] = useState(false)
  const live = useRecord(slug, recordKey, !wanted || trash !== undefined)
  const binned = useTrashed(slug, recordKey, !wanted || trash === undefined)
  const record = trash ? binned : live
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
    if (!found) {
      const gone = trash !== undefined && record.error instanceof ApiError && record.error.status === 404

      return [{ label: (!record.isFetching && (gone ? m('goneFromTrash', { name }) : record.error?.message)) || m('loading') }]
    }
    if (trash) {
      const binnedEntries: MenuEntry[] = []
      if (found.can_restore) {
        binnedEntries.push({
          label: m('restore'),
          icon: <RotateCcwIcon aria-hidden="true" className="size-4 shrink-0" />,
          pick: () => trash.onRestore(found.title),
        })
      }
      if (found.can_force_delete) {
        binnedEntries.push({
          label: m('forceDelete'),
          icon: <Trash2Icon aria-hidden="true" className="size-4 shrink-0" />,
          danger: true,
          pick: (from) => onDelete(found.title, from, false),
        })
      }

      return binnedEntries.length > 0 ? binnedEntries : [{ label: m('nothingToDo') }]
    }
    const allowed: MenuEntry[] =
      onEdit && found.can_update ? [{ label: m('edit'), icon: <PencilIcon aria-hidden="true" className="size-4 shrink-0" />, pick: onEdit }] : []
    allowed.push(
      ...actions.filter((action) => found.actions.includes(action.name)).map((action) => entry(action, (from) => onPick(action, found.title, from))),
    )
    if (link) {
      const edit = link.onEdit
      if (edit) {
        allowed.push({ label: m('editLink'), icon: <Link2Icon aria-hidden="true" className="size-4 shrink-0" />, pick: (from) => edit(found.title, from) })
      }
      allowed.push({
        label: m('detach'),
        icon: <UnlinkIcon aria-hidden="true" className="size-4 shrink-0" />,
        pick: (from) => link.onDetach(found.title, from),
      })
    }
    if (found.can_delete) {
      allowed.push({
        label: m('delete'),
        icon: <Trash2Icon aria-hidden="true" className="size-4 shrink-0" />,
        danger: true,
        pick: (from) => onDelete(found.title, from, found.can_restore ?? false),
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
