import { useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { type FormField, type RecordDetail, useEditRecord } from '../api/queries'
import type { components } from '../api/schema'
import { inputNames, type Values } from '../form/state'

export type Result =
  | { kind: 'saved'; record: RecordDetail }
  /** elsewhere: what is wrong is another field, which the cell can't show. */
  | { kind: 'invalid'; message: string; elsewhere: boolean }
  | { kind: 'moved'; values: RecordDetail['values'] }
  | { kind: 'failed'; message: string }

/** What names a field and its inputs. */
type Saved = Pick<FormField, 'name' | 'currency_input'>

/** Saves one field of a record. A save asked for while one is under way is that one. */
export function useEditField(slug: string, key: string) {
  const send = useEditRecord(slug, key)
  const flight = useRef<Promise<Result>>(undefined)
  const [busy, setBusy] = useState(false)

  const save = (field: Saved, values: Values, was: Values): Promise<Result> => {
    if (!flight.current) {
      setBusy(true)
      flight.current = send
        .mutateAsync({ field: field.name, values, was })
        .then(
          (record): Result => ({ kind: 'saved', record }),
          (error: unknown) => refused(error, field),
        )
        .finally(() => {
          flight.current = undefined
          setBusy(false)
        })
    }

    return flight.current
  }

  return { save, busy }
}

function refused(error: unknown, field: Saved): Result {
  if (!(error instanceof ApiError)) throw error
  if (error.status === 409) {
    return { kind: 'moved', values: (error.body as components['schemas']['ApiFieldConflict']).values }
  }
  if (error.status !== 422) return { kind: 'failed', message: error.message }

  const own = inputNames(field).flatMap((name) => error.errors[name] ?? [])
  const all = Object.values(error.errors).flat()
  const elsewhere = own.length === 0 && all.length > 0

  return { kind: 'invalid', message: (elsewhere ? all : own).join(' ') || error.message, elsewhere }
}
