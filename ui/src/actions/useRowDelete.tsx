import { useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { ApiError } from '../api/client'
import { useDelete, useForceDelete } from '../api/queries'
import { browserStorage, removeDraft } from '../form/draft'
import { m } from '../messages'
import { useDraftKey } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { deleteQuestion, useDeletedNotice } from './useTrash'

const loadConfirm = () => import('../ui/Confirm')

interface Doomed {
  key: string
  title: string
  open: boolean
  /** Deleted for good from the trash, instead of from the list. */
  forGood: boolean
  restorable: boolean
  returnTo: () => HTMLElement | null
}

type Asked = Pick<Doomed, 'key' | 'title' | 'returnTo'>

/** Asks about, and deletes, a record picked from a list. */
export function useRowDelete(slug: string, singular: string, trash: boolean) {
  const [doomed, setDoomed] = useState<Doomed>()
  const remove = useDelete(slug, doomed?.key ?? '')
  const purge = useForceDelete(slug, doomed?.key ?? '')
  const queries = useQueryClient()
  const notice = useNotice()
  const deleted = useDeletedNotice(slug, singular)
  const draftKey = useDraftKey(true, slug, doomed?.key ?? null)
  const [Confirm, , fetchAsked] = useOnDemand(loadConfirm)
  const close = () => setDoomed((now) => now && { ...now, open: false })

  const open = (asked: Asked, forGood: boolean, restorable: boolean) => {
    remove.reset()
    purge.reset()
    notice(undefined)
    setDoomed({ ...asked, open: true, forGood, restorable })
    void fetchAsked().then((arrived) => arrived || setDoomed(undefined))
  }

  const destroy = async ({ key, title, forGood, restorable }: Doomed) => {
    const run = forGood ? purge : remove
    if (run.isPending || run.isSuccess) return
    try {
      await run.mutateAsync()
    } catch {
      // The dialog shows why.
      return
    }
    const storage = browserStorage()
    if (draftKey && storage) removeDraft(storage, draftKey)
    queries.removeQueries({ queryKey: [forGood ? 'trashed' : 'record', slug, key] })
    close()
    if (forGood) {
      notice(m('forceDeleted', { name: title }))
    } else {
      deleted(key, title, trash, restorable)
    }
  }

  const asked = doomed?.forGood
    ? { title: m('forceDeleteTitle', { name: doomed.title }), hint: m('deleteHint'), confirm: m('forceDelete') }
    : doomed && deleteQuestion(doomed.title, trash, doomed.restorable)
  const failure = doomed?.forGood ? purge.error : remove.error
  const dialog: ReactNode = doomed && asked && Confirm && (
    <Confirm
      open={doomed.open}
      {...asked}
      cancel={m('cancel')}
      danger
      busy={remove.isPending || purge.isPending}
      failure={doomed.forGood && failure instanceof ApiError && failure.status === 404 ? m('goneFromTrash', { name: doomed.title }) : failure?.message}
      returnTo={doomed.returnTo}
      onCancel={close}
      onConfirm={() => void destroy(doomed)}
      onClosed={() => setDoomed(undefined)}
    />
  )

  return {
    ask: (key: string, title: string, returnTo: () => HTMLElement | null, restorable: boolean) =>
      open({ key, title, returnTo }, false, restorable),
    askForGood: (key: string, title: string, returnTo: () => HTMLElement | null) => open({ key, title, returnTo }, true, false),
    dialog,
  }
}
