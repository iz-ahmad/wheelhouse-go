import { inLocale } from '../list/format'
import { m } from '../messages'

export function progressText(done: number, total: number, locale: string): string {
  const number = inLocale(locale, (l) => new Intl.NumberFormat(l))

  return m('exportProgress', { done: number.format(done), total: number.format(total) })
}

const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte'] as const

export function sizeText(bytes: number, locale: string): string {
  const step = Math.min(units.length - 1, bytes < 1000 ? 0 : Math.floor(Math.log10(bytes) / 3))

  return inLocale(locale, (l) =>
    new Intl.NumberFormat(l, { style: 'unit', unit: units[step], maximumFractionDigits: 1 }),
  ).format(bytes / 1000 ** step)
}

/** A day and a time, as in "Dec 29, 2:30 PM". */
export function whenText(at: string, locale: string): string {
  return inLocale(locale, (l) => new Intl.DateTimeFormat(l, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })).format(
    new Date(at),
  )
}

export function expiryText(expiresAt: string, now: Date, locale: string): string {
  const at = new Date(expiresAt)
  const time = inLocale(locale, (l) => new Intl.DateTimeFormat(l, { timeStyle: 'short' })).format(at)
  // Days on the calendar, not stretches of 24 hours.
  const day = (of: Date) => new Date(of.getFullYear(), of.getMonth(), of.getDate()).getTime()
  const days = Math.round((day(at) - day(now)) / 86_400_000)
  if (days === 0) return m('removedToday', { time })
  if (days === 1) return m('removedTomorrow', { time })
  const date = inLocale(locale, (l) => new Intl.DateTimeFormat(l, { month: 'short', day: 'numeric' })).format(at)

  return m('removedOn', { date, time })
}
