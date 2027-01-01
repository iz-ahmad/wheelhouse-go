import { m } from '../messages'
import type { paths } from './schema'

/** status is 0 when no answer arrived. */
export class ApiError extends Error {
  readonly status: number
  readonly errors: Record<string, string[]>
  /** The whole answer, for what else it carries. */
  readonly body: unknown
  /** How many seconds a limit asks to wait. */
  readonly retryAfter: number | undefined

  constructor(status: number, message: string, errors: Record<string, string[]> = {}, body?: unknown, retryAfter?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.errors = errors
    this.body = body
    this.retryAfter = retryAfter
  }
}

type PathsWith<Method extends string> = {
  [P in keyof paths]: paths[P] extends Record<Method, object> ? P : never
}[keyof paths]
type GetPath = PathsWith<'get'>
type PostPath = PathsWith<'post'>
type PutPath = PathsWith<'put'>
type PatchPath = PathsWith<'patch'>
type DeletePath = PathsWith<'delete'>

type Operation<P extends keyof paths, Method extends keyof paths[P]> = NonNullable<paths[P][Method]>
type Json<T> = T extends { content: { 'application/json': infer Body } } ? Body : never
type Answered<T, Status extends number> = T extends { responses: infer Responses }
  ? Status extends keyof Responses
    ? Json<Responses[Status]>
    : never
  : never
// A route with nothing to say answers 204.
type Saved<T> = [Answered<T, 200>] extends [never] ? void : Answered<T, 200>
// A new record answers 201, an action 200 and a run for later 202.
type Posted<T> = Answered<T, 200> | Answered<T, 201> | Answered<T, 202>
type BodyOf<T> = T extends { requestBody?: infer Body } ? Json<NonNullable<Body>> : never
// A route that takes no body is sent none.
type Sent<T> = [BodyOf<T>] extends [never] ? undefined : BodyOf<T>
type ParamsOf<T> = T extends { parameters: { path?: infer Params } } ? Params : never
export type QueryOf<P extends GetPath> = paths[P] extends { get: { parameters: { query?: infer Query } } } ? Query : never

export interface GetOptions<P extends GetPath> {
  params?: ParamsOf<Operation<P, 'get'>>
  query?: QueryOf<P>
  signal?: AbortSignal
}

export interface SendOptions<T> {
  params?: ParamsOf<T>
  query?: T extends { parameters: { query?: infer Query } } ? Query : never
  /** Only checks the named inputs, and writes nothing. */
  validateOnly?: string
  signal?: AbortSignal
}

type FilePath = '/resources/{resource}/export'

export interface FileOptions<T> {
  params?: ParamsOf<T>
  query?: T extends { parameters: { query?: infer Query } } ? Query : never
  signal?: AbortSignal
}

export interface Download {
  blob: Blob
  /** What the server calls it. */
  name: string
}

/** What a worker will write instead of what was asked for. */
export interface Queued<T> {
  queued: T
}

export interface Api {
  /** Posts for a file. Its download has no time limit, and one cut short is an error. */
  file<P extends FilePath>(
    path: P,
    body: BodyOf<Operation<P, 'post'>>,
    options?: FileOptions<Operation<P, 'post'>>,
  ): Promise<Download | Queued<Answered<Operation<P, 'post'>, 202>>>
  get<P extends GetPath>(path: P, options?: GetOptions<P>): Promise<Answered<Operation<P, 'get'>, 200>>
  post<P extends PostPath>(path: P, body: Sent<Operation<P, 'post'>>, options?: SendOptions<Operation<P, 'post'>>): Promise<Posted<Operation<P, 'post'>>>
  put<P extends PutPath>(path: P, body: BodyOf<Operation<P, 'put'>>, options?: SendOptions<Operation<P, 'put'>>): Promise<Saved<Operation<P, 'put'>>>
  patch<P extends PatchPath>(path: P, body: BodyOf<Operation<P, 'patch'>>, options?: SendOptions<Operation<P, 'patch'>>): Promise<Saved<Operation<P, 'patch'>>>
  delete<P extends DeletePath>(path: P, options?: SendOptions<Operation<P, 'delete'>>): Promise<void>
}

export function createApi(apiBase: string, timeout = 20_000, fileTimeout = 120_000): Api {
  // Rejects with the caller's reason when the caller gave up, which is no error.
  async function send(url: string, init: RequestInit, given?: AbortSignal, writes = false) {
    const slow = AbortSignal.timeout(timeout)
    const signal = given ? AbortSignal.any([given, slow]) : slow
    const lost = () => {
      given?.throwIfAborted()

      return new ApiError(0, m(slow.aborted ? (writes ? 'tooSlowChange' : 'tooSlow') : 'unreachable'))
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

  async function write(
    method: string,
    path: string,
    content: unknown,
    { params, query, validateOnly, signal }: SendOptions<object> = {},
  ): Promise<unknown> {
    const headers: Record<string, string> = {}
    if (content !== undefined) {
      headers['Content-Type'] = 'application/json'
    }
    if (validateOnly !== undefined) {
      headers.Precognition = 'true'
      headers['Precognition-Validate-Only'] = validateOnly
    }
    const init = { method, headers, body: content === undefined ? undefined : JSON.stringify(content) }
    const { response, body } = await send(address(path, params, query), init, signal, validateOnly === undefined)
    if (!response.ok || (body === undefined && response.status !== 204)) {
      throw failure(response, body)
    }

    return body
  }

  async function file<T>(path: string, content: unknown, { params, query, signal: given }: FileOptions<object> = {}): Promise<Download | Queued<T>> {
    // The server writes a file before it answers. The limit is on that wait, not on the download.
    const waiting = new AbortController()
    const slow = setTimeout(() => waiting.abort(), fileTimeout)
    const signal = given ? AbortSignal.any([given, waiting.signal]) : waiting.signal
    const lost = (key: 'tooSlow' | 'unreachable' | 'exportCut') => {
      given?.throwIfAborted()

      return new ApiError(0, m(key))
    }

    let response: Response
    try {
      response = await fetch(apiBase + address(path, params, query), {
        method: 'POST',
        body: JSON.stringify(content),
        signal,
        credentials: 'same-origin',
        headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-CSRF-TOKEN': csrfToken() },
      })
    } catch {
      throw lost(waiting.signal.aborted ? 'tooSlow' : 'unreachable')
    } finally {
      clearTimeout(slow)
    }
    if (!response.ok) {
      throw failure(response, await response.json().catch(() => undefined))
    }
    if (response.status === 202) {
      return { queued: (await response.json()) as T }
    }
    const name = /filename="?([^";]+)/.exec(response.headers.get('Content-Disposition') ?? '')?.[1]
    // A page where a file was due, such as a proxy's, is not saved as one.
    if (name === undefined) {
      throw failure(response, undefined)
    }
    try {
      return { blob: await response.blob(), name }
    } catch {
      throw lost('exportCut')
    }
  }

  return {
    file: (path, content, options) => file(path, content, options as FileOptions<object>),
    async get(path, { params, query, signal } = {}) {
      const { response, body } = await send(address(path, params, query), {}, signal)
      if (response.ok && body !== undefined) {
        return body as never
      }

      throw failure(response, body)
    },
    post: (path, content, options) => write('POST', path, content, options as SendOptions<object>) as never,
    put: (path, content, options) => write('PUT', path, content, options as SendOptions<object>) as never,
    patch: (path, content, options) => write('PATCH', path, content, options as SendOptions<object>) as never,
    delete: (path, options) => write('DELETE', path, undefined, options as SendOptions<object>) as never,
  }
}

function address(path: string, params: unknown, query: unknown): string {
  const filled = Object.entries((params ?? {}) as object).reduce(
    (out, [name, value]) => out.replace(`{${name}}`, encodeURIComponent(String(value))),
    path,
  )
  const search = new URLSearchParams(
    Object.entries((query ?? {}) as object)
      .flatMap(([name, value]) => (Array.isArray(value) ? value : [value]).map((one) => [name, one] as const))
      .filter(([, value]) => value !== undefined && value !== '')
      .map(([name, value]) => [name, String(value)]),
  ).toString()

  return search === '' ? filled : `${filled}?${search}`
}

// Read on each call: signing in again replaces the token.
export function csrfToken(): string {
  return document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
}

function failure(response: Response, body: unknown): ApiError {
  // The framework answers a stale token with 403. It means the session changed,
  // so it is told apart here, under the status other frameworks use for it.
  const status = response.status === 403 && response.headers.get('X-CSRF-Error') ? 419 : response.status
  // A date instead of seconds is left out: the clocks may differ.
  const seconds = Number(response.headers.get('Retry-After'))
  const wait = seconds > 0 ? seconds : undefined
  if (typeof body === 'object' && body !== null && 'message' in body && typeof body.message === 'string') {
    const errors = 'errors' in body ? (body.errors as Record<string, string[]>) : {}

    return new ApiError(status, body.message, errors, body, wait)
  }

  return new ApiError(status, m('badAnswer', { status }), {}, undefined, wait)
}
