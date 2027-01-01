import type { ApiExport } from '../api/queries'
import { fileOf } from '../export/file'
import { expiryText, progressText, sizeText, whenText } from '../export/progress'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'

interface Props {
  one: ApiExport
  apiBase: string
  locale: string
  /** When the list was answered, which "today" counts from. */
  asOf: number
  onRemove: () => void
}

export function ExportRow({ one, apiBase, locale, asOf, onRemove }: Props) {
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
