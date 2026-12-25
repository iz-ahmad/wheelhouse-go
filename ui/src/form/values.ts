import type { Values } from './state'

type Kind = string

const two = (n: number) => String(n).padStart(2, '0')

/** A value as its input takes it. The value itself stays until the input is edited. */
export function toInput(kind: Kind, value: string | null | undefined): string {
  if (!value) return ''
  if (kind === 'date') return value.slice(0, 10)
  if (kind !== 'datetime') return value

  const at = new Date(value)
  if (Number.isNaN(at.getTime())) return value
  const day = `${String(at.getFullYear()).padStart(4, '0')}-${two(at.getMonth() + 1)}-${two(at.getDate())}`
  const seconds = at.getSeconds() === 0 ? '' : `:${two(at.getSeconds())}`

  return `${day}T${two(at.getHours())}:${two(at.getMinutes())}${seconds}`
}

/** What an edited input stands for: a date and time gets the reader's offset on that date. */
export function fromInput(kind: Kind, text: string): string | null {
  if (text === '') return null
  if (kind !== 'datetime') return text

  const at = new Date(text)
  if (Number.isNaN(at.getTime())) return text
  const offset = -at.getTimezoneOffset()
  const zone = `${offset < 0 ? '-' : '+'}${two(Math.floor(Math.abs(offset) / 60))}:${two(Math.abs(offset) % 60)}`

  return `${text.length === 16 ? `${text}:00` : text}${zone}`
}

interface Starting {
  name: string
  kind: Kind
  default?: string | null
  currencies?: { code: string; decimals?: number }[]
  currency_input?: string
  blank?: boolean
  blank_on_new?: boolean
}

/** What a new record's inputs start with. */
export function initialValues(fields: readonly Starting[]): Values {
  const values: Values = {}
  for (const field of fields) {
    const unset = field.kind === 'toggle' && !field.blank && !field.blank_on_new ? 'false' : null
    values[field.name] = field.default ?? unset
    if (field.currency_input) {
      values[field.currency_input] = field.currencies?.length === 1 ? (field.currencies[0]?.code ?? null) : null
    }
  }

  return values
}
