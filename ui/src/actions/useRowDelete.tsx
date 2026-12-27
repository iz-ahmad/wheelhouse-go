import { useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { useDelete } from '../api/queries'
import { browserStorage, removeDraft } from '../form/draft'
import { m } from '../messages'
import { useDraftKey } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'

const loadConfirm = () => import('../ui/Confirm')

interface Doomed {
  key: string
  title: string
  open: boolean
  returnTo: () => HTMLElement | null
}

/** Asks about, and deletes, a record picked from a list. */
export function useRowDelete(slug: string, singular: string) {
  const [doomed, setDoomed] = useState<Doomed>()
  const remove = useDelete(slug, doomed?.key ?? '')
  const queries = useQueryClient()
  const notice = useNotice()
  const draftKey = useDraftKey(true, slug, doomed?.key ?? null)
  const [Confirm, , fetchAsked] = useOnDemand(loadConfirm)
  const close = () => setDoomed((now) => now && { ...now, open: false })

  const ask = (key: string, title: string, returnTo: () => HTMLElement | null) => {
    remove.reset()
    notice(undefined)
    setDoomed({ key, title, open: true, returnTo })
    void fetchAsked().then((arrived) => arrived || setDoomed(undefined))
  }

  const destroy = async (key: string) => {
    if (remove.isPending || remove.isSuccess) return
    try {
      await remove.mutateAsync()
    } catch {
      // The dialog shows why.
      return
    }
    const storage = browserStorage()
    if (draftKey && storage) removeDraft(storage, draftKey)
    queries.removeQueries({ queryKey: ['record', slug, key] })
    close()
    notice(m('deleted', { name: singular }))
  }

  const dialog: ReactNode = doomed && Confirm && (
    <Confirm
      open={doomed.open}
      title={m('deleteTitle', { name: doomed.title })}
      hint={m('deleteHint')}
      cancel={m('cancel')}
      confirm={m('delete')}
      danger
      busy={remove.isPending}
      failure={remove.error?.message}
      returnTo={doomed.returnTo}
      onCancel={close}
      onConfirm={() => void destroy(doomed.key)}
      onClosed={() => setDoomed(undefined)}
    />
  )

  return { ask, dialog }
}
