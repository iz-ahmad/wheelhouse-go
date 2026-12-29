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
  /** Names the input where no label is shown. */
  label?: string
  readOnly?: boolean
}

export const inputClass = 'field'

/** What every input of the field has. */
export function common({ id, describedBy, errorOf, onLeave, label, readOnly }: ControlProps, name: string, inputId = id) {
  return {
    id: inputId,
    name,
    className: inputClass,
    'aria-invalid': errorOf(name) ? true : undefined,
    'aria-describedby': describedBy,
    'aria-label': label,
    readOnly,
    onBlur: () => onLeave(name),
  }
}
