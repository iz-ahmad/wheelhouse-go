import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { type ApiAction, useRunSelection } from '../api/queries'
import type { Values } from '../form/state'
import { inSentence } from '../form/words'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { useUnsaved } from '../shell/unsaved'
import { Button } from '../ui/Button'
import ActionDialog from './ActionDialog'
import { type ApiMatching, runParts, type Sum } from './bulk'
import { count, type Selection } from './selection'

// More refusals than this are counted, not listed.
const listed = 100

interface Props {
  slug: string
  action: ApiAction
  selection: Selection
  /** The list the selection was made on, for all that match it. */
  matching: ApiMatching
  singular: string
  plural: string
  locale: string
  open: boolean
  returnTo: () => HTMLElement | null
  /** What the run did, so that what it left stays selected. */
  onRan: (sum: Sum) => void
  onClose: () => void
  onClosed: () => void
}

const empty: Sum = { done: 0, notApplicable: 0, gone: 0, failures: [], unsure: 0, pending: [], end: 'finished' }

/** An action on many records: its question, how far it is and what became of them. */
export default function BulkDialog(props: Props) {
  const { slug, action, selection, matching, singular, plural, locale, open, returnTo, onRan, onClose, onClosed } = props
  const asks = action.confirm !== '' || action.danger || action.form || selection.all
  const [total, setTotal] = useState(() => count(selection))
  // How far the run is, or what it did. Undefined while the question is up.
  const [sum, setSum] = useState<Sum | undefined>(asks ? undefined : empty)
  const [part, setPart] = useState(false)
  const [running, setRunning] = useState(!asks)
  const [stopping, setStopping] = useState(false)
  const stop = useRef(new AbortController())
  const { send, settle } = useRunSelection(slug)
  const notice = useNotice()
  const number = (value: number) => new Intl.NumberFormat(locale).format(value)
  useUnsaved(running, undefined, { title: m('leaveRunningTitle'), hint: m('leaveRunningHint') })

  const run = async (values: Values) => {
    stop.current = new AbortController()
    setStopping(false)
    setRunning(true)
    try {
      const result = await runParts(
        (one) => send(action.name, values, one),
        selection.all ? { all: true, count: total } : selection,
        matching,
        stop.current.signal,
        (now) => {
          setPart(true)
          setSum(now)
        },
      )
      settle()
      onRan(result)
      if (result.end === 'finished' && result.failures.length + result.notApplicable + result.gone === 0) {
        notice(m('doneMany', { action: action.label, count: number(result.done) }))
        onClose()

        return
      }
      setPart(true)
      setSum(result)
    } catch (error) {
      // Nothing ran. Someone else changed what there is to run on.
      const now = error instanceof ApiError && error.status === 409 ? (error.body as { count?: number }).count : undefined
      if (now !== undefined) {
        setTotal(now)
        settle()
        throw new Error(m('countChanged', { count: number(now) }), { cause: error })
      }
      throw error
    } finally {
      setRunning(false)
    }
  }

  // Without a question it starts at once, and only once.
  const started = useRef(false)
  const begin = useRef(run)
  useEffect(() => {
    if (asks || started.current) return
    started.current = true
    begin.current({}).catch((error: unknown) => {
      const pending = selection.all ? [] : [...selection.keys.keys()]
      setPart(true)
      setSum({ ...empty, end: 'stopped', pending, why: error instanceof Error ? error.message : String(error) })
    })
  }, [asks, selection])

  // A run whose page is left stops after the part in hand.
  const here = useRef(true)
  useEffect(() => {
    here.current = true

    return () => {
      here.current = false
      // StrictMode leaves and comes back at once.
      queueMicrotask(() => !here.current && stop.current.abort())
    }
  }, [])

  const report = sum !== undefined && (part || !asks)
  // The buttons change under the focus as the run goes on and ends.
  const focused = useCallback((button: HTMLButtonElement | null) => button?.focus(), [])

  const halt = () => {
    setStopping(true)
    stop.current.abort()
  }
  const handled = sum ? sum.done + sum.notApplicable + sum.gone + sum.failures.length : 0
  const progress = (
    <div className="flex flex-col gap-1">
      <p className="tabular-nums">{m('progress', { done: number(handled), total: number(total) })}</p>
      <progress aria-label={action.label} className="meter" value={handled} max={total} />
    </div>
  )
  const skipped = sum && [
    sum.done > 0 && m('doneCount', { count: number(sum.done) }),
    sum.notApplicable > 0 && m('skippedNotApplicable', { count: number(sum.notApplicable) }),
    sum.gone > 0 && m('skippedGone', { count: number(sum.gone) }),
  ]
  const ending =
    sum?.end === 'lost'
      ? m('runLost', { done: number(sum.done), unsure: number(sum.unsure) })
      : sum?.why ?? (sum?.end === 'stopped' ? m('runStopped') : sum?.end === 'cancelled' ? m('runCancelled') : '')

  return (
    <ActionDialog
      slug={slug}
      action={action}
      about=""
      title={m('askMany', { action: action.label, count: number(total), name: inSentence(total === 1 ? singular : plural, locale) })}
      open={open}
      returnTo={returnTo}
      locked={running}
      progress={progress}
      onStop={stopping ? undefined : halt}
      onSubmit={run}
      onClose={onClose}
      onClosed={onClosed}
      report={
        report ? (
          <>
            {running && progress}
            {/* Filled when the run is over, so that its parts aren't read out. */}
            <output className="flex flex-col gap-2">
              {!running && (
                <>
                  {skipped?.map((line) => line && <span key={line}>{line}</span>)}
                  {sum.failures.length > 0 && <span className="font-medium">{m('refusedCount', { count: number(sum.failures.length) })}</span>}
                  {ending !== '' && <span className={sum.end === 'cancelled' ? '' : 'text-danger'}>{ending}</span>}
                </>
              )}
            </output>
            {!running && sum.failures.length > 0 && (
              // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a list that scrolls has to take the keyboard
              <ul tabIndex={0} className="max-h-48 overflow-y-auto wrap-anywhere">
                {sum.failures.slice(0, listed).map((failure) => (
                  <li key={failure.key}>
                    <span className="font-medium">{failure.title || failure.key}</span>: {failure.message}
                  </li>
                ))}
                {sum.failures.length > listed && <li className="text-muted">{m('andMore', { count: number(sum.failures.length - listed) })}</li>}
              </ul>
            )}
            <div className="mt-2 flex flex-wrap justify-end gap-2">
              {running ? (
                <Button key="stop" ref={focused} aria-disabled={stopping || undefined} onClick={halt}>
                  {m('stop')}
                </Button>
              ) : (
                <>
                  <Button key="close" ref={focused} onClick={onClose}>
                    {m('close')}
                  </Button>
                  {sum.end === 'lost' && (
                    <Button
                      variant="primary"
                      onClick={() => {
                        settle()
                        onClose()
                      }}
                    >
                      {m('reloadList')}
                    </Button>
                  )}
                </>
              )}
            </div>
          </>
        ) : undefined
      }
    />
  )
}
