import { describe, expect, it } from 'vitest'
import { m } from './messages'

describe('m', () => {
  it('fills in the message’s values', () => {
    expect(m('badAnswer', { status: 502 })).toContain('(502)')
  })

  it('takes only keys that exist', () => {
    // Checked by tsc, not run.
    // @ts-expect-error an unknown key must not type-check
    const wrong = () => m('nope')

    expect(wrong).toBeTypeOf('function')
  })
})
