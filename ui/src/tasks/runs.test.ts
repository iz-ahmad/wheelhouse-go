import { describe, expect, it } from 'vitest'
import type { ApiRun } from '../api/queries'
import { outcome, unfinished } from './runs'

const run = (over: Partial<ApiRun>): ApiRun => ({
  id: 1,
  resource: 'products',
  label: 'Products',
  action: 'publish',
  action_label: 'Publish',
  state: 'done',
  problem: '',
  total: 0,
  handled: 0,
  done: 0,
  not_applicable: 0,
  gone: 0,
  refused: 0,
  failed: 0,
  refusals: [],
  createdAt: '2030-01-02T09:30:00Z',
  slow: false,
  ...over,
})

describe('outcome', () => {
  it('says each count that there is, in the reader’s digits', () => {
    expect(outcome(run({ done: 41_200, refused: 12, failed: 3 }), 'en')).toBe('41,200 done. 12 refused. 3 failed.')
    expect(outcome(run({ done: 1, not_applicable: 2, gone: 1 }), 'en')).toBe(
      '1 done. Skipped as the action doesn’t apply: 2. 1 skipped: no longer there.',
    )
    expect(outcome(run({ done: 41_200 }), 'de')).toBe('41.200 done.')
  })

  it('says that nothing was done', () => {
    expect(outcome(run({}), 'en')).toBe('0 done.')
  })

  it('says how a run that was stopped or failed ended', () => {
    expect(outcome(run({ state: 'stopped', done: 100 }), 'en')).toBe('100 done. Stopped. The rest weren’t changed.')
    expect(outcome(run({ state: 'stopped', problem: 'You may no longer do this.' }), 'en')).toBe('0 done. You may no longer do this.')
    expect(outcome(run({ state: 'failed', done: 5, failed: 10, problem: 'It couldn’t go on.' }), 'en')).toBe(
      '5 done. 10 failed. It couldn’t go on.',
    )
  })
})

describe('unfinished', () => {
  it('is a run that waits or runs', () => {
    expect(['waiting', 'running', 'done', 'stopped', 'failed'].map((state) => unfinished({ state } as ApiRun))).toEqual([true, true, false, false, false])
  })
})
