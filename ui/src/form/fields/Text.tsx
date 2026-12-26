import { common, type ControlProps } from './control'

export function Text(props: ControlProps) {
  const { field, values, onChange } = props
  const shared = {
    ...common(props, field.name),
    value: values[field.name] ?? '',
    placeholder: field.placeholder || undefined,
    'aria-required': field.required || undefined,
    autoComplete: 'off',
    dir: 'auto',
  }

  if (field.kind === 'textarea') {
    return (
      <textarea
        {...shared}
        rows={4}
        className={`${shared.className} py-1.5`}
        onChange={(event) => onChange(field.name, event.target.value)}
      />
    )
  }

  return <input {...shared} type={field.kind === 'email' ? 'email' : 'text'} onChange={(event) => onChange(field.name, event.target.value)} />
}
