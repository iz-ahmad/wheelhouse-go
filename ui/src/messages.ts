import english from '../../internal/messages/en.json'

export type MessageKey = keyof typeof english

// Set once, before the first render, from what the page carries.
let translated: Readonly<Record<string, string>> = {}

export function translate(messages: Readonly<Record<string, string>>) {
  translated = messages
}

export function m(key: MessageKey, values: Record<string, string | number> = {}): string {
  const text = translated[key] ?? english[key]

  return text.replace(/\{(\w+)\}/g, (whole, name: string) => String(values[name] ?? whole))
}
