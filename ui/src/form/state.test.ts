import { describe, expect, it } from 'vitest'
import { type FormState, isDirty, payload, reduce, type Sendable, start } from './state'

const fields: (Sendable & { kind: string })[] = [
  { name: 'name', kind: 'text', read_only: false, only_on_create: false },
  { name: 'note', kind: 'textarea', read_only: false, only_on_create: false },
  { name: 'code', kind: 'text', read_only: false, only_on_create: true },
  { name: 'slug', kind: 'text', read_only: true, only_on_create: false },
  { name: 'price', kind: 'money', read_only: false, only_on_create: false, currency_input: 'price_currency' },
  { name: 'status', kind: 'select', read_only: false, only_on_create: false },
  {
    name: 'reason',
    kind: 'text',
    read_only: false,
    only_on_create: false,
    visible_when: { op: 'eq', field: 'status', values: ['off'] },
  },
]

const base = { name: 'Saw', note: 'one\r\ntwo', code: 'A', slug: 'saw', price: '9.95', price_currency: 'EUR', status: 'on', reason: null }
const state = (): FormState => start(base, 'v1')
const change = (from: FormState, name: string, value: string) => reduce(from, { type: 'change', name, value })

describe('isDirty', () => {
  it('is clean again once a field is changed back', () => {
    const changed = change(state(), 'name', 'Axe')

    expect(isDirty(changed)).toBe(true)
    expect(isDirty(change(changed, 'name', 'Saw'))).toBe(false)
  })

  it('takes an emptied input for no value, and line endings for no change', () => {
    expect(isDirty(change(change(state(), 'reason', 'x'), 'reason', ''))).toBe(false)
    expect(isDirty(change(state(), 'note', 'one\ntwo'))).toBe(false)
  })
})

describe('reduce', () => {
  it('drops a field’s errors once it is edited', () => {
    const refused = reduce(state(), { type: 'errors', errors: { name: ['Taken.'], note: ['Long.'] } })

    expect(change(refused, 'name', 'Axe').errors).toEqual({ note: ['Long.'] })
  })

  it('replaces only the checked fields’ errors', () => {
    const refused = reduce(state(), { type: 'errors', errors: { name: ['Taken.'], note: ['Long.'] } })

    expect(reduce(refused, { type: 'checked', names: ['name'], errors: {} }).errors).toEqual({ note: ['Long.'] })
  })

  it('makes a saved answer the new base', () => {
    const saved = reduce(change(state(), 'name', 'Axe'), { type: 'saved', values: { ...base, name: 'Axe' }, version: 'v2' })

    expect(isDirty(saved)).toBe(false)
    expect(saved.version).toBe('v2')
    expect(saved.errors).toEqual({})
  })
})

describe('payload', () => {
  it('leaves out a hidden field, and what an edit can’t write', () => {
    const typed = change(state(), 'reason', 'kept but hidden')

    expect(payload(typed, fields, 'update')).toEqual({
      _version: 'v1',
      name: 'Saw',
      note: 'one\r\ntwo',
      price: '9.95',
      price_currency: 'EUR',
      status: 'on',
    })
  })

  it('sends a field once its condition holds, and a create-only one on create', () => {
    const shown = change(change(start(base, null), 'status', 'off'), 'reason', 'broken')

    const sent = payload(shown, fields, 'create')

    expect(sent).toMatchObject({ reason: 'broken', code: 'A' })
    expect(sent).not.toHaveProperty('slug')
    expect(sent).not.toHaveProperty('_version')
  })

  it('leaves out a field the parent fills in, though what hangs on it still shows', () => {
    const shown = change(change(start(base, null), 'status', 'off'), 'reason', 'broken')

    const sent = payload(shown, fields, 'create', ['status', 'price'])

    expect(sent).toMatchObject({ name: 'Saw', reason: 'broken' })
    expect(sent).not.toHaveProperty('status')
    expect(sent).not.toHaveProperty('price')
    expect(sent).not.toHaveProperty('price_currency')
  })
})

describe('a merge', () => {
  it('stands on their values and version, and stays unsaved where mine differ', () => {
    const theirs = { values: { ...base, note: 'theirs' }, version: 'v2' }
    const merged = reduce(change(state(), 'name', 'Axe'), { type: 'merged', theirs, values: { ...theirs.values, name: 'Axe' } })

    expect(merged.version).toBe('v2')
    expect(merged.base.note).toBe('theirs')
    expect(merged.values.name).toBe('Axe')
    expect(isDirty(merged)).toBe(true)
  })
})
