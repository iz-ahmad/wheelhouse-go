import { useState } from 'react'
import { type ApiExport, useExports, useRemoveExport } from '../api/queries'
import { fileOf } from '../export/file'
import { expiryText, progressText, sizeText, whenText } from '../export/progress'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { Button, buttonClass } from '../ui/Button'
import { PageSkeleton } from '../ui/Skeleton'
import { State } from '../ui/State'

const states = { waiting: 'exportWaiting', running: 'exportRunning', ready: 'exportReady', failed: 'exportFailed' } as const

export default function Exports({ apiBase, locale }: { apiBase: string; locale: string }) {
  const heading = useHeading(m('exportList'))
  const found = useExports(2000)
  const remove = useRemoveExport()
  const notice = useNotice()
  const list = found.data?.exports
  const said = useChanges(list)

  const removeOne = (id: number) => {
    // The button leaves with its export.
    heading.current?.focus()
    remove.mutate(id, { onError: (error) => notice(error.message, { asks: true }) })
  }

  return (
    <div className="flex flex-col gap-4">
      <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold tracking-tight">
        {m('exportList')}
      </h1>
      {/* What changed, and never each step of progress. */}
      <output className="sr-only">{said}</output>
      {list === undefined ? (
        found.isError ? (
          <State
            kind="error"
            title={found.error.message}
            action={
              <Button onClick={() => void found.refetch()} disabled={found.isFetching}>
                {m('retry')}
              </Button>
            }
          />
        ) : (
          <PageSkeleton />
        )
      ) : list.length === 0 ? (
        <State kind="empty" title={m('noExports')} hint={m('noExportsHint')} />
      ) : (
        <ul className="card divide-y divide-line">
          {list.map((one) => (
            <Row key={one.id} one={one} apiBase={apiBase} locale={locale} asOf={found.dataUpdatedAt} onRemove={() => removeOne(one.id)} />
          ))}
        </ul>
      )}
    </div>
  )
}

/** Names the exports whose state changed since they were last drawn. */
function useChanges(list: ApiExport[] | undefined): string {
  const [seen, setSeen] = useState<{ list?: ApiExport[] | undefined; said: string }>({ said: '' })
  if (list !== seen.list) {
    const changed = (list ?? []).filter((one) => seen.list?.some((before) => before.id === one.id && before.state !== one.state))
    setSeen({ list, said: changed.length ? changed.map((one) => `${one.label}: ${m(states[one.state])}`).join('. ') : seen.said })
  }

  return seen.said
}

interface RowProps {
  one: ApiExport
  apiBase: string
  locale: string
  /** When the list was answered, which "today" counts from. */
  asOf: number
  onRemove: () => void
}

function Row({ one, apiBase, locale, asOf, onRemove }: RowProps) {
  const made = whenText(one.createdAt, locale)
  const format = one.format === 'xlsx' ? 'Excel' : 'CSV'
  // Tells apart two exports of one resource.
  const name = `${one.label}, ${format}, ${made}`
  const running = one.state === 'running'

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 p-4">
      <div className="flex min-w-0 grow basis-60 flex-col gap-1">
        <h2 className="font-semibold wrap-anywhere">{one.label}</h2>
        <p className="text-muted">
          {made} · {format}
        </p>
        {one.state === 'waiting' && <p>{m('exportWaiting')}</p>}
        {one.state === 'waiting' && one.slow && <p className="max-w-prose text-muted">{m('exportSlow')}</p>}
        {running && (
          <div className="flex max-w-sm flex-col gap-1">
            {/* Without a total, the words alone say that something is going on. */}
            <progress className="meter" aria-label={m('progressOf', { name })} {...(one.total > 0 ? { max: one.total, value: one.done } : {})} />
            <p className="text-muted tabular-nums">{one.total > 0 ? progressText(one.done, one.total, locale) : m('exportRunning')}</p>
          </div>
        )}
        {one.state === 'failed' && <p className="text-danger wrap-anywhere">{one.problem}</p>}
        {one.state === 'ready' && (
          <p className="text-muted">
            {sizeText(one.size, locale)} · {expiryText(one.expiresAt, new Date(asOf), locale)}
          </p>
        )}
      </div>
      <div className="flex gap-2">
        {one.state === 'ready' && (
          <a href={fileOf(apiBase, one.id)} download={one.name} aria-label={m('downloadNamed', { name })} className={buttonClass('primary')}>
            {m('download')}
          </a>
        )}
        <Button variant="quiet" aria-label={m(running ? 'stopNamed' : 'removeNamed', { name })} onClick={onRemove}>
          {m(running ? 'stopShort' : 'removeShort')}
        </Button>
      </div>
    </li>
  )
}
