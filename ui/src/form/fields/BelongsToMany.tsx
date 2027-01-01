import { PlusIcon, XIcon } from 'lucide-react'
import type { OptionSource } from '../../api/queries'
import { m } from '../../messages'
import { Chooser, type Option } from './BelongsTo'
import { common, type ControlProps, inputClass } from './control'

type Props = ControlProps & {
  slug: string
  chosen: Option[]
  onPickMany: (options: Option[]) => void
  source?: OptionSource | undefined
  locale?: string | undefined
}

/** The records of a many-to-many, as chips, and a picker that adds and removes them. */
export function BelongsToMany(props: Props) {
  const { field, id, slug, chosen, onPickMany, source, locale = '' } = props

  return (
    <div className="flex min-w-0 flex-col gap-2">
      {chosen.length > 0 && (
        <ul aria-label={field.label} className="flex flex-wrap gap-1.5">
          {chosen.map((option) => (
            <li key={option.value} className="flex max-w-full items-center gap-1 rounded-md bg-tint ps-2.5 pe-0.5">
              <span dir="auto" className="min-w-0 wrap-anywhere">
                {option.label}
              </span>
              <button
                type="button"
                aria-label={m('removeOne', { name: option.label })}
                className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-sunken"
                onClick={(event) => {
                  // The button goes with its chip.
                  const item = event.currentTarget.closest('li')
                  const next = (item?.nextElementSibling ?? item?.previousElementSibling)?.querySelector('button')
                  ;(next ?? document.getElementById(id))?.focus()
                  onPickMany(chosen.filter((other) => other.value !== option.value))
                }}
              >
                <XIcon aria-hidden="true" className="size-4" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <Chooser
        id={id}
        slug={slug}
        field={field}
        source={source}
        locale={locale}
        face={
          <>
            <span className="min-w-0 grow truncate text-muted">{m('chooseMore')}</span>
            <PlusIcon aria-hidden="true" className="size-4 shrink-0 text-muted" />
          </>
        }
        trigger={{
          ...common(props, field.name),
          type: 'button',
          className: `${inputClass} flex cursor-pointer items-center gap-2 text-start`,
          'aria-labelledby': `${id}-label ${id}-text`,
          'aria-required': field.required || undefined,
        }}
        picked={{ multiple: true, value: chosen, onPick: onPickMany }}
        onMade={(option) => onPickMany([...chosen, option])}
      />
    </div>
  )
}
