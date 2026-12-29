import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, useEffect } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type Api, createApi } from '../api/client'
import { ApiContext } from '../api/queries'
import { useExport, type Wanted } from './useExport'
import { Watching } from '../tasks/watching'

const notice = vi.fn()
vi.mock('../shell/Notices', () => ({ useNotice: () => notice }))

const fetched = vi.fn<typeof fetch>()
const saved: { name: string; text: Promise<string> }[] = []
let held: Blob
const wanted: Wanted = {
  query: { tab: 'live', search: 'ch', filter: ['stock:1..', 'stock:..9'], sort: '-name' },
  columns: ['name', 'stock'],
  done: 'Exported 2 products.',
  preparing: 'Preparing 48,210 products. You’ll be told when the file is ready.',
}
const watch = vi.fn()

let root: Root
let exporting: ReturnType<typeof useExport>

function Held() {
  const now = useExport('products')
  useEffect(() => {
    exporting = now
  })

  return null
}

beforeEach(async () => {
  document.head.innerHTML = '<meta name="csrf-token" content="first">'
  vi.stubGlobal('fetch', fetched)
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  URL.createObjectURL = (blob: Blob | MediaSource) => {
    held = blob as Blob

    return 'blob:held'
  }
  URL.revokeObjectURL = () => {}
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push({ name: this.download, text: held.text() })
  })
  const api: Api = createApi('/admin/api/v1')
  root = createRoot(document.createElement('div'))
  await act(async () =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        createElement(ApiContext, { value: api }, createElement(Watching, { value: watch }, createElement(Held))),
      ),
    ),
  )
})

afterEach(async () => {
  await act(async () => root.unmount())
  saved.length = 0
  fetched.mockReset()
  notice.mockReset()
  watch.mockReset()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const file = (body: BodyInit, disposition = 'attachment; filename="products-2026-12-29.csv"') =>
  new Response(body, { status: 200, headers: { 'Content-Type': 'text/csv', 'Content-Disposition': disposition } })

async function start(what: Wanted = wanted) {
  await act(async () => {
    await exporting.start('csv', what)
  })
}

describe('useExport', () => {
  it('sends the list as it is and saves the answer under the server’s name', async () => {
    fetched.mockResolvedValueOnce(file('Name\r\nchair\r\n'))

    await start()

    const [url, init] = fetched.mock.calls[0] ?? []
    expect(url).toBe('/admin/api/v1/resources/products/export?tab=live&search=ch&filter=stock%3A1..&filter=stock%3A..9&sort=-name')
    expect(init?.method).toBe('POST')
    expect(new Headers(init?.headers).get('X-CSRF-TOKEN')).toBe('first')
    expect(JSON.parse(String(init?.body))).toEqual({ format: 'csv', columns: ['name', 'stock'] })
    expect(saved.map((one) => one.name)).toEqual(['products-2026-12-29.csv'])
    await expect(saved[0]?.text).resolves.toBe('Name\r\nchair\r\n')
    expect(notice.mock.calls).toEqual([[undefined], ['Exported 2 products.']])
  })

  it('follows a file that was queued instead of answered', async () => {
    fetched.mockResolvedValueOnce(new Response('{"id":7,"state":"waiting"}', { status: 202, headers: { 'Content-Type': 'application/json' } }))

    await start()

    expect(saved).toEqual([])
    expect(watch.mock.calls).toEqual([['exports', 7]])
    // It asks nothing of the reader, so it leaves by itself.
    expect(notice).toHaveBeenLastCalledWith(wanted.preparing, { asks: false, link: { href: '/tasks', label: 'Background tasks' } })
  })

  it('sends a selection’s keys', async () => {
    fetched.mockResolvedValueOnce(file('Name\r\n'))

    await start({ ...wanted, keys: ['3', '1'] })

    expect(JSON.parse(String(fetched.mock.calls[0]?.[1]?.body))).toEqual({ format: 'csv', columns: ['name', 'stock'], keys: ['3', '1'] })
  })

  it.each([
    [
      'a file cut short',
      () =>
        file(
          new ReadableStream({
            start(stream) {
              stream.enqueue(new TextEncoder().encode('Name\r\nch'))
              stream.error(new TypeError('network'))
            },
          }),
        ),
      'The export was cut short. Try again.',
    ],
    [
      'a refusal',
      () => new Response('{"message":"More than 2 records match.","errors":{"export":["More than 2 records match."]}}', { status: 422 }),
      'More than 2 records match.',
    ],
    ['a proxy’s page', () => new Response('<html>', { status: 502 }), "The server answered with something the panel can't read (502)."],
  ])('says %s and saves nothing', async (_name, answer, message) => {
    fetched.mockResolvedValueOnce(answer())

    await start()

    expect(saved).toEqual([])
    expect(notice).toHaveBeenLastCalledWith(message, { asks: true })
  })

  it('says the server can’t be reached', async () => {
    fetched.mockRejectedValueOnce(new TypeError('offline'))

    await start()

    expect(saved).toEqual([])
    expect(notice).toHaveBeenLastCalledWith(expect.stringContaining('reach'), { asks: true })
  })

  it('is busy while it runs, and starts no second one', async () => {
    let answer: (response: Response) => void = () => {}
    fetched.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)))
    let first: Promise<void> | undefined
    await act(async () => {
      first = exporting.start('csv', wanted)
    })

    expect(exporting.busy).toBe(true)
    await start()
    expect(fetched).toHaveBeenCalledTimes(1)

    await act(async () => {
      answer(file('Name\r\n'))
      await first
    })
    expect(exporting.busy).toBe(false)
    expect(saved).toHaveLength(1)
  })
})
