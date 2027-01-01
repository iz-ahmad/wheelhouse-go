import type { ApiRun } from '../api/queries'
import { m } from '../messages'
import { inLocale } from '../list/format'

export const unfinished = ({ state }: Pick<ApiRun, 'state'>) => state === 'waiting' || state === 'running'

/** What became of a run that ended, as in "41,200 done. 12 refused. 3 failed." */
export function outcome(run: ApiRun, locale: string): string {
  const format = inLocale(locale, (l) => new Intl.NumberFormat(l))
  const counted = (key: 'skippedNotApplicable' | 'skippedGone' | 'refusedRun' | 'failedRun', count: number) =>
    count > 0 && m(key, { count: format.format(count) })

  return [
    m('doneCount', { count: format.format(run.done) }),
    counted('skippedNotApplicable', run.not_applicable),
    counted('skippedGone', run.gone),
    counted('refusedRun', run.refused),
    counted('failedRun', run.failed),
    run.problem || (run.state === 'stopped' && m('runCancelled')),
  ]
    .filter(Boolean)
    .join(' ')
}
