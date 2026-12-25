import { common, type ControlProps } from './control'

// A text input: type=number drops what it can't read, and rounds what it can.
export function NumberInput(props: ControlProps) {
  const { field, values, onChange } = props

  return (
    <input
      {...common(props, field.name)}
      type="text"
      inputMode="decimal"
      autoComplete="off"
      dir="ltr"
      value={values[field.name] ?? ''}
      placeholder={field.placeholder || undefined}
      aria-required={field.required || undefined}
      onChange={(event) => onChange(field.name, event.target.value)}
    />
  )
}
