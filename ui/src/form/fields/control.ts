import type { FormField } from '../../api/queries'
import type { Values } from '../state'

export interface ControlProps {
  field: FormField
  id: string
  values: Values
  describedBy: string | undefined
  errorOf: (name: string) => string[] | undefined
  onChange: (name: string, value: string) => void
  onLeave: (name: string) => void
}

export const inputClass = 'field'

/** What every input of the field has. */
export function common({ id, describedBy, errorOf, onLeave }: ControlProps, name: string, inputId = id) {
  return {
    id: inputId,
    name,
    className: inputClass,
    'aria-invalid': errorOf(name) ? true : undefined,
    'aria-describedby': describedBy,
    onBlur: () => onLeave(name),
  }
}
