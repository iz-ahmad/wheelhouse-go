import { useCallback, useContext, useEffect, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { type ApiAction, useRunSelection } from '../api/queries'
import type { Values } from '../form/state'
import { inSentence } from '../form/words'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { useUnsaved } from '../shell/unsaved'
import { Watching } from '../tasks/watching'
import { Button } from '../ui/Button'
import ActionDialog from './ActionDialog'
import { type ApiMatching, runParts, type Sum } from './bulk'
import { count, mostInPage, type Selection } from './selection'
import { said, sessionEnded } from './useAction'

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
  const [waiting, setWaiting] = useState(false)
  const stop = useRef(new AbortController())
  const { send, queue, settle } = useRunSelection(slug)
  const watch = useContext(Watching)
  // All that match, and more of them than the page runs.
  const queued = selection.all && total > mostInPage
  const notice = useNotice()
  const number = (value: number) => new Intl.NumberFormat(locale).format(value)
  useUnsaved(running, undefined, { title: m('leaveRunningTitle'), hint: m('leaveRunningHint') })
  const here = useRef(true)
  // Close and Reload take Stop's place, and a press meant for it mustn't throw the report away.
  const [held, setHeld] = useState(true)
  useEffect(() => {
    if (running) return
    const timer = setTimeout(() => setHeld(false), 600)

    return () => clearTimeout(timer)
  }, [running])

  const tally = (of: Sum) =>
    [
      // A lost run's ending says how many were done.
      of.end !== 'lost' && of.done > 0 && m('doneCount', { count: number(of.done) }),
      of.notApplicable > 0 && m('skippedNotApplicable', { count: number(of.notApplicable) }),
      of.gone > 0 && m('skippedGone', { count: number(of.gone) }),
    ].filter((line) => line !== false)
  const refusals = (of: Sum) => (of.failures.length > 0 ? m('refusedCount', { count: number(of.failures.length) }) : '')
  const ending = (of: Sum) =>
    of.end === 'lost'
      ? m('runLost', { done: number(of.done), unsure: number(of.unsure) })
      : (of.why ?? (of.end === 'stopped' ? m('runStopped') : of.end === 'cancelled' ? m('runCancelled') : ''))
  const inWords = (lines: string[]) => lines.filter(Boolean).join(' ')
  // The list it ran on was left, so nothing else is going to say it.
  const elsewhere = (message: string) => notice(m('actionFailed', { action: action.label, message }), { asks: true })

  // Someone else changed what there is to run on, and nothing ran.
  const recounted = (error: unknown) => {
    const now = error instanceof ApiError && error.status === 409 ? (error.body as { count?: number }).count : undefined
    if (now === undefined) return undefined
    setTotal(now)
    settle()

    return new Error(m('countChanged', { count: number(now) }), { cause: error })
  }
  // What kept a run from starting is the question's to show, while its list is up.
  const refused = (error: unknown) => {
    const again = recounted(error)
    if (again) throw again
    if (here.current) throw error
    if (!sessionEnded(error)) elsewhere(said(error))
  }

  const later = async (values: Values) => {
    let id: number
    try {
      id = (await queue(action.name, values, { ...matching, count: total, left: total })).id
    } catch (error) {
      refused(error)

      return undefined
    }

    return () => {
      watch('runs', id)
      notice(m('queuedRun', { action: action.label }), { asks: false, link: { href: '/tasks', label: m('taskList') } })
      if (!here.current) return
      onRan(empty)
      onClose()
    }
  }

  const run = async (values: Values) => {
    stop.current = new AbortController()
    setStopping(false)
    setHeld(true)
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
        setWaiting,
      )
      settle()
      const clean = result.end === 'finished' && result.failures.length + result.notApplicable + result.gone === 0
      // The list now on screen keeps its own picks and dialog.
      if (here.current) onRan(result)
      if (clean) {
        notice(m('doneMany', { action: action.label, count: number(result.done) }))
        if (here.current) onClose()

        return
      }
      if (!here.current) {
        elsewhere(inWords([...tally(result), refusals(result), ending(result)]))

        return
      }
      setPart(true)
      setSum(result)
    } catch (error) {
      refused(error)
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
      setSum({ ...empty, end: 'stopped', pending, ...(!sessionEnded(error) && { why: said(error) }) })
    })
  }, [asks, selection])

  // A run whose list is left stops after the part in hand.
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
      <output className="text-muted">{waiting ? m('runWaiting') : ''}</output>
    </div>
  )
  const over = !running && sum !== undefined
  const notTried = over && sum.pending.length > 0 ? m('notTried', { count: number(sum.pending.length) }) : ''
  return (
    <ActionDialog
      slug={slug}
      action={action}
      about=""
      title={m('askMany', { action: action.label, count: number(total), name: inSentence(total === 1 ? singular : plural, locale) })}
      open={open}
      returnTo={returnTo}
      locked={running}
      // The request that starts a queued run has no parts to count or stop.
      progress={queued ? undefined : progress}
      // Filled when the run is over, so that its parts aren't read out.
      said={over && report ? inWords([...tally(sum), refusals(sum), ending(sum), notTried]) : ''}
      onStop={queued ? undefined : halt}
      stopping={stopping}
      note={queued ? m('queueHint') : undefined}
      onSubmit={queued ? later : run}
      onClose={onClose}
      onClosed={onClosed}
      report={
        report ? (
          <>
            {running && progress}
            {!running && (
              <div className="flex flex-col gap-2">
                {tally(sum).map((line) => (
                  <span key={line}>{line}</span>
                ))}
                {sum.failures.length > 0 && <span className="font-medium">{refusals(sum)}</span>}
                {ending(sum) !== '' && <span className={sum.end === 'cancelled' ? '' : 'text-danger'}>{ending(sum)}</span>}
                {notTried !== '' && <span>{notTried}</span>}
              </div>
            )}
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
                  <Button key="close" ref={focused} aria-disabled={held || undefined} onClick={() => held || onClose()}>
                    {m('close')}
                  </Button>
                  {sum.end === 'lost' && (
                    <Button
                      variant="primary"
                      aria-disabled={held || undefined}
                      onClick={() => {
                        if (held) return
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
