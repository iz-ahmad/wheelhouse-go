export interface PanelConfig {
  path: string
  apiBase: string
  brand: string
  logo: string
  darkLogo: string
  locale: string
  signIn: string
  signOut: string
  /** Milliseconds a notice stays, and 0 for until it is closed. */
  noticeFor: number
  messages: Record<string, string>
}

export function readConfig(root: HTMLElement): PanelConfig {
  let value: unknown
  try {
    value = JSON.parse(root.dataset.config ?? '')
  } catch (cause) {
    throw new Error('wheelhouse: data-config is missing or isn’t JSON', { cause })
  }

  if (!isConfig(value)) {
    throw new Error('wheelhouse: data-config lacks a setting')
  }

  return value
}

function isConfig(value: unknown): value is PanelConfig {
  if (typeof value !== 'object' || value === null) {
    return false
  }

  const settings = value as Record<string, unknown>

  return (
    (['path', 'apiBase', 'brand', 'logo', 'darkLogo', 'locale', 'signIn', 'signOut'] as const).every(
      (key) => typeof settings[key] === 'string',
    ) &&
    typeof settings.noticeFor === 'number' &&
    isTexts(settings.messages)
  )
}

function isTexts(value: unknown): boolean {
  return (
    typeof value === 'object' &&
    value !== null &&
    !Array.isArray(value) &&
    Object.values(value).every((text) => typeof text === 'string')
  )
}
