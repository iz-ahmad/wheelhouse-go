import { useState } from 'react'
import { m } from '../../messages'
import { SelectBox } from '../../ui/SelectBox'
import { Chooser, Face, type Option, type Related } from './BelongsTo'
import { common, type ControlProps, inputClass } from './control'

type Props = ControlProps & {
  slug: string
  related: Related | undefined
  onPick: (option: Option | null) => void
  locale?: string | undefined
}

const button = `${inputClass} flex cursor-pointer items-center gap-2 text-start disabled:cursor-default`

/** The type of a record, then the record. The value is "<type>:<key>". */
export function MorphTo(props: Props) {
  const { field, id, slug, values, related, onPick, describedBy, errorOf, locale = '' } = props
  const types = field.types ?? []
  const [chosen, setChosen] = useState(types.length === 1 ? (types[0]?.value ?? '') : '')

  const value = values[field.name] || null
  const colon = value?.indexOf(':') ?? -1
  const type = value === null ? chosen : value.slice(0, colon)
  const key = value === null ? null : value.slice(colon + 1)
  // A record of a type the user may not see can't be searched for.
  const offered = types.some((one) => one.value === type)

  const text = () => {
    if (key === null) return ''
    if (related?.value !== value) return key

    return related.hidden ? m('hiddenRecord') : related.label || key
  }
  const choose = (next: string) => {
    setChosen(next)
    if (value !== null) onPick(null)
  }
  const pick = (option: Option | null) => {
    setChosen(type)
    onPick(option && { value: `${type}:${option.value}`, label: option.label })
  }

  return (
    <div className="grid gap-2 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)]">
      <SelectBox
        // The label and an error lead to the type until there is one.
        id={offered ? `${id}-type` : id}
        aria-label={m('typeOf', { name: field.label })}
        aria-required={field.required || undefined}
        aria-invalid={errorOf(field.name) ? true : undefined}
        aria-describedby={describedBy}
        value={offered ? type : ''}
        onChange={(event) => choose(event.target.value)}
      >
        {(!offered || !field.required) && <option value="">—</option>}
        {types.map((one) => (
          <option key={one.value} value={one.value}>
            {one.label}
          </option>
        ))}
      </SelectBox>
      {offered ? (
        <Chooser
          key={type}
          id={id}
          slug={slug}
          field={field}
          source={{ type }}
          locale={locale}
          face={<Face text={text()} />}
          trigger={{
            ...common(props, field.name),
            type: 'button',
            className: button,
            'aria-labelledby': `${id}-label ${id}-text`,
            'aria-required': field.required || undefined,
          }}
          picked={{ value: key === null ? null : { value: key, label: text() }, onPick: pick }}
          onMade={pick}
        />
      ) : (
        <button
          type="button"
          disabled
          className={button}
          // Stands for the picker, which has this role.
          // oxlint-disable-next-line jsx-a11y/prefer-tag-over-role, jsx-a11y/role-has-required-aria-props
          role="combobox"
          aria-expanded="false"
          aria-labelledby={`${id}-label ${id}-none`}
        >
          <span id={`${id}-none`} className="contents">
            <Face text={text()} />
          </span>
        </button>
      )}
    </div>
  )
}
