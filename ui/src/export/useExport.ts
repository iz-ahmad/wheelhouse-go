import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useContext, useRef, useState } from 'react'
import type { Download } from '../api/client'
import { useApi } from '../api/queries'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { Watching } from '../tasks/watching'

export type Format = 'xlsx' | 'csv'

/** The most records picked by hand that the server writes to a file. */
export const mostExported = 100

/** What of a list to write. */
export interface Wanted {
  query: { tab: string; search: string; filter: string[]; where?: string; sort: string }
  columns: string[]
  keys?: string[]
  /** What to say once it is saved, or once it is queued. */
  done: string
  preparing: string
}

export function useExport(slug: string) {
  const api = useApi()
  const notice = useNotice()
  const watch = useContext(Watching)
  const queries = useQueryClient()
  const [busy, setBusy] = useState(false)
  // A second press can arrive before the first is drawn as busy.
  const running = useRef(false)
  // A mutation, so that a session's end is noticed.
  const { mutateAsync } = useMutation({
    mutationFn: ({ format, what }: { format: Format; what: Wanted }) =>
      api.file('/resources/{resource}/export', { format, columns: what.columns, keys: what.keys }, { params: { resource: slug }, query: what.query }),
  })

  const start = async (format: Format, what: Wanted) => {
    if (running.current) return
    running.current = true
    setBusy(true)
    notice(undefined)
    try {
      const answer = await mutateAsync({ format, what })
      if ('queued' in answer) {
        watch('exports', answer.queued.id)
        void queries.invalidateQueries({ queryKey: ['exports'] })
        notice(what.preparing, { asks: false, link: { href: '/tasks', label: m('taskList') } })
      } else {
        save(answer)
        notice(what.done)
      }
    } catch (error) {
      notice(error instanceof Error ? error.message : String(error), { asks: true })
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return { busy, start }
}

function save({ blob, name }: Download) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  // The browser has taken the file by the time the event has been handled.
  setTimeout(() => URL.revokeObjectURL(url))
}
