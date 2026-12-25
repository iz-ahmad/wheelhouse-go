import { describe, expect, it } from 'vitest'
import { readConfig } from './config'

function root(config?: string): HTMLElement {
  const element = document.createElement('div')
  if (config !== undefined) {
    element.dataset.config = config
  }
  return element
}

describe('readConfig', () => {
  it('returns the settings the page carries', () => {
    const config = {
      path: '/admin',
      apiBase: '/admin/api/v1',
      brand: 'Acme "Admin" <3',
      logo: '',
      darkLogo: '',
      locale: 'en',
      signIn: '/admin/login',
      signOut: '',
      noticeFor: 4000,
      messages: { retry: 'Reintentar' },
    }

    expect(readConfig(root(JSON.stringify(config)))).toEqual(config)
  })

  it.each([
    ['no attribute', undefined],
    ['broken JSON', '{"path":'],
    ['not an object', '"/admin"'],
    ['a missing setting', '{"path":"/admin","brand":"Acme"}'],
    [
      'messages that are not texts',
      '{"path":"/a","apiBase":"/a","brand":"A","logo":"","darkLogo":"","locale":"en","signIn":"","signOut":"","noticeFor":4000,"messages":{"retry":1}}',
    ],
    [
      'a notice time that is not a number',
      '{"path":"/a","apiBase":"/a","brand":"A","logo":"","darkLogo":"","locale":"en","signIn":"","signOut":"","noticeFor":"4","messages":{}}',
    ],
  ])('says what is wrong with %s', (_name, value) => {
    expect(() => readConfig(root(value))).toThrow(/data-config/)
  })
})
