import { describe, expect, it } from 'vitest'
import { expiryText, progressText, sizeText } from './progress'

describe('how far an export is', () => {
  it('counts the records in the reader’s language', () => {
    expect(progressText(12000, 48210, 'en')).toBe('12,000 of 48,210')
    expect(progressText(12000, 48210, 'de')).toBe('12.000 of 48.210')
  })
})

describe('how big a file is', () => {
  it('uses the unit that keeps it short', () => {
    expect(sizeText(0, 'en')).toBe('0 byte')
    expect(sizeText(999, 'en')).toBe('999 byte')
    expect(sizeText(1500, 'en')).toBe('1.5 kB')
    expect(sizeText(4_200_000, 'en')).toBe('4.2 MB')
    expect(sizeText(2_500_000_000, 'en')).toBe('2.5 GB')
  })
})

describe('when a file is removed', () => {
  // Local times, so that the days are the reader's.
  const now = new Date(2030, 0, 2, 12, 0)
  const at = (day: number, hour: number) => new Date(2030, 0, day, hour, 30).toISOString()

  it('names today and tomorrow, and the date after that', () => {
    expect(expiryText(at(2, 14), now, 'en')).toBe('Removed today at 2:30 PM')
    expect(expiryText(at(3, 14), now, 'en')).toBe('Removed tomorrow at 2:30 PM')
    expect(expiryText(at(9, 14), now, 'en')).toBe('Removed on Jan 9 at 2:30 PM')
  })

  it('isn’t confused by a locale the browser doesn’t know', () => {
    expect(expiryText(at(2, 14), now, 'no_such')).toContain('Removed today at')
  })
})
