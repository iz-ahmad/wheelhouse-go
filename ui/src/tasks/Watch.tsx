import { type ReactNode, useEffect } from 'react'
import { useExports, useRuns, useSettle } from '../api/queries'
import { fileOf } from '../export/file'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { outcome, unfinished } from './runs'
import type { Watched } from './watching'

interface Props {
  apiBase: string
  locale: string
  watched: Watched
  onDone: (of: keyof Watched, ids: number[]) => void
}

/** Says when queued work ends, on whatever page the reader is. */
export default function Watch({ apiBase, locale, watched, onDone }: Props): ReactNode {
  return (
    <>
      {watched.exports.length > 0 && <Exports apiBase={apiBase} ids={watched.exports} onDone={onDone} />}
      {watched.runs.length > 0 && <Runs locale={locale} ids={watched.runs} onDone={onDone} />}
    </>
  )
}

const tasks = () => ({ href: '/tasks', label: m('taskList') })

function Exports({ apiBase, ids, onDone }: { apiBase: string; ids: number[]; onDone: Props['onDone'] }) {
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
        notice(m('exportFailedFor', { name: one.label, problem: one.problem }), { asks: true, link: tasks() })
      }

      // One that is gone was removed.
      return one === undefined || one.state === 'ready' || one.state === 'failed'
    })
    if (ended.length > 0) onDone('exports', ended)
  }, [data, isFetching, apiBase, ids, onDone, notice])

  return null
}

function Runs({ locale, ids, onDone }: { locale: string; ids: number[]; onDone: Props['onDone'] }) {
  const { data, isFetching } = useRuns(5000)
  const settle = useSettle()
  const notice = useNotice()

  useEffect(() => {
    if (!data || isFetching) return
    const ended = ids.filter((id) => {
      const one = data.runs.find((found) => found.id === id)
      if (one === undefined) return true
      if (unfinished(one)) return false
      // Anything left undone waits to be read.
      const asks = one.state !== 'done' || one.refused + one.failed > 0
      notice(m('runEnded', { action: one.action_label, outcome: outcome(one, locale) }), { asks, link: tasks() })
      settle()

      return true
    })
    if (ended.length > 0) onDone('runs', ended)
  }, [data, isFetching, locale, ids, onDone, notice, settle])

  return null
}
