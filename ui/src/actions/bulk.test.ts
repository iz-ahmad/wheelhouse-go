import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { type BulkResult, type Part, runParts, type Sum } from './bulk'
import type { Selection } from './selection'

const answer = (change: Partial<BulkResult> = {}): BulkResult => ({
  done: 0,
  not_applicable: 0,
  gone: 0,
  failures: [],
  handled: 0,
  rest: [],
  next: '',
  stopped: false,
  ...change,
})
const picked = (n: number): Selection => ({ all: false, keys: new Map(Array.from({ length: n }, (_, i) => [String(i + 1), ''])) })
const matching = { tab: 'drafts', search: '', filter: ['status:draft'], count: 0, left: 0 }
const done = (part: Part) => answer({ done: part.keys?.length ?? 0, handled: part.keys?.length ?? 0 })

async function run(
  selection: Selection,
  send: (part: Part, call: number) => BulkResult | Error,
  stop = new AbortController(),
  onWait: (waiting: boolean) => void = () => {},
) {
  const sent: Part[] = []
  const seen: Sum[] = []
  const sum = await runParts(
    (part) => {
      sent.push(part)
      const out = send(part, sent.length)

      return out instanceof Error ? Promise.reject(out) : Promise.resolve(out)
    },
    selection,
    matching,
    stop.signal,
    (now) => seen.push(now),
    onWait,
  )

  return { sent, seen, sum }
}

describe('a run that meets the limit on changes', () => {
  afterEach(() => vi.useRealTimers())
  const busy = (retryAfter?: number) => new ApiError(429, 'Too Many Attempts.', {}, undefined, retryAfter)

  it('waits as long as asked and sends the same part again', async () => {
    vi.useFakeTimers()
    const asked: Part[] = []
    const waits: boolean[] = []
    const going = run(
      picked(150),
      (part, call) => {
        asked.push(part)

        return call === 1 || call === 3 ? busy(7) : done(part)
      },
      new AbortController(),
      (waiting) => waits.push(waiting),
    )

    await vi.advanceTimersByTimeAsync(6_999)
    expect(asked).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(asked).toHaveLength(3)
    await vi.advanceTimersByTimeAsync(7_000)

    const { sum } = await going
    expect(asked.map((part) => part.keys?.[0])).toEqual(['1', '1', '101', '101'])
    expect(sum).toMatchObject({ done: 150, unsure: 0, pending: [], end: 'finished' })
    expect(waits).toEqual([true, false, true, false])
  })

  it.each([
    [3600, 60_000],
    [undefined, 10_000],
  ])('asked to wait %s seconds, waits %s ms', async (retryAfter, waited) => {
    vi.useFakeTimers()
    const asked: Part[] = []
    const going = run(picked(1), (part, call) => {
      asked.push(part)

      return call === 1 ? busy(retryAfter) : done(part)
    })

    await vi.advanceTimersByTimeAsync(waited - 1)
    expect(asked).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)

    await expect(going).resolves.toMatchObject({ sum: { done: 1, end: 'finished' } })
  })

  it('ends the wait when told to stop, keeping what wasn’t sent', async () => {
    const stop = new AbortController()
    const { sent, sum } = await run(picked(150), () => busy(60), stop, (waiting) => waiting && stop.abort())

    expect(sent).toHaveLength(1)
    expect(sum).toMatchObject({ done: 0, unsure: 0, end: 'cancelled' })
    expect(sum.pending).toHaveLength(150)
  })
})

describe('runParts over picked keys', () => {
  it('sends a hundred at a time and adds up the answers', async () => {
    const { sent, seen, sum } = await run(picked(250), done)
    expect(sent.map((part) => part.keys?.length)).toEqual([100, 100, 50])
    expect(sent[2]?.keys?.[0]).toBe('201')
    expect(sum).toMatchObject({ done: 250, unsure: 0, end: 'finished', pending: [] })
    expect(seen.map((now) => now.done)).toEqual([100, 200, 250])
  })

  it('sends what a part didn’t reach again, first', async () => {
    const { sent, sum } = await run(picked(150), (part, call) =>
      call === 1 ? answer({ done: 40, handled: 40, rest: part.keys?.slice(40) ?? [] }) : done(part),
    )
    expect(sent.map((part) => part.keys?.[0])).toEqual(['1', '41', '141'])
    expect(sum).toMatchObject({ done: 150, end: 'finished' })
  })

  it('adds up what was skipped and refused', async () => {
    const failure = { key: '3', title: 'Desk lamp', message: 'No.' }
    const { sum } = await run(picked(150), () => answer({ done: 1, not_applicable: 2, gone: 3, failures: [failure], handled: 100 }))
    expect(sum).toMatchObject({ done: 2, notApplicable: 4, gone: 6, failures: [failure, failure] })
  })

  it('ends when the server stops a run, keeping what wasn’t done', async () => {
    // The server answers at once, with no rest, when a record fails unexpectedly.
    const { sent, sum } = await run(picked(250), () => answer({ done: 1, handled: 1, stopped: true }))
    expect(sent).toHaveLength(1)
    expect(sum).toMatchObject({ done: 1, unsure: 0, end: 'stopped' })
    expect(sum.pending).toHaveLength(249)
  })

  it('stops between parts when told to', async () => {
    const stop = new AbortController()
    const { sent, sum } = await run(
      picked(250),
      (part) => {
        stop.abort()

        return done(part)
      },
      stop,
    )
    expect(sent).toHaveLength(1)
    expect(sum).toMatchObject({ done: 100, end: 'cancelled' })
    expect(sum.pending).toHaveLength(150)
  })

  it.each([
    ['no answer', new ApiError(0, 'Unreachable.')],
    ['a server error', new ApiError(500, 'Broken.')],
    ['an answer it can’t read', new ApiError(200, 'What?')],
  ])('never sends a part twice after %s, and counts it as unsure', async (_, lost) => {
    const { sent, sum } = await run(picked(250), (part, call) => (call === 2 ? lost : done(part)))
    expect(sent).toHaveLength(2)
    expect(sum).toMatchObject({ done: 100, unsure: 100, end: 'lost' })
    expect(sum.pending).toHaveLength(50)
  })

  it('throws what kept the first part from running at all', async () => {
    for (const status of [403, 409, 419, 422, 503]) {
      await expect(run(picked(3), () => new ApiError(status, 'No.'))).rejects.toMatchObject({ status })
    }
  })

  it('gives no words of the server’s for a session that ended partway', async () => {
    const { sum } = await run(picked(250), (part, call) => (call === 2 ? new ApiError(401, 'Unauthenticated.') : done(part)))
    expect(sum).toMatchObject({ done: 100, unsure: 0, end: 'stopped' })
    expect(sum.why).toBeUndefined()
    expect(sum.pending).toHaveLength(150)
  })

  it('ends, saying why, when a later part is refused', async () => {
    const { sum } = await run(picked(250), (part, call) => (call === 2 ? new ApiError(503, 'Slow down.') : done(part)))
    expect(sum).toMatchObject({ done: 100, unsure: 0, end: 'stopped', why: 'Slow down.' })
    expect(sum.pending).toHaveLength(150)
  })
})

describe('runParts over all that match', () => {
  const all: Selection = { all: true, count: 230 }

  it('carries the next key and how many are left', async () => {
    const { sent, sum } = await run(all, (_, call) => answer({ done: 100, handled: call === 3 ? 30 : 100, next: call === 3 ? '' : `k${call}` }))
    expect(sent.map((part) => part.matching)).toEqual([
      { ...matching, count: 230, left: 230 },
      { ...matching, count: 230, left: 130, after: 'k1' },
      { ...matching, count: 230, left: 30, after: 'k2' },
    ])
    expect(sum.end).toBe('finished')
    expect(sum.pending).toEqual([])
  })

  it('counts at most what was left as unsure', async () => {
    const lost = new ApiError(0, 'Unreachable.')
    const { sum } = await run(all, (_, call) => (call === 3 ? lost : answer({ done: 100, handled: 100, next: `k${call}` })))
    expect(sum).toMatchObject({ done: 200, unsure: 30, end: 'lost' })
  })
})
