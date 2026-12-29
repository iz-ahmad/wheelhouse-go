// Values arrive as text, so that no digit is lost to a float on the way.

import type { Counted } from '../api/queries'
import { m } from '../messages'

type Numeric = `${number}`

const isNumeric = (text: string): text is Numeric => /^-?\d+(\.\d+)?$/.test(text)

// A locale the browser can't take falls back to its own.
export function inLocale<T>(locale: string, make: (locale?: string) => T): T {
  try {
    return make(locale)
  } catch {
    return make()
  }
}

// ISO 4217's minor units where they aren't two. Intl's own differ between
// browsers: some give cash digits, such as none for HUF.
export const minorUnits: Record<string, number> = {
  BIF: 0, CLP: 0, DJF: 0, GNF: 0, ISK: 0, JPY: 0, KMF: 0, KRW: 0, PYG: 0, RWF: 0,
  UGX: 0, UYI: 0, VND: 0, VUV: 0, XAF: 0, XOF: 0, XPF: 0,
  BHD: 3, IQD: 3, JOD: 3, KWD: 3, LYD: 3, OMR: 3, TND: 3,
  CLF: 4, UYW: 4,
}

/** The language's, as formatNumber writes it. */
export function decimalSeparator(locale: string): ',' | '.' {
  const parts = inLocale(locale, (l) => new Intl.NumberFormat(l).formatToParts(1.5))

  return parts.find((part) => part.type === 'decimal')?.value === ',' ? ',' : '.'
}

/** Undefined for a code from the data that Intl refuses. */
function currencyDigits(currency: string): number | undefined {
  try {
    new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions()
  } catch {
    return undefined
  }

  return minorUnits[currency.toUpperCase()] ?? 2
}

export function formatNumber(value: string, locale: string, currency?: string): string {
  if (!isNumeric(value)) {
    return value
  }
  // Intl takes at most 100, and older browsers 20.
  const decimals = Math.min(value.split('.')[1]?.length ?? 0, 20)
  const digits = currency ? currencyDigits(currency) : undefined
  if (digits !== undefined) {
    const least = Math.max(digits, decimals)

    return inLocale(locale, (l) =>
      new Intl.NumberFormat(l, {
        style: 'currency',
        currency,
        minimumFractionDigits: least,
        maximumFractionDigits: least,
      }).format(value),
    )
  }
  const written = inLocale(locale, (l) =>
    new Intl.NumberFormat(l, { minimumFractionDigits: decimals, maximumFractionDigits: decimals }).format(value),
  )

  return currency ? `${written} ${currency}` : written
}

/** A count that stopped short of the end reads "10,000+". */
export function formatCounted({ count, more }: Counted, locale: string): string {
  return formatNumber(String(count), locale) + (more ? '+' : '')
}

/** An amount in minor units, such as cents, with its currency's own digits unless the server says otherwise. */
export function formatMoney(minor: string, currency: string, locale: string, decimals?: number): string {
  if (!/^-?\d+$/.test(minor)) {
    return minor
  }
  const digits = decimals ?? currencyDigits(currency) ?? 2
  const sign = minor.startsWith('-') ? '-' : ''
  const padded = minor.slice(sign.length).padStart(digits + 1, '0')
  const whole = padded.slice(0, padded.length - digits)
  const fraction = digits > 0 ? `.${padded.slice(-digits)}` : ''

  return formatNumber(`${sign}${whole}${fraction}`, locale, currency || undefined)
}

export function formatDate(day: string, locale: string): string {
  const date = new Date(`${day}T00:00:00Z`)
  if (Number.isNaN(date.getTime())) {
    return day
  }

  return inLocale(locale, (l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium', timeZone: 'UTC' }).format(date))
}

/** In the browser's time zone. */
export function formatDateTime(iso: string, locale: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return iso
  }

  return inLocale(locale, (l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium', timeStyle: 'short' }).format(date))
}

export function formatSince(iso: string, now: Date, locale: string, finest: 'day' | 'second' = 'second'): string {
  // A date has no time of day, so it is counted from the reader's today.
  const from = finest === 'day' ? Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()) : now.getTime()
  const seconds = (new Date(iso).getTime() - from) / 1000
  if (Number.isNaN(seconds)) {
    return iso
  }
  const format = inLocale(locale, (l) => new Intl.RelativeTimeFormat(l, { numeric: 'auto' }))
  const away = Math.abs(seconds)
  const days = away / 86400
  if (finest === 'day' && days < 1) return format.format(0, 'day')
  if (away < 60) return format.format(0, 'second')
  if (away < 3600) return format.format(Math.trunc(seconds / 60), 'minute')
  if (away < 86400) return format.format(Math.trunc(seconds / 3600), 'hour')
  if (days < 30) return format.format(Math.trunc(seconds / 86400), 'day')
  if (days < 365) return format.format(Math.round(seconds / 86400 / 30.44), 'month')

  return format.format(Math.round(seconds / 86400 / 365.25), 'year')
}

/** Which rows these are, such as "26–50 of 128". */
export function formatRange(page: number, perPage: number, shown: number, total: Counted | null, locale: string): string {
  const written = (value: number) => formatNumber(String(value), locale)
  const before = (page - 1) * perPage
  const range = { from: written(before + 1), to: written(before + shown) }

  return total === null ? m('range', range) : m('rangeOf', { ...range, total: formatCounted(total, locale) })
}

/** How many rows a page without a number shows, such as "25 of 10,000+". */
export function formatShown(shown: number, total: Counted | null, noun: { one: string; many: string }, locale: string): string {
  const count = formatNumber(String(shown), locale)

  return total === null
    ? m('shown', { count, name: shown === 1 ? noun.one : noun.many })
    : m('shownOf', { shown: count, total: formatCounted(total, locale) })
}
