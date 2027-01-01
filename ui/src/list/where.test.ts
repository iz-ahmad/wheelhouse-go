import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { type ApiCondition, type Group, inWords, isGroup, type Node, problems, readWhere, type Rule, whereForApi, writeWhere } from './where'

const text = ['contains', 'lacks', 'starts', 'ends', 'is', 'is_not', 'empty', 'filled']
const ranges = ['between', 'outside', 'empty', 'filled']
const fields: ApiCondition[] = [
  { name: 'name', label: 'Name', kind: 'text', operators: text },
  { name: 'status', label: 'Status', kind: 'select', operators: ['any_of', 'none_of'], options: [{ value: 'draft', label: 'Draft' }, { value: 'live', label: 'Live' }] },
  { name: 'active', label: 'Active', kind: 'boolean', operators: ['is'] },
  { name: 'category', label: 'Category', kind: 'belongs_to', operators: ['any_of', 'none_of', 'empty', 'filled'] },
  { name: 'price', label: 'Price', kind: 'number_range', operators: ranges, currency: 'EUR' },
  { name: 'stock', label: 'Stock', kind: 'number_range', operators: ranges },
  { name: 'released_on', label: 'Released on', kind: 'date_range', operators: ranges },
  { name: 'created_at', label: 'Created at', kind: 'date_range', operators: ranges, moment: true },
  { name: 'reviews', label: 'Reviews', kind: 'related', operators: ['count'] },
]

const rule = (field: string, op: string, ...values: string[]): Rule => ({ id: `${field}-${op}`, field, op, values })
const all = (...of: Node[]): Group => ({ id: 'all', any: false, of })
const any = (...of: Node[]): Group => ({ id: 'any', any: true, of })

// What was read, without the ids.
function shape(node: Node): unknown {
  return isGroup(node) ? { any: node.any, of: node.of.map(shape) } : [node.field, node.op, ...node.values]
}

describe('writeWhere and readWhere', () => {
  it.each([
    [rule('name', 'contains', 'chair'), ['name', 'contains', 'chair']],
    [rule('name', 'is', 'a chair'), ['name', 'is', 'a chair']],
    [rule('name', 'empty'), ['name', 'empty']],
    [rule('status', 'any_of', 'draft', 'live'), ['status', 'any_of', 'draft', 'live']],
    [rule('active', 'is', 'true'), ['active', 'is', 'true']],
    [rule('category', 'none_of', '3'), ['category', 'none_of', '3']],
    [rule('stock', 'eq', '5'), ['stock', 'between', '5..5']],
    [rule('stock', 'ne', '5'), ['stock', 'outside', '5..5']],
    [rule('stock', 'from', '5'), ['stock', 'between', '5..']],
    [rule('stock', 'to', '5'), ['stock', 'between', '..5']],
    [rule('stock', 'between', '1', '5'), ['stock', 'between', '1..5']],
    [rule('stock', 'outside', '1', '5'), ['stock', 'outside', '1..5']],
    [rule('released_on', 'last', '30'), ['released_on', 'last', '30']],
    [rule('reviews', 'count_any'), ['reviews', 'count', '1..']],
    [rule('reviews', 'count_none'), ['reviews', 'count', '..0']],
    [rule('reviews', 'count_is', '3'), ['reviews', 'count', '3..3']],
    [rule('reviews', 'count_from', '5'), ['reviews', 'count', '5..']],
    [rule('reviews', 'count_to', '5'), ['reviews', 'count', '..5']],
    [rule('reviews', 'count_between', '2', '5'), ['reviews', 'count', '2..5']],
  ])('writes %o as the server takes it, and reads it back', (chosen, sent) => {
    const written = writeWhere(all(chosen))

    expect(JSON.parse(written)).toEqual({ all: [sent] })
    expect(shape(readWhere(written)!)).toEqual({ any: false, of: [[chosen.field, chosen.op, ...chosen.values]] })
  })

  it('keeps groups inside groups', () => {
    const group = all(rule('name', 'contains', 'a'), any(rule('status', 'any_of', 'live'), all(rule('stock', 'from', '1'))))

    expect(shape(readWhere(writeWhere(group))!)).toEqual({
      any: false,
      of: [
        ['name', 'contains', 'a'],
        { any: true, of: [['status', 'any_of', 'live'], { any: false, of: [['stock', 'from', '1']] }] },
      ],
    })
  })

  it('writes nothing for no conditions, and leaves empty groups out', () => {
    expect(writeWhere(all())).toBe('')
    expect(writeWhere(all(any()))).toBe('')
    expect(JSON.parse(writeWhere(all(rule('name', 'empty'), any())))).toEqual({ all: [['name', 'empty']] })
  })

  it('gives every group and condition its own id', () => {
    const read = readWhere('{"all":[["name","empty"],["name","empty"],{"any":[["name","empty"]]}]}')!
    const ids: string[] = []
    const walk = (node: Node) => {
      ids.push(node.id)
      if (isGroup(node)) node.of.forEach(walk)
    }
    walk(read)

    expect(new Set(ids).size).toBe(5)
  })

  it.each(['', 'chair', '[]', '{}', '{"all":1}', '{"all":[],"any":[]}', '{"all":[["name"]]}', '{"all":[["name","is",1]]}', '{"all":[null]}', '{"none":[]}'])(
    'reads nothing from %s',
    (broken) => {
      expect(readWhere(broken)).toBeUndefined()
    },
  )
})

describe('problems', () => {
  const problem = (chosen: Rule) => problems(all(chosen), fields).get(chosen.id)

  it.each([
    rule('name', 'contains', 'chair'),
    rule('name', 'filled'),
    rule('status', 'any_of', 'live'),
    rule('active', 'is', 'false'),
    rule('category', 'any_of', '1'),
    rule('stock', 'eq', '5'),
    rule('price', 'between', '-3', '1.50'),
    rule('stock', 'between', '5', '5'),
    rule('released_on', 'from', '2026-02-28'),
    rule('released_on', 'last', '1'),
    rule('reviews', 'count_is', '0'),
  ])('has none for %o', (chosen) => {
    expect(problem(chosen)).toBeUndefined()
  })

  it.each([
    [rule('', '', ), 'Choose a field.'],
    [rule('gone', 'is', 'x'), 'Field no longer available'],
    [rule('name', 'count_any'), 'Field no longer available'],
    [rule('name', 'contains', '  '), 'Enter a value.'],
    [rule('name', 'contains', 'é'.repeat(201)), 'Use 200 characters or fewer.'],
    [rule('status', 'any_of'), 'Choose at least one.'],
    [rule('status', 'none_of', 'retired'), 'A choice is no longer offered. Choose again.'],
    [rule('category', 'any_of', ...Array.from({ length: 51 }, (_, i) => String(i))), 'Choose 50 or fewer.'],
    [rule('active', 'is', ''), 'Choose at least one.'],
    [rule('stock', 'eq', ''), 'Write a number such as 17.50.'],
    [rule('stock', 'from', 'many'), 'Write a number such as 17.50.'],
    [rule('stock', 'between', '1', ''), 'Fill in both ends.'],
    [rule('stock', 'between', '100', '10'), 'The second end comes before the first.'],
    [rule('price', 'outside', '2', '-3'), 'The second end comes before the first.'],
    [rule('released_on', 'between', '2026-02-02', '2026-02-01'), 'The second end comes before the first.'],
    [rule('reviews', 'count_between', '5', '2'), 'The second end comes before the first.'],
    [rule('released_on', 'eq', ''), 'Choose a date.'],
    [rule('released_on', 'to', '2026-02-30'), 'Choose a date.'],
    [rule('released_on', 'outside', '', '2026-01-01'), 'Fill in both ends.'],
    [rule('released_on', 'last', '0'), 'Write a number of days from 1 to 36500.'],
    [rule('reviews', 'count_from', '1.5'), 'Write a whole number, up to 1,000,000.'],
    [rule('reviews', 'count_between', '2', '1000001'), 'Write a whole number, up to 1,000,000.'],
  ])('says what %o needs', (chosen, says) => {
    expect(problem(chosen)).toBe(says)
  })

  it('names each condition with a problem, however deep', () => {
    const found = problems(all(rule('name', 'contains', ''), any(rule('stock', 'eq', ''))), fields)

    expect([...found.keys()]).toEqual(['name-contains', 'stock-eq'])
  })

  it('refuses an expression too long to send', () => {
    const long = Array.from({ length: 11 }, (_, i) => ({ ...rule('name', 'contains', 'x'.repeat(190)), id: `r${i}` }))

    expect(problems(all(...long), fields).get('all')).toBe('This filter is too long. Remove a condition or shorten a value.')
  })
})

describe('whereForApi', () => {
  beforeAll(() => {
    vi.stubEnv('TZ', 'America/New_York')
  })
  afterEach(() => {
    vi.stubEnv('TZ', 'America/New_York')
  })
  afterAll(() => {
    vi.unstubAllEnvs()
  })

  const now = new Date('2026-03-09T17:00:00Z')
  const sent = (chosen: Rule, at = now) => (JSON.parse(whereForApi(writeWhere(all(chosen)), fields, at)) as { all: unknown[] }).all[0]

  it('sends days as they are for a column of days', () => {
    expect(sent(rule('released_on', 'eq', '2026-03-08'))).toEqual(['released_on', 'between', '2026-03-08..2026-03-08'])
    expect(sent(rule('released_on', 'last', '7'))).toEqual(['released_on', 'between', '2026-03-03..2026-03-09'])
  })

  it('covers whole days for a column of times, over a clock change', () => {
    expect(sent(rule('created_at', 'eq', '2026-03-08'))).toEqual(['created_at', 'between', '2026-03-08T05:00:00.000Z..2026-03-09T04:00:00.000Z'])
    expect(sent(rule('created_at', 'outside', '2026-11-01', '2026-11-01'))).toEqual(['created_at', 'outside', '2026-11-01T04:00:00.000Z..2026-11-02T05:00:00.000Z'])
    expect(sent(rule('created_at', 'last', '2'))).toEqual(['created_at', 'between', '2026-03-08T05:00:00.000Z..2026-03-10T04:00:00.000Z'])
    expect(sent(rule('created_at', 'to', '2026-03-08'))).toEqual(['created_at', 'between', '..2026-03-09T04:00:00.000Z'])
  })

  it('counts days in the reader’s zone', () => {
    vi.stubEnv('TZ', 'Asia/Dhaka')
    const late = new Date('2026-03-09T20:00:00Z')

    expect(sent(rule('released_on', 'last', '1'), late)).toEqual(['released_on', 'between', '2026-03-10..2026-03-10'])
    expect(sent(rule('created_at', 'from', '2026-03-10'), late)).toEqual(['created_at', 'between', '2026-03-09T18:00:00.000Z..'])
  })

  it('leaves the rest as it is, in its groups', () => {
    const written = writeWhere(any(rule('name', 'is', 'x'), all(rule('reviews', 'count_any'))))

    expect(JSON.parse(whereForApi(written, fields, now))).toEqual(JSON.parse(written))
    expect(whereForApi('', fields, now)).toBe('')
  })

  // The server says what is wrong with it. Leaving it out would show everything.
  it.each(['soon', '{"all":1}', '{"all":[["released_on","last","soon"]]}', '{"all":[["gone","last","3"]]}', '{"all":[["created_at","between","whenever"]]}'])(
    'sends %s for the server to refuse',
    (broken) => {
      expect(whereForApi(broken, fields, now)).toBe(broken)
    },
  )
})

describe('inWords', () => {
  const named = [{ field: 'category', choices: [{ value: '3', label: 'Tools' }] }]
  const said = (group: Group) => inWords(group, fields, named, 'en-GB')

  it('reads as a sentence, with groups in brackets', () => {
    const group = all(rule('name', 'contains', 'chair'), any(rule('status', 'any_of', 'draft', 'live'), rule('stock', 'between', '1', '5000')))

    expect(said(group)).toBe('Name contains “chair” and (Status is any of Draft, Live or Stock is between 1 and 5,000)')
  })

  it.each([
    [rule('category', 'any_of', '3', '9'), 'Category is any of Tools, A record you can’t see'],
    [rule('active', 'is', 'true'), 'Active is Yes'],
    [rule('price', 'from', '17.5'), 'Price is at least €17.50'],
    [rule('released_on', 'to', '2026-03-08'), 'Released on is on or before 8 Mar 2026'],
    [rule('released_on', 'last', '30'), 'Released on is in the last 30 days'],
    [rule('reviews', 'count_none'), 'Reviews has none'],
    [rule('reviews', 'count_from', '5'), 'Reviews has at least 5'],
    [rule('name', 'filled'), 'Name is not empty'],
    [rule('gone', 'is', 'x'), 'Field no longer available'],
  ])('says %o', (chosen, words) => {
    // The straight apostrophe or the curly one, as the messages have it.
    expect(said(all(chosen)).replace("'", '’')).toBe(words)
  })
})
