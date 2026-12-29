import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, createApi } from './client'

const api = createApi('/admin/api/v1')
const fetched = vi.fn<typeof fetch>()

function answer(status: number, body: string, type = 'application/json') {
  fetched.mockResolvedValueOnce(new Response(body, { status, headers: { 'Content-Type': type } }))
}

async function failure(): Promise<ApiError> {
  const error = await api.get('/meta').then(
    () => undefined,
    (reason: unknown) => reason,
  )
  expect(error).toBeInstanceOf(ApiError)
  return error as ApiError
}

beforeEach(() => {
  document.head.innerHTML = '<meta name="csrf-token" content="first">'
  vi.stubGlobal('fetch', fetched)
})

afterEach(() => {
  fetched.mockReset()
  vi.unstubAllGlobals()
})

describe('api.get', () => {
  it('asks for JSON with the current CSRF token on each call', async () => {
    const meta = { version: '0.1.0', brand: 'Acme', path: '/admin', locale: 'en' }
    answer(200, JSON.stringify(meta))
    answer(200, JSON.stringify(meta))

    await expect(api.get('/meta')).resolves.toEqual(meta)
    document.querySelector('meta')?.setAttribute('content', 'second')
    await api.get('/meta')

    const headers = fetched.mock.calls.map(([, init]) => new Headers(init?.headers))
    expect(fetched.mock.calls[0]?.[0]).toBe('/admin/api/v1/meta')
    expect(fetched.mock.calls[0]?.[1]?.credentials).toBe('same-origin')
    expect(headers.map((h) => h.get('Accept'))).toEqual(['application/json', 'application/json'])
    expect(headers.map((h) => h.get('X-CSRF-TOKEN'))).toEqual(['first', 'second'])
  })

  it('carries the server’s message on a 401', async () => {
    answer(401, '{"message":"Unauthenticated."}')

    await expect(failure()).resolves.toMatchObject({ status: 401, message: 'Unauthenticated.', errors: {} })
  })

  it('carries the field errors of a 422', async () => {
    answer(422, '{"message":"Invalid.","errors":{"title":["Too long."]}}')

    await expect(failure()).resolves.toMatchObject({ status: 422, errors: { title: ['Too long.'] } })
  })

  it.each([
    ['a 502 page from a proxy', 502, '<html>Bad gateway</html>'],
    ['a sign-in page where JSON was due', 200, '<html>Sign in</html>'],
  ])('says it can’t read %s', async (_name, status, body) => {
    answer(status, body, 'text/html')

    const error = await failure()
    expect(error.status).toBe(status)
    expect(error.message).toBe(`The server answered with something the panel can't read (${status}).`)
  })

  it('says the server can’t be reached when the request never arrives', async () => {
    fetched.mockRejectedValueOnce(new TypeError('Failed to fetch'))

    await expect(failure()).resolves.toMatchObject({
      status: 0,
      message: "The server can't be reached. Check your connection.",
    })
  })
})

describe('a server that is too slow', () => {
  const stalled: typeof fetch = (_url, init) =>
    new Promise((_resolve, reject) => init?.signal?.addEventListener('abort', () => reject(init.signal?.reason)))

  it('is said in words instead of loading forever', async () => {
    fetched.mockImplementationOnce(stalled)

    await expect(createApi('/admin/api/v1', 10).get('/meta')).rejects.toMatchObject({
      status: 0,
      message: 'The server is taking too long to answer. Check your connection and try again.',
    })
  })

  it('isn’t an invitation to send a change again', async () => {
    fetched.mockImplementationOnce(stalled)

    await expect(createApi('/admin/api/v1', 10).post('/resources/{resource}/actions/{action}', {}, { params: { resource: 'products', action: 'publish' } })).rejects.toMatchObject({
      status: 0,
      message: 'The server is taking too long to answer. It may still finish, so check before you try again.',
    })
  })

  it('is only a lost check when nothing would have been written', async () => {
    fetched.mockImplementationOnce(stalled)

    await expect(createApi('/admin/api/v1', 10).post('/resources/{resource}/records', {}, { params: { resource: 'products' }, validateOnly: 'name' })).rejects.toMatchObject({
      message: 'The server is taking too long to answer. Check your connection and try again.',
    })
  })

  it('is said when the answer stops partway', async () => {
    fetched.mockImplementationOnce(async (_url, init) => {
      const body = new ReadableStream({
        start: (stream) => init?.signal?.addEventListener('abort', () => stream.error(init.signal?.reason)),
      })
      return new Response(body, { status: 200 })
    })

    await expect(createApi('/admin/api/v1', 10).get('/meta')).rejects.toMatchObject({
      status: 0,
      message: 'The server is taking too long to answer. Check your connection and try again.',
    })
  })
})

describe('a file, which the server writes before it answers', () => {
  const after = (ms: number): typeof fetch => (_url, init) =>
    new Promise((resolve, reject) => {
      init?.signal?.addEventListener('abort', () => reject(init.signal?.reason))
      setTimeout(() => resolve(new Response('Name', { headers: { 'Content-Disposition': 'attachment; filename="a.csv"' } })), ms)
    })
  const exported = (client: ReturnType<typeof createApi>) =>
    client.file('/resources/{resource}/export', { format: 'csv' }, { params: { resource: 'products' } })

  it('is waited for longer than other answers', async () => {
    fetched.mockImplementationOnce(after(50))

    await expect(exported(createApi('/admin/api/v1', 10))).resolves.toMatchObject({ name: 'a.csv' })
  })

  it('isn’t waited for without end', async () => {
    fetched.mockImplementationOnce(after(1000))

    await expect(exported(createApi('/admin/api/v1', 10, 10))).rejects.toMatchObject({
      message: 'The server is taking too long to answer. Check your connection and try again.',
    })
  })
})

describe('paths and queries', () => {
  it('fills the path and encodes what people type', async () => {
    answer(200, '{}')

    await api.get('/resources/{resource}/records', {
      params: { resource: 'blog posts/1' },
      query: { search: '50% & more #1', page: 2, sort: '-price' },
    })

    expect(fetched.mock.calls[0]?.[0]).toBe(
      '/admin/api/v1/resources/blog%20posts%2F1/records?search=50%25+%26+more+%231&page=2&sort=-price',
    )
  })

  it('repeats a parameter for each value of a list', async () => {
    answer(200, '{}')

    await api.get('/resources/{resource}/records', {
      params: { resource: 'posts' },
      query: { filter: ['status:live', 'status:draft', 'title:a & b'], tab: 'mine' },
    })

    expect(fetched.mock.calls[0]?.[0]).toBe(
      '/admin/api/v1/resources/posts/records?filter=status%3Alive&filter=status%3Adraft&filter=title%3Aa+%26+b&tab=mine',
    )
  })

  it('leaves out what is empty', async () => {
    answer(200, '{}')

    await api.get('/resources/{resource}/records', {
      params: { resource: 'posts' },
      query: { search: '', page: undefined },
    })

    expect(fetched.mock.calls[0]?.[0]).toBe('/admin/api/v1/resources/posts/records')
  })
})

describe('api.put', () => {
  it('sends JSON with the CSRF token and takes an empty answer', async () => {
    fetched.mockResolvedValueOnce(new Response(null, { status: 204 }))

    await expect(api.put('/preferences', { theme: 'dark', sidebar: 'open', shortcuts: 'on' })).resolves.toBeUndefined()

    const [url, init] = fetched.mock.calls[0] ?? []
    const headers = new Headers(init?.headers)
    expect(url).toBe('/admin/api/v1/preferences')
    expect(init?.method).toBe('PUT')
    expect(init?.credentials).toBe('same-origin')
    expect(headers.get('X-CSRF-TOKEN')).toBe('first')
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init?.body))).toEqual({ theme: 'dark', sidebar: 'open', shortcuts: 'on' })
  })

  it('carries the server’s message when refused', async () => {
    answer(422, '{"message":"Invalid.","errors":{"theme":["No such theme."]}}')

    await expect(api.put('/preferences', { theme: 'dark', sidebar: 'open', shortcuts: 'on' })).rejects.toMatchObject({
      status: 422,
      errors: { theme: ['No such theme.'] },
    })
  })
})

describe('a request the panel gave up on', () => {
  it('is not an error to show', async () => {
    fetched.mockImplementationOnce(
      (_url, init) =>
        new Promise((_resolve, reject) => init?.signal?.addEventListener('abort', () => reject(init.signal?.reason))),
    )
    const controller = new AbortController()

    const asked = api.get('/meta', { signal: controller.signal })
    controller.abort()

    await expect(asked).rejects.toMatchObject({ name: 'AbortError' })
    await expect(asked).rejects.not.toBeInstanceOf(ApiError)
  })
})

describe('api writes', () => {
  const sent = () => fetched.mock.calls[0] as [string, RequestInit & { headers: Record<string, string> }]

  it('posts JSON and answers with what was made', async () => {
    answer(201, '{"key":"7"}')

    await expect(api.post('/resources/{resource}/records', { name: 'Saw' }, { params: { resource: 'products' } })).resolves.toEqual({ key: '7' })

    const [url, init] = sent()
    expect(url).toBe('/admin/api/v1/resources/products/records')
    expect(init.method).toBe('POST')
    expect(init.body).toBe('{"name":"Saw"}')
    expect(init.headers['X-CSRF-TOKEN']).toBe('first')
  })

  it('answers a save with the record', async () => {
    answer(200, '{"key":"a/b"}')

    await expect(
      api.put('/resources/{resource}/records/{key}', {}, { params: { resource: 'codes', key: 'a/b' } }),
    ).resolves.toEqual({ key: 'a/b' })
    expect(sent()[0]).toBe('/admin/api/v1/resources/codes/records/a%2Fb')
  })

  it('deletes, with no answer to read', async () => {
    fetched.mockResolvedValueOnce(new Response(null, { status: 204 }))

    await expect(api.delete('/resources/{resource}/records/{key}', { params: { resource: 'products', key: '1' } })).resolves.toBeUndefined()
    expect(sent()[1].method).toBe('DELETE')
  })

  it('asks only to check the named inputs', async () => {
    fetched.mockResolvedValueOnce(new Response(null, { status: 204 }))

    await api.post('/resources/{resource}/records', {}, { params: { resource: 'products' }, validateOnly: 'name' })

    expect(sent()[1].headers).toMatchObject({ Precognition: 'true', 'Precognition-Validate-Only': 'name' })
  })

  it('keeps the field errors of a refusal', async () => {
    answer(422, '{"message":"Taken.","errors":{"name":["Taken."]}}')

    await expect(api.post('/resources/{resource}/records', {}, { params: { resource: 'products' } })).rejects.toMatchObject({
      status: 422,
      errors: { name: ['Taken.'] },
    })
  })
})

describe('api refusals that carry more', () => {
  it('keeps how long a limit asks to wait, in seconds', async () => {
    fetched.mockResolvedValueOnce(new Response('{"message":"Too Many Attempts."}', { status: 429, headers: { 'Retry-After': '7' } }))

    await expect(failure()).resolves.toMatchObject({ status: 429, retryAfter: 7 })
  })

  it.each([[{}], [{ 'Retry-After': 'Wed, 21 Oct 2026 07:28:00 GMT' }]])('has no wait where none is said in seconds', async (headers) => {
    fetched.mockResolvedValueOnce(new Response('{"message":"Too Many Attempts."}', { status: 429, headers }))

    expect((await failure()).retryAfter).toBeUndefined()
  })

  it('keeps the current record of a conflict', async () => {
    answer(409, '{"message":"Changed.","current":{"key":"1","version":"v2"}}')

    await expect(api.put('/resources/{resource}/records/{key}', {}, { params: { resource: 'products', key: '1' } })).rejects.toMatchObject({
      status: 409,
      body: { current: { key: '1', version: 'v2' } },
    })
  })

  it('takes a stale token for an ended session', async () => {
    fetched.mockResolvedValueOnce(new Response('{"message":"CSRF token mismatch."}', { status: 403, headers: { 'X-CSRF-Error': 'token-mismatch' } }))

    await expect(api.delete('/resources/{resource}/records/{key}', { params: { resource: 'products', key: '1' } })).rejects.toMatchObject({ status: 419 })
  })
})
