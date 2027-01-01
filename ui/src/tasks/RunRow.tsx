import type { ApiRun } from '../api/queries'
import { progressText, whenText } from '../export/progress'
import { inLocale } from '../list/format'
import { m } from '../messages'
import { Button } from '../ui/Button'
import { outcome, unfinished } from './runs'

// More of a report than this is counted, not listed.
const listed = 50

interface Props {
  one: ApiRun
  locale: string
  /** from is the button, which the focus goes back to. */
  onStop: (from: HTMLElement) => void
  onRemove: () => void
}

export function RunRow({ one, locale, onStop, onRemove }: Props) {
  const made = whenText(one.createdAt, locale)
  const title = m('runTitle', { action: one.action_label, name: one.label })
  // Tells apart two runs of one action.
  const name = `${one.action_label}, ${one.label}, ${made}`
  const going = unfinished(one)
  const shown = one.refusals.slice(0, listed)
  const more = one.refused + one.failed - shown.length

  return (
    <li className="flex flex-wrap items-start gap-x-4 gap-y-2 p-4">
      <div className="flex min-w-0 grow basis-60 flex-col gap-1">
        <h2 className="font-semibold wrap-anywhere">{title}</h2>
        <p className="text-muted">{made}</p>
        {one.state === 'waiting' && <p>{m('exportWaiting')}</p>}
        {going && (
          <div className="flex max-w-sm flex-col gap-1">
            <progress className="meter" aria-label={m('progressOf', { name })} max={one.total} value={one.handled} />
            <p className="text-muted tabular-nums">{progressText(one.handled, one.total, locale)}</p>
          </div>
        )}
        {going && one.slow && <p className="max-w-prose text-muted">{m(one.state === 'waiting' ? 'runSlowWaiting' : 'runSlowRunning')}</p>}
        {!going && <p className={`max-w-prose wrap-anywhere ${one.state === 'failed' ? 'text-danger' : ''}`}>{outcome(one, locale)}</p>}
        {shown.length > 0 && (
          <details>
            <summary className="w-fit cursor-pointer rounded-sm font-medium underline underline-offset-2">{m('showRefused')}</summary>
            {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a list that scrolls has to take the keyboard */}
            <ul tabIndex={0} className="mt-1 max-h-48 overflow-y-auto wrap-anywhere">
              {shown.map((refusal) => (
                <li key={refusal.key}>
                  <span className="font-medium">{refusal.title || refusal.key}</span>: {refusal.message}
                </li>
              ))}
              {more > 0 && <li className="text-muted">{m('andMore', { count: inLocale(locale, (l) => new Intl.NumberFormat(l)).format(more) })}</li>}
            </ul>
          </details>
        )}
      </div>
      {going ? (
        <Button variant="quiet" aria-label={m('stopNamed', { name })} onClick={(event) => onStop(event.currentTarget)}>
          {m('stopShort')}
        </Button>
      ) : (
        <Button variant="quiet" aria-label={m('removeNamed', { name })} onClick={onRemove}>
          {m('removeShort')}
        </Button>
      )}
    </li>
  )
}
