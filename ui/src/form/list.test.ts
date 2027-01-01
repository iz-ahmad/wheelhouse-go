import { describe, expect, it } from 'vitest'
import { asList, listOf } from './list'
import { merge } from './merge'
import { changes, readDraft, writeDraft } from './draft'
import { isDirty, payload, start } from './state'

const field = { name: 'tags', kind: 'belongs_to_many', read_only: false, only_on_create: false }

describe('a list of keys', () => {
  it('compares by its members, whatever their order', () => {
    expect(asList(['2', '1'])).toBe(asList(['1', '2']))
    expect(asList([])).toBeNull()
    expect(listOf(asList(['2', '1']))).toEqual(['1', '2'])
    expect(listOf(null)).toEqual([])
    const state = start({ tags: asList(['1', '2']) }, 'v')
    expect(isDirty({ ...state, values: { tags: asList(['2', '1']) } })).toBe(false)
    expect(isDirty({ ...state, values: { tags: asList(['1']) } })).toBe(true)
  })

  it('reads text that is no list as an empty one', () => {
    for (const text of ['x', '{"a":1}', '[1]', '"1"']) expect(listOf(text)).toEqual([])
  })

  it('merges as one value', () => {
    const base = { tags: asList(['1']), name: 'a' }
    const taken = merge(base, { tags: asList(['1']), name: 'b' }, { tags: asList(['1', '2']), name: 'a' })
    expect(taken).toMatchObject({ values: { tags: asList(['1', '2']), name: 'b' }, conflicts: [] })
    expect(merge(base, { tags: asList(['3']), name: 'a' }, { tags: asList(['2']), name: 'a' }).conflicts).toEqual(['tags'])
  })

  it('survives a draft', () => {
    const kept = new Map<string, string>()
    const storage = {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    } as unknown as Storage
    const now = new Date('2027-01-01T00:00:00Z')
    const draft = changes({ tags: asList(['1']) }, { tags: asList(['1', '2']) }, [])
    writeDraft(storage, 'k', { saved: now.toISOString(), ...draft })
    expect(listOf(readDraft(storage, 'k', now)?.values.tags)).toEqual(['1', '2'])
  })

  it('is sent as a list, and an empty one as []', () => {
    const state = start({ tags: asList(['1', '2']) }, 'v')
    expect(payload(state, [field], 'update')).toEqual({ _version: 'v', tags: ['1', '2'] })
    expect(payload(start({ tags: null }, null), [field], 'create')).toEqual({ tags: [] })
  })

  it('that is too long to change is not sent', () => {
    const state = start({ tags: asList(['1']) }, 'v')
    expect(payload(state, [field], 'update', ['tags'])).toEqual({ _version: 'v' })
  })
})
