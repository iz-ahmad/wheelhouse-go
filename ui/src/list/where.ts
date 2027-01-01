import type { components } from '../api/schema'
import { m, type MessageKey } from '../messages'
import { dates, writeRange } from './filters'
import { formatDate, formatNumber } from './format'

export type ApiCondition = components['schemas']['ApiCondition']
export type ApiApplied = components['schemas']['ApiAppliedWhere']
export type Group = { id: string; any: boolean; of: Node[] }
export type Rule = { id: string; field: string; op: string; values: string[] }
export type Node = Group | Rule

// What one advanced filter may hold, as the server has it.
export const mostConditions = 20
export const mostDepth = 3
export const mostValues = 50
export const longestValue = 200
const longestWhere = 2000
const mostCounted = 1_000_000
const mostDays = 36_500

export const isGroup = (node: Node): node is Group => 'of' in node

let made = 0
const id = () => `where-${++made}`
export const newRule = (): Rule => ({ id: id(), field: '', op: '', values: [] })
export const newGroup = (any = false, of: Node[] = [newRule()]): Group => ({ id: id(), any, of })

export const rulesOf = (node: Node): Rule[] => (isGroup(node) ? node.of.flatMap(rulesOf) : [node])

// A comparison with one value is an open or closed range to the server.
const ranged: Record<string, [string, (value: string) => string]> = {
  eq: ['between', (x) => `${x}..${x}`],
  ne: ['outside', (x) => `${x}..${x}`],
  from: ['between', (x) => `${x}..`],
  to: ['between', (x) => `..${x}`],
  count_is: ['count', (x) => `${x}..${x}`],
  count_from: ['count', (x) => `${x}..`],
  count_to: ['count', (x) => `..${x}`],
}
const paired: Record<string, string> = { between: 'between', outside: 'outside', count_between: 'count' }
const counted: Record<string, string> = { count_any: '1..', count_none: '..0' }

/** The comparisons a person picks from for a field. */
export function choicesFor(field: ApiCondition): string[] {
  const offered = field.operators.filter((one) => one !== 'between' && one !== 'outside' && one !== 'count')
  if (field.kind === 'number_range') {
    return ['eq', 'ne', 'from', 'to', 'between', 'outside', ...offered]
  }
  if (field.kind === 'date_range') {
    return ['eq', 'ne', 'from', 'to', 'between', 'outside', 'last', ...offered]
  }
  if (field.kind === 'related') {
    return ['count_any', 'count_none', 'count_from', 'count_to', 'count_is', 'count_between']
  }

  return offered
}

/** How many values a comparison takes: 'list' is one or more of the field's. */
export function arity(op: string): 0 | 1 | 2 | 'list' {
  if (op === 'empty' || op === 'filled' || op === 'count_any' || op === 'count_none') return 0
  if (op === 'any_of' || op === 'none_of') return 'list'

  return Object.hasOwn(paired, op) ? 2 : 1
}

const labels: Record<string, MessageKey> = {
  contains: 'opContains',
  lacks: 'opLacks',
  starts: 'opStarts',
  ends: 'opEnds',
  is: 'opIs',
  is_not: 'opIsNot',
  any_of: 'opAnyOf',
  none_of: 'opNoneOf',
  eq: 'opIs',
  ne: 'opIsNot',
  between: 'opBetween',
  outside: 'opOutside',
  last: 'opLast',
  count_any: 'opHasAny',
  count_none: 'opHasNone',
  count_is: 'opHasExactly',
  count_from: 'opHasAtLeast',
  count_to: 'opHasAtMost',
  count_between: 'opHasBetween',
  empty: 'opEmpty',
  filled: 'opFilled',
}

export function opLabel(field: ApiCondition, op: string): string {
  if (op === 'from') return m(field.kind === 'date_range' ? 'opOnAfter' : 'opAtLeast')
  if (op === 'to') return m(field.kind === 'date_range' ? 'opOnBefore' : 'opAtMost')
  const label = Object.hasOwn(labels, op) ? labels[op] : undefined

  return label ? m(label) : op
}

// A condition as the address and the API have it.
function written(rule: Rule): string[] {
  const [first = '', second = ''] = rule.values
  const one = Object.hasOwn(ranged, rule.op) ? ranged[rule.op] : undefined
  if (one) return [rule.field, one[0], one[1](first)]
  const two = Object.hasOwn(paired, rule.op) ? paired[rule.op] : undefined
  if (two) return [rule.field, two, `${first}..${second}`]
  const count = Object.hasOwn(counted, rule.op) ? counted[rule.op] : undefined
  if (count) return [rule.field, 'count', count]

  return [rule.field, rule.op, ...(arity(rule.op) === 0 ? [] : rule.values)]
}

// Empty groups are left out, which the server would refuse.
function serialize(node: Node): unknown {
  if (!isGroup(node)) return written(node)
  const of = node.of.filter((one) => rulesOf(one).length > 0).map(serialize)

  return node.any ? { any: of } : { all: of }
}

/** '' for no conditions. */
export function writeWhere(group: Group): string {
  return rulesOf(group).length === 0 ? '' : JSON.stringify(serialize(group))
}

function parsed(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

function asGroup(sent: unknown): { any: boolean; parts: unknown[] } | undefined {
  if (typeof sent !== 'object' || sent === null || Array.isArray(sent)) return undefined
  const [entry, ...more] = Object.entries(sent as Record<string, unknown>)
  if (!entry || more.length > 0 || (entry[0] !== 'all' && entry[0] !== 'any') || !Array.isArray(entry[1])) return undefined

  return { any: entry[0] === 'any', parts: entry[1] as unknown[] }
}

const strings = (sent: unknown): sent is string[] => Array.isArray(sent) && sent.every((one) => typeof one === 'string')

// The comparison a person would have picked for what the address holds.
function asChosen(field: string, op: string, values: string[]): Rule {
  const rule = { id: id(), field, op, values }
  if ((op !== 'between' && op !== 'outside' && op !== 'count') || values.length !== 1) return rule
  const [from = '', to = '', ...rest] = (values[0] ?? '').split('..')
  if (rest.length > 0) return rule
  const exact = from !== '' && from === to
  if (op === 'count') {
    if (from === '1' && to === '') return { ...rule, op: 'count_any', values: [] }
    if (from === '' && to === '0') return { ...rule, op: 'count_none', values: [] }
    if (exact) return { ...rule, op: 'count_is', values: [from] }
    if (to === '') return { ...rule, op: 'count_from', values: [from] }
    if (from === '') return { ...rule, op: 'count_to', values: [to] }

    return { ...rule, op: 'count_between', values: [from, to] }
  }
  if (exact) return { ...rule, op: op === 'between' ? 'eq' : 'ne', values: [from] }
  if (op === 'between' && to === '') return { ...rule, op: 'from', values: [from] }
  if (op === 'between' && from === '') return { ...rule, op: 'to', values: [to] }

  return { ...rule, values: [from, to] }
}

function read(sent: unknown): Node | undefined {
  if (strings(sent)) {
    const [field, op, ...values] = sent

    return field === undefined || op === undefined ? undefined : asChosen(field, op, values)
  }
  const found = asGroup(sent)
  if (!found) return undefined
  const of = found.parts.map(read)

  return of.every((node) => node !== undefined) ? { id: id(), any: found.any, of } : undefined
}

/** Undefined for text that is no expression. */
export function readWhere(text: string): Group | undefined {
  const node = read(parsed(text))

  return node && isGroup(node) ? node : undefined
}

const day = /^[1-9]\d{3}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/

function isDay(text: string): boolean {
  return day.test(text) && new Date(`${text}T00:00:00Z`).toISOString().startsWith(text)
}

const number = /^-?\d+(\.\d+)?$/
const whole = (text: string, least: number, most: number) => /^\d{1,7}$/.test(text) && Number(text) >= least && Number(text) <= most

function problem(rule: Rule, field: ApiCondition | undefined, separator: ',' | '.'): string | undefined {
  if (rule.field === '') return m('whereNeedsField')
  if (!field || !choicesFor(field).includes(rule.op)) return m('whereGone')
  const takes = arity(rule.op)
  if (takes === 0) return undefined
  if (takes === 'list') {
    if (rule.values.length === 0) return m('whereNeedsChoice')
    if (rule.values.length > mostValues) return m('whereTooManyValues', { count: mostValues })
    const options = field.options

    return field.kind === 'select' && rule.values.some((value) => !options?.some((option) => option.value === value)) ? m('whereGoneChoice') : undefined
  }
  const values = takes === 2 ? [rule.values[0] ?? '', rule.values[1] ?? ''] : [rule.values[0] ?? '']
  if (takes === 2 && values.includes('')) return m('whereNeedsBoth')
  const all = (good: (value: string) => boolean, says: string) => (values.every(good) ? undefined : says)
  if (takes === 2) {
    const [low = '', high = ''] = values
    // Backwards, "outside" would hold every record.
    const backwards = field.kind === 'date_range' ? isDay(low) && isDay(high) && high < low : Number(high) < Number(low)
    if (backwards) return m('whereBackwards')
  }

  if (rule.op === 'last') return all((value) => whole(value, 1, mostDays), m('whereNeedsDays'))
  switch (field.kind) {
    case 'text': {
      const text = (values[0] ?? '').trim()
      if (text === '') return m('whereNeedsValue')

      return Array.from(text).length > longestValue ? m('whereTextTooLong', { count: longestValue }) : undefined
    }
    case 'boolean':
      return all((value) => value === 'true' || value === 'false', m('whereNeedsChoice'))
    case 'date_range':
      return all(isDay, m('whereNeedsDate'))
    case 'related':
      return all((value) => whole(value, 0, mostCounted), m('whereNeedsCount'))
    default:
      return all((value) => number.test(value) && value.length <= longestValue, m('writeNumber', { example: `17${separator}50` }))
  }
}

const depthOf = (node: Node): number => (isGroup(node) ? 1 + Math.max(0, ...node.of.map(depthOf)) : 0)

/** What stops an expression from being applied, by the id of what it is about. */
export function problems(root: Group, fields: ApiCondition[], separator: ',' | '.' = '.'): Map<string, string> {
  const found = new Map<string, string>()
  const rules = rulesOf(root)
  for (const rule of rules) {
    const says = problem(rule, fields.find((one) => one.name === rule.field), separator)
    if (says) found.set(rule.id, says)
  }
  if (rules.length > mostConditions) {
    found.set(root.id, m('whereTooMany', { count: mostConditions }))
  } else if (depthOf(root) > mostDepth) {
    found.set(root.id, m('whereTooDeep', { count: mostDepth }))
  } else if (found.size === 0 && Array.from(whereForApi(writeWhere(root), fields, new Date())).length > longestWhere) {
    found.set(root.id, m('whereTooLong'))
  }

  return found
}

// One condition as the server takes it, with days as days or moments. What it
// can't turn is left for the server to refuse.
function forServer(condition: string[], fields: ApiCondition[], now: Date): string[] {
  const [name = '', op = '', value = '', ...rest] = condition
  const field = fields.find((one) => one.name === name)
  if (field?.kind !== 'date_range' || rest.length > 0) return condition
  const moment = field.moment === true
  if (op === 'last') {
    if (!whole(value, 1, mostDays)) return condition
    const first = new Date(now)
    first.setDate(first.getDate() - Number(value) + 1)
    const range = dates(writeRange({ from: local(first), to: local(now) }), moment, now)

    return range === undefined ? condition : [name, 'between', range]
  }
  if ((op !== 'between' && op !== 'outside') || !moment) return condition
  const range = dates(value, true, now)

  return range === undefined ? condition : [name, op, range]
}

function local(date: Date): string {
  const two = (part: number) => String(part).padStart(2, '0')

  return `${String(date.getFullYear()).padStart(4, '0')}-${two(date.getMonth() + 1)}-${two(date.getDate())}`
}

/** What the API is asked. Nothing is left out, which would show more. */
export function whereForApi(text: string, fields: ApiCondition[], now: Date): string {
  let changed = false
  const turn = (node: unknown): unknown => {
    if (strings(node)) {
      const next = forServer(node, fields, now)
      changed ||= next !== node

      return next
    }
    const found = asGroup(node)
    if (!found) return node
    const parts = found.parts.map(turn)

    return found.any ? { any: parts } : { all: parts }
  }
  const next = turn(parsed(text))

  return changed ? JSON.stringify(next) : text
}

function valueWords(rule: Rule, field: ApiCondition, named: ApiApplied[], locale: string): string {
  const [first = '', second = ''] = rule.values
  if (arity(rule.op) === 'list') {
    const choices = field.kind === 'select' ? (field.options ?? []) : named.filter((one) => one.field === field.name).flatMap((one) => one.choices)
    const unnamed = field.kind === 'select' ? (one: string) => one : () => m('hiddenRecord')

    return rule.values.map((one) => choices.find((choice) => choice.value === one)?.label ?? unnamed(one)).join(', ')
  }
  if (arity(rule.op) === 0) return ''
  if (rule.op === 'last') return m('whereDays', { count: first })
  const one = (text: string) => {
    switch (field.kind) {
      case 'text':
        return `“${text}”`
      case 'boolean':
        return m(text === 'true' ? 'yes' : 'no')
      case 'date_range':
        return isDay(text) ? formatDate(text, locale) : text
      default:
        return formatNumber(text, locale, field.currency)
    }
  }

  return arity(rule.op) === 2 ? m('whereRange', { from: one(first), to: one(second) }) : one(first)
}

/** The expression as a sentence, for its chip. */
export function inWords(root: Group, fields: ApiCondition[], named: ApiApplied[], locale: string): string {
  const say = (node: Node, inner: boolean): string => {
    if (!isGroup(node)) {
      const field = fields.find((one) => one.name === node.field)
      if (!field) return m('whereGone')

      return [field.label, opLabel(field, node.op), valueWords(node, field, named, locale)].filter(Boolean).join(' ')
    }
    const parts = node.of.filter((one) => rulesOf(one).length > 0)
    const words = parts.map((one) => say(one, parts.length > 1)).join(` ${m(node.any ? 'whereOr' : 'whereAnd')} `)

    return inner && parts.length > 1 ? `(${words})` : words
  }

  return say(root, false)
}
