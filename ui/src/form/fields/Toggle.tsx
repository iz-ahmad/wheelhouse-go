import { m } from '../../messages'
import { common, type ControlProps } from './control'

/** Whether the toggle also offers "not set", for which it is a select. */
export const offersNotSet = (field: ControlProps['field'], creating: boolean) => field.blank || (creating && field.blank_on_new)

export function Toggle(props: ControlProps & { creating: boolean }) {
  const { field, values, onChange, creating } = props
  const shared = common(props, field.name)

  if (offersNotSet(field, creating)) {
    return (
      <select {...shared} value={values[field.name] ?? ''} onChange={(event) => onChange(field.name, event.target.value)}>
        <option value="">{m('notSet')}</option>
        <option value="true">{m('yes')}</option>
        <option value="false">{m('no')}</option>
      </select>
    )
  }

  return (
    <input
      {...shared}
      type="checkbox"
      className="size-4 accent-accent"
      checked={values[field.name] === 'true'}
      onChange={(event) => onChange(field.name, String(event.target.checked))}
    />
  )
}
