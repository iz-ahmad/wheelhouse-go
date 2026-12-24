import { m } from '../messages'
import type { paths } from './schema'

/** status is 0 when no answer arrived. */
export class ApiError extends Error {
  readonly status: number
  readonly errors: Record<string, string[]>

  constructor(status: number, message: string, errors: Record<string, string[]> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.errors = errors
  }
}

type GetPath = { [P in keyof paths]: paths[P] extends { get: object } ? P : never }[keyof paths]
type PutPath = { [P in keyof paths]: paths[P] extends { put: object } ? P : never }[keyof paths]

type Answer<P extends GetPath> = paths[P] extends {
  get: { responses: { 200: { content: { 'application/json': infer Body } } } }
}
  ? Body
  : never
type PathParams<P extends GetPath> = paths[P] extends { get: { parameters: { path: infer Params } } } ? Params : never
export type QueryOf<P extends GetPath> = paths[P] extends { get: { parameters: { query?: infer Query } } } ? Query : never
type BodyOf<P extends PutPath> = paths[P] extends {
  put: { requestBody?: { content: { 'application/json': infer Body } } }
}
  ? Body
  : never

export interface GetOptions<P extends GetPath> {
  params?: PathParams<P>
  query?: QueryOf<P>
  signal?: AbortSignal
}

export interface Api {
  get<P extends GetPath>(path: P, options?: GetOptions<P>): Promise<Answer<P>>
  put<P extends PutPath>(path: P, body: BodyOf<P>): Promise<void>
}

export function createApi(apiBase: string, timeout = 20_000): Api {
  // Rejects with the caller's reason when the caller gave up, which is no error.
  async function send(url: string, init: RequestInit, given?: AbortSignal) {
    const slow = AbortSignal.timeout(timeout)
    const signal = given ? AbortSignal.any([given, slow]) : slow
    const lost = () => {
      given?.throwIfAborted()

      return new ApiError(0, m(slow.aborted ? 'tooSlow' : 'unreachable'))
    }

    let response: Response
    try {
      response = await fetch(apiBase + url, {
        ...init,
        signal,
        credentials: 'same-origin',
        headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrfToken(), ...init.headers },
      })
    } catch {
      throw lost()
    }

    const body: unknown = await response.json().catch(() => undefined)
    if (body === undefined && signal.aborted) {
      throw lost()
    }

    return { response, body }
  }

  return {
    async get<P extends GetPath>(path: P, { params, query, signal }: GetOptions<P> = {}): Promise<Answer<P>> {
      const { response, body } = await send(address(path, params, query), {}, signal)
      if (response.ok && body !== undefined) {
        return body as Answer<P>
      }

      throw failure(response.status, body)
    },

    async put<P extends PutPath>(path: P, content: BodyOf<P>): Promise<void> {
      const { response, body } = await send(path, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(content),
      })
      if (!response.ok) {
        throw failure(response.status, body)
      }
    },
  }
}

function address(path: string, params: unknown, query: unknown): string {
  const filled = Object.entries((params ?? {}) as object).reduce(
    (out, [name, value]) => out.replace(`{${name}}`, encodeURIComponent(String(value))),
    path,
  )
  const search = new URLSearchParams(
    Object.entries((query ?? {}) as object)
      .filter(([, value]) => value !== undefined && value !== '')
      .map(([name, value]) => [name, String(value)]),
  ).toString()

  return search === '' ? filled : `${filled}?${search}`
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
