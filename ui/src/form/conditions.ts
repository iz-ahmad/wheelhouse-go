// The server has the same rules: both run internal/conditions/cases.json.
import type { components } from '../api/schema'

type Condition = components['schemas']['SpecCondition']

export interface Conditional {
  name: string
  visible_when?: Condition
}

/** The names of the fields to show. A hidden field reads as empty. */
export function visible(fields: readonly Conditional[], values: Record<string, string | null>): Set<string> {
  const when = new Map(fields.flatMap((field) => (field.visible_when ? [[field.name, field.visible_when] as const] : [])))
  const decided = new Map<string, boolean>()
  // Startup refuses circles; this only keeps one from recursing forever.
  const deciding = new Set<string>()

  const shown = (name: string): boolean => {
    const known = decided.get(name)
    const condition = when.get(name)
    if (known !== undefined || !condition || deciding.has(name)) {
      return known ?? true
    }
    deciding.add(name)
    const result = holds(condition, read)
    decided.set(name, result)

    return result
  }
  const read = (name: string): string => {
    const value = values[name]

    return value !== undefined && value !== null && shown(name) ? value : ''
  }

  return new Set(fields.map((field) => field.name).filter(shown))
}

function holds(condition: Condition, read: (name: string) => string): boolean {
  const of = condition.of ?? []
  switch (condition.op) {
    case 'and':
      return of.every((one) => holds(one, read))
    case 'or':
      return of.some((one) => holds(one, read))
    case 'not':
      return of[0] !== undefined && of.length === 1 && !holds(of[0], read)
  }

  const value = read(condition.field ?? '')
  const texts = condition.values ?? []
  if (condition.op === 'empty') return value === ''
  if (condition.op === 'ne') return value === '' || !texts.includes(value)
  const [first] = texts
  if (value === '' || first === undefined) return false

  switch (condition.op) {
    case 'eq':
    case 'in':
      return texts.includes(value)
    case 'gt':
      return order(value, first) > 0
    case 'gte':
      return order(value, first) >= 0
    case 'lt':
      return order(value, first) < 0
    case 'lte':
      return order(value, first) <= 0
    default:
      return false
  }
}

// Numbers by size, date-times by the instant, and anything else as text, which
// orders ISO dates.
function order(a: string, b: string): number {
  return numbers(a, b) ?? instants(a, b) ?? compare(a, b)
}

const compare = <T extends string | number | bigint>(a: T, b: T) => (a < b ? -1 : a > b ? 1 : 0)

// Exactly, so that no digit is lost to a float.
function numbers(a: string, b: string): number | undefined {
  const x = decimal(a)
  const y = decimal(b)
  if (!x || !y) return undefined
  const scale = Math.max(x.scale, y.scale)
  const at = (n: { digits: bigint; scale: number }) => n.digits * 10n ** BigInt(scale - n.scale)

  return compare(at(x), at(y))
}

function decimal(text: string) {
  const [, sign, whole = '', fraction = '', exponent = '0'] = /^([+-]?)(\d*)(?:\.(\d*))?(?:[eE]([+-]?\d{1,4}))?$/.exec(text) ?? []
  if (sign === undefined || whole + fraction === '') return undefined
  const digits = BigInt(sign + (whole + fraction))

  return { digits, scale: fraction.length - Number(exponent) }
}

function instants(a: string, b: string): number | undefined {
  const x = instant(a)
  const y = instant(b)
  if (!x || !y) return undefined

  return compare(x.seconds, y.seconds) || compare(x.nanos, y.nanos)
}

// Date keeps milliseconds only, so the fraction is compared apart.
function instant(text: string) {
  const [, whole, fraction = '', zone] = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(Z|[+-]\d\d:\d\d)$/.exec(text) ?? []
  if (!whole || !zone) return undefined
  const milliseconds = Date.parse(whole + zone)

  return Number.isNaN(milliseconds) ? undefined : { seconds: milliseconds / 1000, nanos: Number(fraction.padEnd(9, '0')) }
}
