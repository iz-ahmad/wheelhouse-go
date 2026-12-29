import { useEffect } from 'react'
import { useExports } from '../api/queries'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { fileOf } from './file'

interface Props {
  apiBase: string
  /** The exports queued from this page. */
  ids: number[]
  onDone: (ids: number[]) => void
}

/** Says when a queued export is ready, or why it failed, on whatever page the reader is. */
export default function Watch({ apiBase, ids, onDone }: Props) {
  const { data, isFetching } = useExports(5000)
  const notice = useNotice()

  useEffect(() => {
    // An answer on its way may be the first to hold a new export.
    if (!data || isFetching) return
    const ended = ids.filter((id) => {
      const one = data.exports.find((found) => found.id === id)
      if (one?.state === 'ready') {
        const link = { href: fileOf(apiBase, id), label: m('download'), download: one.name }
        notice(m('exportReadyFor', { name: one.label }), { asks: true, link })
      } else if (one?.state === 'failed') {
        const link = { href: '/exports', label: m('exportList') }
        notice(m('exportFailedFor', { name: one.label, problem: one.problem }), { asks: true, link })
      }

      // One that is gone was removed.
      return one === undefined || one.state === 'ready' || one.state === 'failed'
    })
    if (ended.length > 0) onDone(ended)
  }, [data, isFetching, apiBase, ids, onDone, notice])

  return null
}
