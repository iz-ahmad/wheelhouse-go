import { useState } from 'react'
import { fromInput, toInput } from '../values'
import { common, type ControlProps } from './control'

export function DateTime(props: ControlProps) {
  const { field, values, onChange } = props
  const value = values[field.name] ?? null
  // While the input is edited its own text is kept: a half-typed date has no
  // value to show back.
  const [typed, setTyped] = useState<{ text: string; value: string | null }>()
  const text = typed && typed.value === value ? typed.text : toInput(field.kind, value)

  return (
    <input
      {...common(props, field.name)}
      type={field.kind === 'date' ? 'date' : 'datetime-local'}
      step={field.kind === 'datetime' && text.length > 16 ? 1 : undefined}
      value={text}
      aria-required={field.required || undefined}
      onChange={(event) => {
        const next = fromInput(field.kind, event.target.value)
        setTyped({ text: event.target.value, value: next })
        onChange(field.name, next ?? '')
      }}
    />
  )
}
