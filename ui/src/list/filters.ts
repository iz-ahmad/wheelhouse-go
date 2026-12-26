import type { components } from '../api/schema'
import { chosen, type FilterState } from './listState'

export type ApiFilter = components['schemas']['ApiFilter']

const presets = ['today', '7d', '30d', 'month'] as const
export type Preset = (typeof presets)[number]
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

/** What the API is asked, with presets and days turned into days or moments. */
export function forApi(filters: FilterState, offered: ApiFilter[], now: Date): string[] {
  return offered.flatMap((filter) =>
    chosen(filters, filter.name).flatMap((value) => {
      const sent = filter.kind === 'date_range' ? dates(value, filter.moment === true, now) : value

      return sent === undefined ? [] : [`${filter.name}:${sent}`]
    }),
  )
}

// A range of days as the server takes it: days as they are, or for a column of
// times, from the start of the first day to the start of the day after the last.
function dates(value: string, moment: boolean, now: Date): string | undefined {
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
