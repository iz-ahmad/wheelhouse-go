import { type Conditional, visible } from './conditions'
import { listOf } from './list'

export type Values = Record<string, string | null>
export type Errors = Record<string, string[]>

export interface FormState {
  /** What the record has, or what a new one starts with. */
  base: Values
  values: Values
  errors: Errors
  version: string | null
}

export type Action =
  | { type: 'change'; name: string; value: string }
  | { type: 'errors'; errors: Errors }
  | { type: 'checked'; names: string[]; errors: Errors }
  | { type: 'saved'; values: Values; version: string | null }
  /** A save was refused because the record changed: these are its values now, and mine on top. */
  | { type: 'merged'; theirs: { values: Values; version: string | null }; values: Values }

export const start = (values: Values, version: string | null): FormState => ({ base: values, values, errors: {}, version })

export function reduce(state: FormState, action: Action): FormState {
  switch (action.type) {
    case 'change': {
      const values = { ...state.values, [action.name]: action.value === '' ? null : action.value }

      return { ...state, values, errors: without(state.errors, [action.name]) }
    }
    case 'errors':
      return { ...state, errors: action.errors }
    case 'checked':
      return { ...state, errors: { ...without(state.errors, action.names), ...action.errors } }
    case 'saved':
      return start(action.values, action.version)
    case 'merged':
      return { base: action.theirs.values, values: action.values, errors: {}, version: action.theirs.version }
  }
}

const without = (errors: Errors, names: string[]): Errors =>
  Object.fromEntries(Object.entries(errors).filter(([name]) => !names.includes(name)))

// A textarea writes every line ending as \n, and no value and empty text look
// alike in an input.
export const sameValue = (a: string | null | undefined, b: string | null | undefined) =>
  (a ?? '').replaceAll('\r\n', '\n') === (b ?? '').replaceAll('\r\n', '\n')

export const isDirty = (state: FormState): boolean =>
  Object.keys({ ...state.base, ...state.values }).some((name) => !sameValue(state.values[name], state.base[name]))

/** What a save sends, by input name. */
export type Sent = Record<string, string | string[] | null>

export interface Sendable extends Conditional {
  kind?: string
  read_only: boolean
  only_on_create: boolean
  currency_input?: string
}

export const inputNames = (field: { name: string; currency_input?: string }): string[] =>
  field.currency_input ? [field.name, field.currency_input] : [field.name]

/**
 * What a save sends: the shown fields that can be written, and the version on an
 * edit. fixed are fields the server fills in, such as a parent's key.
 */
export function payload(state: FormState, fields: readonly Sendable[], mode: 'create' | 'update', fixed: readonly string[] = []): Sent {
  const shown = visible(fields, state.values)
  const out: Sent = state.version === null ? {} : { _version: state.version }
  for (const field of fields) {
    if (field.read_only || (mode === 'update' && field.only_on_create) || !shown.has(field.name) || fixed.includes(field.name)) {
      continue
    }
    if (field.kind === 'belongs_to_many') {
      out[field.name] = listOf(state.values[field.name])

      continue
    }
    for (const name of inputNames(field)) {
      out[name] = state.values[name] ?? null
    }
  }

  return out
}
