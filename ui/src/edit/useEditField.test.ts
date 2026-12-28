import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, useEffect } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type Api, createApi } from '../api/client'
import { ApiContext, type FormField } from '../api/queries'
import { useEditField } from './useEditField'

const fetched = vi.fn<typeof fetch>()
const price = { name: 'price', currency_input: 'price_currency' } as FormField
const record = { key: '1', title: 'Saw', version: 'v', values: {}, can_update: true, can_delete: true, actions: [] }

function answer(status: number, body: object, headers: Record<string, string> = {}) {
  fetched.mockResolvedValueOnce(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } }))
}

let root: Root
let edit: ReturnType<typeof useEditField>

function Held() {
  const now = useEditField('products', '1')
  useEffect(() => {
    edit = now
  })

  return null
}

beforeEach(async () => {
  vi.stubGlobal('fetch', fetched)
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  const api: Api = createApi('/admin/api/v1')
  root = createRoot(document.createElement('div'))
  await act(async () =>
    root.render(
      createElement(QueryClientProvider, { client: new QueryClient() }, createElement(ApiContext, { value: api }, createElement(Held))),
    ),
  )
})

afterEach(async () => {
  await act(async () => root.unmount())
  fetched.mockReset()
  vi.unstubAllGlobals()
})

async function save() {
  let result
  await act(async () => {
    result = await edit.save(price, { price: '2', price_currency: 'EUR' }, { price: '1', price_currency: 'EUR' })
  })

  return result
}

describe('useEditField', () => {
  it('sends the field, its new value and what was seen', async () => {
    answer(200, record)

    await expect(save()).resolves.toEqual({ kind: 'saved', record })
    const [url, init] = fetched.mock.calls[0] ?? []
    expect(url).toBe('/admin/api/v1/resources/products/records/1')
    expect(init?.method).toBe('PATCH')
    expect(JSON.parse(init?.body as string)).toEqual({
      field: 'price',
      values: { price: '2', price_currency: 'EUR' },
      was: { price: '1', price_currency: 'EUR' },
    })
  })

  it('says what is wrong with the field', async () => {
    answer(422, { message: 'No.', errors: { price: ['Too high.'], price_currency: ['Unknown.'] } })

    await expect(save()).resolves.toEqual({ kind: 'invalid', message: 'Too high. Unknown.', elsewhere: false })
  })

  it('says when what is wrong is another field', async () => {
    answer(422, { message: 'No.', errors: { released_on: ['The released on field is required.'] } })

    await expect(save()).resolves.toEqual({ kind: 'invalid', message: 'The released on field is required.', elsewhere: true })
  })

  it('takes a refusal of the whole record as it is worded', async () => {
    answer(422, { message: 'Reload the page and try again.' })

    await expect(save()).resolves.toEqual({ kind: 'invalid', message: 'Reload the page and try again.', elsewhere: false })
  })

  it('brings what the value is now when someone else changed it', async () => {
    const values = { price: { value: '3' }, price_currency: { value: 'EUR' } }
    answer(409, { message: 'Changed.', values })

    await expect(save()).resolves.toEqual({ kind: 'moved', values })
  })

  it('fails with the reason when refused or unreachable', async () => {
    answer(403, { message: 'This action is unauthorized.' })
    await expect(save()).resolves.toEqual({ kind: 'failed', message: 'This action is unauthorized.' })

    fetched.mockRejectedValueOnce(new TypeError('offline'))
    await expect(save()).resolves.toMatchObject({ kind: 'failed' })
  })

  it('sends nothing while a save is under way', async () => {
    let arrive: (response: Response) => void = () => {}
    fetched.mockReturnValueOnce(new Promise((done) => (arrive = done)))
    let first: Promise<unknown> | undefined
    let second: Promise<unknown> | undefined
    await act(async () => {
      first = edit.save(price, { price: '2' }, { price: '1' })
      second = edit.save(price, { price: '9' }, { price: '1' })
    })

    expect(fetched).toHaveBeenCalledTimes(1)
    expect(edit.busy).toBe(true)
    await act(async () => {
      arrive(new Response(JSON.stringify(record), { headers: { 'Content-Type': 'application/json' } }))
      await first
    })
    expect(await second).toEqual(await first)
    expect(edit.busy).toBe(false)
  })
})
