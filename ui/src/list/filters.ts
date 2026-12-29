import type { components } from '../api/schema'
import { m } from '../messages'
import { formatDate, formatNumber } from './format'
import { chosen, type FilterState } from './listState'

export type ApiFilter = components['schemas']['ApiFilter']

export const presets = ['today', '7d', '30d', 'month'] as const
export type Preset = (typeof presets)[number]
export const presetNames = { today: 'today', '7d': 'last7', '30d': 'last30', month: 'thisMonth' } as const
/** Days or numbers, '' for an open end. */
export type Range = { from: string; to: string }

export function readRange(text: string): Preset | Range | undefined {
  const preset = presets.find((one) => one === text)
  if (preset) {
    return preset
  }
  const [from = '', to = '', ...rest] = text.split('..')

  return text.includes('..') && rest.length === 0 && (from !== '' || to !== '') ? { from, to } : undefined
}

export function writeRange(range: Preset | Range): string {
  if (typeof range === 'string') {
    return range
  }

  return range.from === '' && range.to === '' ? '' : `${range.from}..${range.to}`
}

/** A number as the address holds it, or undefined for text that isn't one. */
export function readNumber(text: string, separator: ',' | '.'): string | undefined {
  return new RegExp(`^-?\\d+([${separator}]\\d+)?$`).test(text) ? text.replace(separator, '.') : undefined
}

export function writeNumber(value: string, separator: ',' | '.'): string {
  return value.replace('.', separator)
}

/** Whether more typing could still make a number of it. */
export function mayBeNumber(text: string, separator: ',' | '.'): boolean {
  return new RegExp(`^-?\\d*([${separator}]\\d*)?$`).test(text)
}

/** What the API is asked, with presets and days turned into days or moments. */
export function forApi(filters: FilterState, offered: ApiFilter[], now: Date): string[] {
  return offered.flatMap((filter) =>
    chosen(filters, filter.name).flatMap((value) => {
      const sent = filter.kind === 'date_range' ? dates(value, filter.moment === true, now) : value

      return sent === undefined ? [] : [`${filter.name}:${sent}`]
    }),
  )
}

/** What a chip says: the values the server used, as the reader set them. */
export function chipText(
  filter: ApiFilter,
  applied: components['schemas']['ApiAppliedFilter'],
  values: readonly string[],
  locale: string,
  now: Date,
): string {
  return `${filter.label}: ${chipValue(filter, applied, values, locale, now)}`
}

function chipValue(filter: ApiFilter, applied: components['schemas']['ApiAppliedFilter'], values: readonly string[], locale: string, now: Date): string {
  if (filter.kind !== 'date_range' && filter.kind !== 'number_range') {
    return applied.choices.map((choice) => choice.label).join(', ')
  }
  // Of several ranges the server uses one, and says which.
  const sent = `${filter.name}:${applied.choices[0]?.value}`
  const used = values.findLast((value) => forApi({ [filter.name]: [value] }, [filter], now)[0] === sent) ?? values.at(-1) ?? ''
  const range = readRange(used)
  if (range === undefined) {
    return used
  }
  if (typeof range === 'string') {
    return m(presetNames[range])
  }
  const dated = filter.kind === 'date_range'
  const write = (text: string) => (dated ? formatDate(text, locale) : formatNumber(text, locale, filter.currency))
  const { from, to } = range
  if (from === to) {
    return write(from)
  }
  if (from === '') {
    return m(dated ? 'rangeUntil' : 'amountUntil', { to: write(to) })
  }
  if (to === '') {
    return m(dated ? 'rangeFrom' : 'amountFrom', { from: write(from) })
  }

  return m('between', { from: write(from), to: write(to) })
}

// A range of days as the server takes it: days as they are, or for a column of
// times, from the start of the first day to the start of the day after the last.
export function dates(value: string, moment: boolean, now: Date): string | undefined {
  const range = readRange(value)
  if (range === undefined) {
    return undefined
  }
  const { from, to } = typeof range === 'string' ? days(range, now) : range
  const first = from === '' ? undefined : day(from)
  const last = to === '' ? undefined : day(to)
  if ((from !== '' && !first) || (to !== '' && !last)) {
    return undefined
  }
  if (!moment) {
    return `${from}..${to}`
  }

  return writeRange({ from: first ? instant(first) : '', to: last ? instant(shifted(last, 1)) : '' }) || undefined
}

function days(preset: Preset, now: Date): Range {
  const today = shifted(now, 0)
  if (preset === 'month') {
    const first = shifted(today, 1 - today.getDate())
    const next = new Date(first)
    next.setMonth(next.getMonth() + 1)

    return { from: written(first), to: written(shifted(next, -1)) }
  }
  const back = preset === 'today' ? 0 : preset === '7d' ? 6 : 29

  return { from: written(shifted(today, -back)), to: written(today) }
}

/** The start of a day some days away, in the reader's zone, whatever the clocks do. */
function shifted(date: Date, by: number): Date {
  const moved = new Date(date)
  moved.setDate(moved.getDate() + by)
  moved.setHours(0, 0, 0, 0)

  return moved
}

function day(text: string): Date | undefined {
  const [, year, month, date] = /^(\d{4})-(\d\d)-(\d\d)$/.exec(text)?.map(Number) ?? []
  if (year === undefined || month === undefined || date === undefined) {
    return undefined
  }
  // Not new Date(y, m, d), which takes a year before 100 for one of the 1900s.
  const read = new Date(2000, 0, 1)
  read.setFullYear(year, month - 1, date)

  return read.getMonth() === month - 1 && read.getDate() === date ? read : undefined
}

function written(date: Date): string {
  const two = (part: number) => String(part).padStart(2, '0')

  return `${String(date.getFullYear()).padStart(4, '0')}-${two(date.getMonth() + 1)}-${two(date.getDate())}`
}

// A year the server can't read leaves that end open.
function instant(date: Date): string {
  const text = date.toISOString()

  return /^\d{4}-/.test(text) ? text : ''
}
