import { beforeEach, describe, expect, it } from 'vitest'
import { changes, type Draft, draftKey, pruneDrafts, readDraft, removeDraft, writeDraft } from './draft'

const now = new Date('2027-01-10T12:00:00Z')
const draft = (saved = '2027-01-10T11:00:00Z'): Draft => ({ saved, base: { name: 'Saw' }, values: { name: 'Axe' } })

const refusing = {
  length: 0,
  key: () => null,
  getItem: () => {
    throw new Error('refused')
  },
  setItem: () => {
    throw new Error('full')
  },
  removeItem: () => {
    throw new Error('refused')
  },
} as unknown as Storage

beforeEach(() => localStorage.clear())

describe('draftKey', () => {
  it('keeps panels, users, resources and records apart', () => {
    const keys = [
      draftKey('/admin', '1', 'products', '1'),
      draftKey('/other', '1', 'products', '1'),
      draftKey('/admin', '2', 'products', '1'),
      draftKey('/admin', '1', 'suppliers', '1'),
      draftKey('/admin', '1', 'products', '2'),
      draftKey('/admin', '1', 'products', null),
      draftKey('/admin', '1', 'products', 'new'),
      draftKey('/admin', '1:products', '1', '1'),
    ]

    expect(new Set(keys).size).toBe(keys.length)
    expect(keys.every((key) => key.startsWith('wheelhouse:draft:'))).toBe(true)
  })
})

describe('a draft', () => {
  const key = draftKey('/admin', '1', 'products', '1')

  it('is read back until it is removed', () => {
    expect(writeDraft(localStorage, key, draft())).toBe(true)
    expect(readDraft(localStorage, key, now)).toEqual(draft())

    removeDraft(localStorage, key)

    expect(readDraft(localStorage, key, now)).toBeNull()
  })

  it.each([
    ['older than a week', JSON.stringify(draft('2027-01-03T11:59:59Z'))],
    ['not JSON', '{'],
    ['another shape', '{"saved":"2027-01-10T11:00:00Z","values":[]}'],
    ['a value that is no text', '{"saved":"2027-01-10T11:00:00Z","base":{},"values":{"name":1}}'],
    ['without a readable time', '{"saved":"soon","base":{},"values":{}}'],
  ])('that is %s is removed', (_, stored) => {
    localStorage.setItem(key, stored)

    expect(readDraft(localStorage, key, now)).toBeNull()
    expect(localStorage.getItem(key)).toBeNull()
  })

  it('is done without where the browser refuses storage', () => {
    expect(writeDraft(refusing, key, draft())).toBe(false)
    expect(readDraft(refusing, key, now)).toBeNull()
    expect(() => removeDraft(refusing, key)).not.toThrow()
    expect(() => pruneDrafts(refusing, now)).not.toThrow()
  })
})

describe('pruneDrafts', () => {
  it('removes what is too old, and leaves other keys alone', () => {
    const old = draftKey('/admin', '1', 'products', '1')
    const fresh = draftKey('/admin', '1', 'products', '2')
    localStorage.setItem(old, JSON.stringify(draft('2026-12-01T00:00:00Z')))
    localStorage.setItem(fresh, JSON.stringify(draft()))
    localStorage.setItem('theme', 'dark')

    pruneDrafts(localStorage, now)

    expect(Object.keys(localStorage).sort()).toEqual([fresh, 'theme'].sort())
  })
})

describe('changes', () => {
  const base = { name: 'Saw', note: 'old', price: '10.00', price_currency: 'EUR' }

  it('keeps only what differs, with what it was', () => {
    expect(changes(base, { ...base, name: 'Axe' }, [])).toEqual({ base: { name: 'Saw' }, values: { name: 'Axe' } })
  })

  it('keeps an amount with its currency', () => {
    expect(changes(base, { ...base, price: '12.00' }, [['price', 'price_currency']])).toEqual({
      base: { price: '10.00', price_currency: 'EUR' },
      values: { price: '12.00', price_currency: 'EUR' },
    })
  })

  it('is nothing for an unchanged form', () => {
    expect(changes(base, base, [['price', 'price_currency']])).toEqual({ base: {}, values: {} })
  })
})
