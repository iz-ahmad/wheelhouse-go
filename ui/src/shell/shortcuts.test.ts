import { afterEach, describe, expect, it } from 'vitest'
import { ignored, letter, pressed } from './shortcuts'

// The event as a listener on the window gets it, from the element that has focus.
function keydown(on: Element, init: KeyboardEventInit): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
  on.dispatchEvent(event)

  return event
}

function focused(html: string): Element {
  document.body.innerHTML = html

  return document.querySelector('[data-here]') ?? document.body
}

afterEach(() => (document.body.innerHTML = ''))

describe('a shortcut of one key', () => {
  it.each([
    ['the page', ''],
    ['a button', '<button data-here>Save</button>'],
    ['a checkbox', '<input type="checkbox" data-here>'],
    ['a link', '<a href="/x" data-here>Products</a>'],
  ])('answers on %s', (_, html) => {
    expect(ignored(keydown(focused(html), { key: 'n' }), true)).toBe(false)
  })

  it.each([
    ['a text input', '<input data-here>'],
    ['a search input', '<input type="search" data-here>'],
    ['a number input', '<input type="number" data-here>'],
    ['a date input', '<input type="date" data-here>'],
    ['a text area', '<textarea data-here></textarea>'],
    ['a select', '<select data-here></select>'],
    ['editable text', '<div contenteditable="true"><p data-here></p></div>'],
    ['a text box of a library', '<div role="textbox" tabindex="0" data-here></div>'],
    ['a combobox', '<button role="combobox" data-here></button>'],
  ])('is ignored while typing in %s', (_, html) => {
    expect(ignored(keydown(focused(html), { key: 'n' }), true)).toBe(true)
  })

  it.each(['dialog', 'alertdialog', 'menu', 'listbox'])('is ignored with a %s open', (role) => {
    expect(ignored(keydown(focused(`<div role="${role}"></div>`), { key: 'n' }), true)).toBe(true)
  })

  it.each([{ ctrlKey: true }, { altKey: true }, { metaKey: true }, { isComposing: true }, { repeat: true }])(
    'is ignored with %o',
    (held) => {
      expect(ignored(keydown(document.body, { key: 'n', ...held }), true)).toBe(true)
    },
  )

  it('is ignored when something else has taken it', () => {
    const event = new KeyboardEvent('keydown', { key: 'n', cancelable: true })
    event.preventDefault()

    expect(ignored(event, true)).toBe(true)
  })

  it('is ignored when turned off', () => {
    expect(ignored(keydown(document.body, { key: 'n' }), false)).toBe(true)
  })

  it.each([
    ['n', { key: 'n' }, true],
    ['n', { key: 'N' }, true],
    ['n', { key: 'N', shiftKey: true }, false],
    ['?', { key: '?', shiftKey: true }, true],
    ['/', { key: '/', shiftKey: true }, true],
    ['e', { key: 'r' }, false],
  ] as const)('%s is pressed by %o: %s', (key, init, is) => {
    expect(pressed(new KeyboardEvent('keydown', init), key)).toBe(is)
  })
})

describe('a letter held with Control or Command', () => {
  it.each([
    ['s', 'KeyS'],
    ['S', 'KeyS'],
    // Dvorak has it on another key.
    ['s', 'Semicolon'],
    // Russian, Bangla and Greek type no Latin letter on this one.
    ['ы', 'KeyS'],
    ['স', 'KeyS'],
    ['σ', 'KeyS'],
  ])('counts %s from %s as S', (key, code) => {
    expect(letter(new KeyboardEvent('keydown', { key, code }), 's')).toBe(true)
  })

  it.each([
    ['o', 'KeyS'],
    [';', 'KeyS'],
    ['ы', 'KeyK'],
    ['Enter', 'KeyS'],
  ])('doesn’t count %s from %s as S', (key, code) => {
    expect(letter(new KeyboardEvent('keydown', { key, code }), 's')).toBe(false)
  })
})
