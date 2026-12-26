import { SelectBox } from '../../ui/SelectBox'
import { common, type ControlProps } from './control'

export function Select(props: ControlProps) {
  const { field, values, onChange } = props
  const chosen = values[field.name] ?? ''
  const options = field.options ?? []

  return (
    <SelectBox
      {...common(props, field.name)}
      value={chosen}
      aria-required={field.required || undefined}
      onChange={(event) => onChange(field.name, event.target.value)}
    >
      {(chosen === '' || !field.required) && <option value="">—</option>}
      {chosen !== '' && !options.some((option) => option.value === chosen) && <option value={chosen}>{chosen}</option>}
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </SelectBox>
  )
}
