import { CircleAlertIcon } from 'lucide-react'
import type { OptionSource } from '../api/queries'
import { m } from '../messages'
import { BelongsTo, type Option, type Related } from './fields/BelongsTo'
import { BelongsToMany } from './fields/BelongsToMany'
import type { ControlProps } from './fields/control'
import { DateTime } from './fields/DateTime'
import { Money } from './fields/Money'
import { MorphTo } from './fields/MorphTo'
import { NumberInput } from './fields/Number'
import { Select } from './fields/Select'
import { Text } from './fields/Text'
import { offersNotSet, Toggle } from './fields/Toggle'
import { inputNames } from './state'

export type InputProps = ControlProps & {
  creating: boolean
  slug: string
  /** What is known of the record a relationship points at. */
  related: Related | undefined
  onPick: (option: Option | null) => void
  /** The records a many-to-many field holds. */
  chosen?: Option[] | undefined
  onPickMany?: ((options: Option[]) => void) | undefined
  locale?: string | undefined
  /** Where a picker's records come from. */
  source?: OptionSource | undefined
}

/** The input for the field's kind, without its label. */
export function Control(props: InputProps) {
  switch (props.field.kind) {
    case 'number':
    case 'decimal':
      return <NumberInput {...props} />
    case 'money':
      return <Money {...props} />
    case 'belongs_to':
      return <BelongsTo {...props} />
    case 'belongs_to_many':
      return <BelongsToMany {...props} chosen={props.chosen ?? []} onPickMany={props.onPickMany ?? (() => {})} />
    case 'morph_to':
      return <MorphTo {...props} />
    case 'select':
      return <Select {...props} />
    case 'toggle':
      return <Toggle {...props} />
    case 'date':
    case 'datetime':
      return <DateTime {...props} />
    default:
      return <Text {...props} />
  }
}

const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone

/** What helps to fill a field, or nothing. */
export const helpOf = (field: InputProps['field']) =>
  [field.help, field.kind === 'datetime' ? m('timeZone', { zone: zone() }) : ''].filter(Boolean).join(' ')

/** One field: its label, its input, what helps to fill it and what is wrong with it. */
export function Field(props: Omit<InputProps, 'describedBy'>) {
  const { field, id, errorOf, creating } = props
  const help = helpOf(field)
  const errors = inputNames(field).flatMap((name) => errorOf(name) ?? [])
  const describedBy = [help && `${id}-help`, errors.length > 0 && `${id}-error`].filter(Boolean).join(' ') || undefined
  const checkbox = field.kind === 'toggle' && !offersNotSet(field, creating)
  const label = (
    <label id={`${id}-label`} htmlFor={id} className="font-medium wrap-anywhere">
      {field.label}
      {field.required && <span className="font-normal text-muted"> {m('required')}</span>}
    </label>
  )
  const control = <Control {...props} describedBy={describedBy} />

  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {checkbox ? (
        <div className="flex min-h-9 items-center gap-2.5">
          {control}
          {label}
        </div>
      ) : (
        <>
          {label}
          {control}
        </>
      )}
      {help && (
        <p id={`${id}-help`} className="text-[0.8125rem] text-muted wrap-anywhere">
          {help}
        </p>
      )}
      {errors.length > 0 && (
        <div className="appear flex items-start gap-1.5 text-[0.8125rem] text-danger">
          <CircleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
          <p id={`${id}-error`} className="min-w-0 wrap-anywhere">
            {errors.join(' ')}
          </p>
        </div>
      )}
    </div>
  )
}
