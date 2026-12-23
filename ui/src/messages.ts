// Every string the interface shows. 0.1 is English only; keeping them here is
// what lets another language be added without hunting through components.
const messages = {
  ready: 'wheelhouse-go is ready',
  loading: 'Loading…',
  loadFailed: 'The panel couldn’t load.',
  retry: 'Retry',
  reload: 'Reload',
  tooSlow: 'The server is taking too long to answer. Check your connection and try again.',
  sessionEnded: 'Your session has ended. Sign in again, then reload this page.',
  unreachable: "The server can't be reached. Check your connection.",
  badAnswer: "The server answered with something the panel can't read ({status}).",
  noSettings: 'The page has no panel settings. Reload it.',
} as const

export type MessageKey = keyof typeof messages

export function m(key: MessageKey, values: Record<string, string | number> = {}): string {
  return messages[key].replace(/\{(\w+)\}/g, (whole, name: string) => String(values[name] ?? whole))
}
