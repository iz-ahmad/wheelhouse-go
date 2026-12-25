import { describe, expect, it } from 'vitest'
import { m, translate } from './messages'

describe('m', () => {
  it('fills in the message’s values', () => {
    expect(m('badAnswer', { status: 502 })).toContain('(502)')
  })

  it('prefers the text the page carries, and keeps English for the rest', () => {
    translate({ retry: 'Reintentar', badAnswer: 'Respuesta rara ({status}).' })

    expect(m('retry')).toBe('Reintentar')
    expect(m('badAnswer', { status: 502 })).toBe('Respuesta rara (502).')
    expect(m('reload')).toBe('Reload')

    translate({})
    expect(m('retry')).toBe('Retry')
  })

  it('takes only keys that exist', () => {
    // Checked by tsc, not run.
    // @ts-expect-error an unknown key must not type-check
    const wrong = () => m('nope')

    expect(wrong).toBeTypeOf('function')
  })
})
