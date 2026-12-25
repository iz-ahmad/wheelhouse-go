import { m } from '../../messages'
import { SelectBox } from '../../ui/SelectBox'
import { common, type ControlProps } from './control'
import { NumberInput } from './Number'

export function Money(props: ControlProps) {
  const { field, values, onChange } = props
  const name = field.currency_input
  if (!name) {
    return (
      <div className="flex items-center gap-2">
        <NumberInput {...props} />
        <span className="text-muted">{field.currencies?.[0]?.code}</span>
      </div>
    )
  }

  const chosen = values[name] ?? ''
  const codes = field.currencies?.map((currency) => currency.code)
  const currency = {
    ...common(props, name, `${props.id}-currency`),
    'aria-label': m('currencyOf', { name: field.label }),
    value: chosen,
  }

  return (
    <div className="flex items-start gap-2">
      <div className="min-w-0 grow">
        <NumberInput {...props} />
      </div>
      {/* The input's own class is full width, so its box sets the size. */}
      <div className="w-24 shrink-0">
        {codes ? (
          <SelectBox {...currency} onChange={(event) => onChange(name, event.target.value)}>
            {chosen === '' && <option value="">—</option>}
            {/* A record may hold a code the form no longer offers. */}
            {chosen !== '' && !codes.includes(chosen) && <option value={chosen}>{chosen}</option>}
            {codes.map((code) => (
              <option key={code} value={code}>
                {code}
              </option>
            ))}
          </SelectBox>
        ) : (
          <input
            {...currency}
            maxLength={3}
            autoComplete="off"
            dir="ltr"
            onChange={(event) => onChange(name, event.target.value.toUpperCase())}
          />
        )}
      </div>
    </div>
  )
}
