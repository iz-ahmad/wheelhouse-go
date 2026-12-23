import { m } from '../messages'
import type { paths } from './schema'

/** A request that didn't succeed. status is 0 when no answer arrived. */
export class ApiError extends Error {
  readonly status: number
  /** What is wrong with each input, on 422. */
  readonly errors: Record<string, string[]>

  constructor(status: number, message: string, errors: Record<string, string[]> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.errors = errors
  }
}

type GetPath = { [P in keyof paths]: paths[P] extends { get: object } ? P : never }[keyof paths]

type Answer<P extends GetPath> = paths[P] extends {
  get: { responses: { 200: { content: { 'application/json': infer Body } } } }
}
  ? Body
  : never

export interface Api {
  get<P extends GetPath>(path: P): Promise<Answer<P>>
}

/** The panel's API at apiBase. A request is given up after timeout ms. */
export function createApi(apiBase: string, timeout = 20_000): Api {
  return {
    async get<P extends GetPath>(path: P): Promise<Answer<P>> {
      const signal = AbortSignal.timeout(timeout)
      let response: Response
      try {
        response = await fetch(apiBase + path, {
          signal,
          credentials: 'same-origin',
          headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrfToken() },
        })
      } catch {
        throw new ApiError(0, m(signal.aborted ? 'tooSlow' : 'unreachable'))
      }

      const body: unknown = await response.json().catch(() => undefined)
      if (body === undefined && signal.aborted) {
        throw new ApiError(0, m('tooSlow'))
      }
      if (response.ok && body !== undefined) {
        return body as Answer<P>
      }

      throw failure(response.status, body)
    },
  }
}

// Read on each call: signing in again replaces the token.
function csrfToken(): string {
  return document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
}

function failure(status: number, body: unknown): ApiError {
  if (typeof body === 'object' && body !== null && 'message' in body && typeof body.message === 'string') {
    const errors = 'errors' in body ? (body.errors as Record<string, string[]>) : {}

    return new ApiError(status, body.message, errors)
  }

  return new ApiError(status, m('badAnswer', { status }))
}
