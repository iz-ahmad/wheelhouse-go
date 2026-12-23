/** What the panel's page tells the interface about where it runs. */
export interface PanelConfig {
  path: string
  apiBase: string
  brand: string
}

/** Reads the settings the page carries in data-config. */
export function readConfig(root: HTMLElement): PanelConfig {
  let value: unknown
  try {
    value = JSON.parse(root.dataset.config ?? '')
  } catch (cause) {
    throw new Error('wheelhouse: data-config is missing or isn’t JSON', { cause })
  }

  if (!isConfig(value)) {
    throw new Error('wheelhouse: data-config lacks path, apiBase or brand')
  }

  return value
}

function isConfig(value: unknown): value is PanelConfig {
  if (typeof value !== 'object' || value === null) {
    return false
  }

  return (['path', 'apiBase', 'brand'] as const).every(
    (key) => key in value && typeof (value as Record<string, unknown>)[key] === 'string',
  )
}
