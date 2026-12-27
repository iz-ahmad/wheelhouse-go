import { ApiError } from '../api/client'
import type { components } from '../api/schema'
import type { Selection } from './selection'

export type ApiMatching = components['schemas']['ApiMatching']
export type ApiFailure = components['schemas']['ApiBulkFailure']
export type BulkResult = components['schemas']['ApiBulkResult']
export type Part = { keys?: string[]; matching?: ApiMatching }

// What one request may hold.
const most = 100

export interface Sum {
  done: number
  notApplicable: number
  gone: number
  failures: ApiFailure[]
  /** Sent in a part that got no answer: done or not. */
  unsure: number
  /** Picked keys that were never sent. */
  pending: string[]
  end: 'finished' | 'stopped' | 'cancelled' | 'lost'
  /** What kept a later part from running. */
  why?: string
}

// No answer, a fault or one that can't be read leaves open whether the part ran.
function mayHaveRun(error: unknown): boolean {
  if (!(error instanceof ApiError)) return true

  return error.status < 400 || (error.status >= 500 && error.status !== 503)
}

/**
 * Sends one part after another, and never one a second time. It rejects when the
 * first part was refused, so that nothing ran at all.
 */
export async function runParts(
  send: (part: Part) => Promise<BulkResult>,
  selection: Selection,
  matching: ApiMatching,
  signal: AbortSignal,
  onProgress: (sum: Sum) => void,
): Promise<Sum> {
  const queue = selection.all ? [] : [...selection.keys.keys()]
  let left = selection.all ? selection.count : 0
  let after: string | undefined
  let sum: Sum = { done: 0, notApplicable: 0, gone: 0, failures: [], unsure: 0, pending: [], end: 'finished' }
  const ended = (end: Sum['end'], why?: string): Sum => ({ ...sum, end, pending: queue, ...(why !== undefined && { why }) })

  for (let first = true; ; first = false) {
    const keys = selection.all ? undefined : queue.splice(0, most)
    const part: Part = keys
      ? { keys }
      : { matching: { ...matching, count: selection.all ? selection.count : 0, left, ...(after !== undefined && { after }) } }
    let result: BulkResult
    try {
      result = await send(part)
    } catch (error) {
      if (mayHaveRun(error)) {
        sum = { ...sum, unsure: keys ? keys.length : Math.min(most, left) }

        return ended('lost')
      }
      if (first) throw error
      queue.unshift(...(keys ?? []))
      // The panel says that a session ended, over everything.
      const session = error instanceof ApiError && (error.status === 401 || error.status === 419)

      return ended('stopped', session ? undefined : error instanceof Error ? error.message : String(error))
    }
    // A stopped run says no rest: what it didn't deal with is what follows.
    queue.unshift(...(result.stopped ? (keys?.slice(result.handled) ?? []) : result.rest))
    left -= result.handled
    after = result.next
    sum = {
      ...sum,
      done: sum.done + result.done,
      notApplicable: sum.notApplicable + result.not_applicable,
      gone: sum.gone + result.gone,
      failures: [...sum.failures, ...result.failures],
    }
    onProgress(sum)

    if (result.stopped) return ended('stopped')
    if (selection.all ? result.next === '' : queue.length === 0) return ended('finished')
    if (signal.aborted) return ended('cancelled')
  }
}
