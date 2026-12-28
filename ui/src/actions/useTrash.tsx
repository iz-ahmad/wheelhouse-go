import { ApiError } from '../api/client'
import { useRestoreRecord } from '../api/queries'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { said, sessionEnded } from './useAction'

/** What a restore came to. */
export type Brought = 'back' | 'gone' | 'failed'

/** Restores a record from the trash, and says how it went. */
export function useBringBack(slug: string) {
  const restore = useRestoreRecord(slug)
  const notice = useNotice()

  /** leave moves on before it is said, since a notice belongs to its page. */
  return async (key: string, title: string, leave?: (outcome: Brought) => void) => {
    try {
      await restore.mutateAsync(key)
    } catch (error) {
      if (sessionEnded(error)) return
      const gone = error instanceof ApiError && error.status === 404
      leave?.(gone ? 'gone' : 'failed')
      notice(gone ? m('goneFromTrash', { name: title }) : said(error), { asks: true })

      return
    }
    leave?.('back')
    notice(m('back', { name: title }))
  }
}

/** Says that a record was deleted, and offers to take it back from the trash. */
export function useDeletedNotice(slug: string, singular: string) {
  const bringBack = useBringBack(slug)
  const notice = useNotice()

  return (key: string, title: string, trash: boolean, restorable: boolean) => {
    if (!trash) {
      notice(m('deleted', { name: singular }))

      return
    }
    notice(m('inTrash', { name: title }), {
      asks: false,
      ...(restorable && { action: { label: m('undo'), run: () => void bringBack(key, title) } }),
    })
  }
}

/** What is asked before a record is deleted. */
export function deleteQuestion(title: string, trash: boolean, restorable: boolean) {
  return trash
    ? { title: m('trashTitle', { name: title }), hint: m(restorable ? 'restorable' : 'restorableLater'), confirm: m('moveToTrash') }
    : { title: m('deleteTitle', { name: title }), hint: m('deleteHint'), confirm: m('delete') }
}
