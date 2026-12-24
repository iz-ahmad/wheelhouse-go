// Values arrive as text, so that no digit is lost to a float on the way.

type Numeric = `${number}`

const isNumeric = (text: string): text is Numeric => /^-?\d+(\.\d+)?$/.test(text)

// A locale the browser can't take falls back to its own.
function inLocale<T>(locale: string, make: (locale?: string) => T): T {
  try {
    return make(locale)
  } catch {
    return make()
  }
}

/** A currency code from the data may be one Intl refuses. */
function currencyDigits(currency: string): number | undefined {
  try {
    return new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits
  } catch {
    return undefined
  }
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

/** An amount in minor units, such as cents, with its currency's own digits. */
export function formatMoney(minor: string, currency: string, locale: string): string {
  if (!/^-?\d+$/.test(minor)) {
    return minor
  }
  const digits = currencyDigits(currency) ?? 2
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
