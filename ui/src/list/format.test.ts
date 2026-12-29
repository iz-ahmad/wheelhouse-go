import { describe, expect, it } from 'vitest'
import { decimalSeparator, formatCounted, formatDate, formatMoney, formatNumber, formatRange, formatShown, formatSince } from './format'

const plain = (text: string) => text.replace(/\s/g, ' ')

describe('formatCounted', () => {
  it.each([
    [{ count: 4210, more: false }, '4,210'],
    [{ count: 10000, more: true }, '10,000+'],
    [{ count: 0, more: false }, '0'],
  ])('writes %o as %s', (counted, want) => {
    expect(formatCounted(counted, 'en')).toBe(want)
  })
})

describe('formatRange', () => {
  it.each([
    [{ count: 128, more: false }, '26–50 of 128'],
    [{ count: 10000, more: true }, '26–50 of 10,000+'],
    [null, '26–50'],
  ])('writes the rows of a numbered page with %o', (total, want) => {
    expect(formatRange(2, 25, 25, total, 'en')).toBe(want)
  })
})

describe('formatShown', () => {
  it.each([
    [25, { count: 10000, more: true }, '25 of 10,000+'],
    [25, { count: 4210, more: false }, '25 of 4,210'],
    [25, null, '25 events'],
    [1, null, '1 event'],
  ])('writes %s rows of a cursor page with %o', (shown, total, want) => {
    expect(formatShown(shown, total, { one: 'event', many: 'events' }, 'en')).toBe(want)
  })
})

describe('formatMoney', () => {
  it.each([
    ['995', 'EUR', '€9.95'],
    ['995', 'JPY', '¥995'],
    ['4250', 'KWD', 'KWD 4.250'],
    ['5', 'EUR', '€0.05'],
    ['-5', 'EUR', '-€0.05'],
    ['123456789012345678', 'EUR', '€1,234,567,890,123,456.78'],
    // A sum can be longer than any one value, and no digit may be lost to a float.
    ['12345678901234567890', 'EUR', '€123,456,789,012,345,678.90'],
    // Intl gives these as cash amounts in some browsers, with no decimals.
    ['150000', 'PKR', 'PKR 1,500.00'],
    ['150000', 'HUF', 'HUF 1,500.00'],
    ['150000', 'huf', 'HUF 1,500.00'],
    ['150000', 'RSD', 'RSD 1,500.00'],
    ['150000', 'IQD', 'IQD 150.000'],
    ['150000', 'BTC', 'BTC 1,500.00'],
  ])('writes %s %s with the currency’s own digits', (minor, currency, want) => {
    expect(plain(formatMoney(minor, currency, 'en'))).toBe(want)
  })

  it.each([
    ['995', 'euro', '9.95 euro'],
    ['995', '', '9.95'],
  ])('never throws on the currency %s "%s" from the data', (minor, currency, want) => {
    expect(formatMoney(minor, currency, 'en')).toBe(want)
  })

  it('shows what is not an amount as it came', () => {
    expect(formatMoney('free', 'EUR', 'en')).toBe('free')
  })

  // An amount the server reads as number.Cents does says its own decimals.
  it.each([
    ['1250', 'KWD', 2, 'KWD 12.500'],
    ['1250', 'CLF', 2, 'CLF 12.5000'],
    ['1250', 'EUR', 2, '€12.50'],
    ['1250', 'JPY', 0, '¥1,250'],
  ])('reads %s %s with %i decimals', (minor, currency, decimals, want) => {
    expect(plain(formatMoney(minor, currency, 'en', decimals))).toBe(want)
  })
})

describe('formatNumber', () => {
  it('writes a whole amount with all its currency’s digits', () => {
    expect(plain(formatNumber('1500', 'en', 'RSD'))).toBe('RSD 1,500.00')
    expect(plain(formatNumber('1500', 'en', 'JPY'))).toBe('¥1,500')
  })

  it.each([
    ['1234567', '1,234,567'],
    ['12345678901234567890', '12,345,678,901,234,567,890'],
    ['0.123456789', '0.123456789'],
    ['1234.50', '1,234.50'],
    ['-12', '-12'],
    ['NaN', 'NaN'],
    ['+Inf', '+Inf'],
    ['', ''],
  ])('writes %s without losing a digit', (value, want) => {
    expect(formatNumber(value, 'en')).toBe(want)
  })

  it('writes an amount of whole units with its currency', () => {
    expect(formatNumber('1234.5', 'en', 'EUR')).toBe('€1,234.50')
    expect(formatNumber('1.2345', 'en', 'EUR')).toBe('€1.2345')
    expect(formatNumber('12', 'en', 'nope!')).toBe('12 nope!')
  })

  it('follows the locale, and survives one the browser does not know', () => {
    expect(plain(formatNumber('1234.5', 'de'))).toBe('1.234,5')
    expect(formatNumber('1234', 'x')).not.toBe('')
  })
})

describe('dates', () => {
  it('shows a calendar date as that day everywhere', () => {
    expect(formatDate('2026-01-01', 'en')).toBe('Jan 1, 2026')
    expect(formatDate('soon', 'en')).toBe('soon')
  })

  const now = new Date('2026-12-24T12:00:00Z')

  it('counts a date in whole days', () => {
    const noon = new Date(2026, 11, 24, 12)

    expect(formatSince('2026-12-24', noon, 'en', 'day')).toBe('today')
    expect(formatSince('2026-12-23', noon, 'en', 'day')).toBe('yesterday')
  })

  it.each([
    ['2026-12-24T11:59:40Z', 'now'],
    ['2026-12-24T11:55:00Z', '5 minutes ago'],
    ['2026-12-24T09:00:00Z', '3 hours ago'],
    ['2026-12-23T11:00:00Z', 'yesterday'],
    ['2026-12-14T12:00:00Z', '10 days ago'],
    ['2026-09-24T12:00:00Z', '3 months ago'],
    ['2024-12-24T12:00:00Z', '2 years ago'],
    ['2026-12-27T12:00:00Z', 'in 3 days'],
    ['never', 'never'],
  ])('says %s is %s', (iso, want) => {
    expect(formatSince(iso, now, 'en')).toBe(want)
  })
})

describe('decimalSeparator', () => {
  it('is the language’s', () => {
    expect(decimalSeparator('en')).toBe('.')
    expect(decimalSeparator('de')).toBe(',')
    expect(decimalSeparator('pt-BR')).toBe(',')
  })

  it('falls back for a locale the browser can’t take', () => {
    expect(['.', ',']).toContain(decimalSeparator('not a locale'))
  })
})
