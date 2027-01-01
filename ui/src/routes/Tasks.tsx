import { useEffect, useState } from 'react'
import { type ApiExport, type ApiRun, useExports, useRemoveExport, useRemoveRun, useRuns, useSettle, useStopRun } from '../api/queries'
import { m } from '../messages'
import { useHeading } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { ExportRow } from '../tasks/ExportRow'
import { RunRow } from '../tasks/RunRow'
import { unfinished } from '../tasks/runs'
import { Button } from '../ui/Button'
import Confirm from '../ui/Confirm'
import { PageSkeleton } from '../ui/Skeleton'
import { State } from '../ui/State'

const exportStates = { waiting: 'exportWaiting', running: 'exportRunning', ready: 'exportReady', failed: 'exportFailed' } as const
const runStates = { waiting: 'exportWaiting', running: 'runRunning', done: 'runDone', stopped: 'runStoppedState', failed: 'exportFailed' } as const

type Task = { id: string; createdAt: string } & ({ run: ApiRun; file?: undefined } | { file: ApiExport; run?: undefined })

export default function Tasks({ apiBase, locale }: { apiBase: string; locale: string }) {
  const heading = useHeading(m('taskList'))
  const files = useExports(2000, 30_000)
  const runs = useRuns(2000, 30_000)
  const removeFile = useRemoveExport()
  const removeRun = useRemoveRun()
  const stopRun = useStopRun()
  const notice = useNotice()
  // The run whose stopping is asked about, and whether the question is up.
  const [asked, setAsked] = useState<{ run: ApiRun; open: boolean; from: HTMLElement }>()

  const list: Task[] | undefined =
    files.data && runs.data
      ? [
          ...runs.data.runs.map((run) => ({ id: `run-${run.id}`, createdAt: run.createdAt, run })),
          ...files.data.exports.map((file) => ({ id: `export-${file.id}`, createdAt: file.createdAt, file })),
        ].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
      : undefined
  const said = useChanges(files.data?.exports, runs.data?.runs)

  const failed = (error: Error) => notice(error.message, { asks: true })
  // The button leaves with its row.
  const leave = () => heading.current?.focus()
  const failure = files.error ?? runs.error
  const retry = () => {
    void files.refetch()
    void runs.refetch()
  }

  return (
    <div className="flex flex-col gap-4">
      <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold tracking-tight">
        {m('taskList')}
      </h1>
      {/* What changed, and never each step of progress. */}
      <output className="sr-only">{said}</output>
      {list === undefined ? (
        failure ? (
          <State
            kind="error"
            title={failure.message}
            action={
              <Button onClick={retry} disabled={files.isFetching || runs.isFetching}>
                {m('retry')}
              </Button>
            }
          />
        ) : (
          <PageSkeleton />
        )
      ) : list.length === 0 ? (
        <State kind="empty" title={m('noTasks')} hint={m('noTasksHint')} />
      ) : (
        <ul className="card divide-y divide-line">
          {list.map((task) =>
            task.run ? (
              <RunRow
                key={task.id}
                one={task.run}
                locale={locale}
                onStop={(from) => setAsked({ run: task.run, open: true, from })}
                onRemove={() => {
                  leave()
                  removeRun.mutate(task.run.id, { onError: failed })
                }}
              />
            ) : (
              <ExportRow
                key={task.id}
                one={task.file}
                apiBase={apiBase}
                locale={locale}
                asOf={files.dataUpdatedAt}
                onRemove={() => {
                  leave()
                  removeFile.mutate(task.file.id, { onError: failed })
                }}
              />
            ),
          )}
        </ul>
      )}
      {asked && (
        <Confirm
          open={asked.open}
          title={m('stopRunTitle', { action: asked.run.action_label })}
          hint={m('stopRunHint')}
          cancel={m('cancel')}
          confirm={m('stopShort')}
          // The button that asked is gone once the run has stopped.
          returnTo={() => (asked.from.isConnected ? asked.from : heading.current)}
          onCancel={() => setAsked({ ...asked, open: false })}
          onConfirm={() => {
            setAsked({ ...asked, open: false, from: heading.current ?? asked.from })
            stopRun.mutate(asked.run.id, { onError: failed })
          }}
          onClosed={() => setAsked(undefined)}
        />
      )}
    </div>
  )
}

interface Seen {
  id: string
  state: string
  words: string
  ended: boolean
}

/**
 * Names what changed state since it was last drawn, and reads the lists again
 * when a run has ended.
 */
function useChanges(files: ApiExport[] | undefined, runs: ApiRun[] | undefined): string {
  const now: Seen[] = [
    ...(runs ?? []).map((run) => ({
      id: `run-${run.id}`,
      state: run.state,
      words: `${m('runTitle', { action: run.action_label, name: run.label })}: ${m(runStates[run.state])}`,
      ended: !unfinished(run),
    })),
    ...(files ?? []).map((file) => ({ id: `export-${file.id}`, state: file.state, words: `${file.label}: ${m(exportStates[file.state])}`, ended: false })),
  ]
  const key = now.map((one) => `${one.id}:${one.state}`).join(' ')
  const [seen, setSeen] = useState({ key: '', states: new Map<string, string>(), said: '', ended: 0 })
  if (key !== seen.key) {
    const changed = now.filter((one) => seen.states.has(one.id) && seen.states.get(one.id) !== one.state)
    setSeen({
      key,
      states: new Map(now.map((one) => [one.id, one.state])),
      said: changed.length ? changed.map((one) => one.words).join('. ') : seen.said,
      ended: seen.ended + changed.filter((one) => one.ended).length,
    })
  }
  const settle = useSettle()
  useEffect(() => {
    if (seen.ended > 0) settle()
  }, [seen.ended, settle])

  return seen.said
}
