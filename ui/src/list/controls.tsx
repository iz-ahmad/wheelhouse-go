import { useId, useState } from 'react'
import { Face, type Option } from '../form/fields/BelongsTo'
import Picker from '../form/fields/Picker'
import { m } from '../messages'
import { longestSearch } from './listState'

const row = 'flex min-h-8 cursor-pointer items-center gap-2 wrap-anywhere'
const box = 'size-4 shrink-0 accent-mark'
// With more, finding one takes a search.
const plenty = 8

interface ChoicesProps {
  filter: { label: string; options?: Option[] | undefined }
  given: readonly string[]
  onChange: (next: string[]) => void
}

export function Choices({ filter, given, onChange }: ChoicesProps) {
  const [typed, setTyped] = useState('')
  const options = filter.options ?? []
  const sought = typed.toLocaleLowerCase()
  const shown = options.filter((option) => option.label.toLocaleLowerCase().includes(sought))

  return (
    <>
      {options.length > plenty && (
        <input
          type="search"
          aria-label={m('searchFor', { name: filter.label })}
          placeholder={m('search')}
          maxLength={longestSearch}
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
          dir="auto"
          className="field"
        />
      )}
      {shown.map((option) => (
        <label key={option.value} className={row}>
          <input
            type="checkbox"
            className={box}
            checked={given.includes(option.value)}
            onChange={(event) =>
              onChange(
                options
                  .map((one) => one.value)
                  .filter((value) => (value === option.value ? event.target.checked : given.includes(value))),
              )
            }
          />
          {option.label}
        </label>
      ))}
      {shown.length === 0 && <p className="text-muted">{m('noOptions')}</p>}
    </>
  )
}

/** any offers to leave it unanswered. */
export function YesNo({ given, any = true, onChange }: { given: string; any?: boolean; onChange: (value: string) => void }) {
  const name = useId()
  const answers = [
    ...(any ? [['', m('any')] as const] : []),
    ['true', m('yes')] as const,
    ['false', m('no')] as const,
  ]

  return (
    <div className="flex flex-wrap gap-4">
      {answers.map(([value, label]) => (
        <label key={value} className={row}>
          <input
            type="radio"
            name={name}
            className={box}
            checked={(given === 'true' || given === 'false' ? given : '') === value}
            onChange={() => onChange(value)}
          />
          {label}
        </label>
      ))}
    </div>
  )
}

interface RecordsProps {
  slug: string
  filter: { name: string; label: string }
  given: readonly string[]
  named: Option[]
  onChange: (next: string[]) => void
  /** Told of the record picked, to name it where the panel doesn't stay. */
  onNamed?: (option: Option) => void
}

/** The records chosen, and a picker that adds one. It sits in a fieldset. */
export function Records({ slug, filter, given, named, onChange, onNamed }: RecordsProps) {
  const [picked, setPicked] = useState<Option[]>([])
  const names = new Map([...picked, ...named].map((option) => [option.value, option.label]))
  const choose = m('chooseFor', { name: filter.label })

  return (
    <>
      {given.map((value) => (
        <label key={value} className={row}>
          <input
            type="checkbox"
            className={box}
            checked
            onChange={(event) => {
              const group = event.currentTarget.closest('fieldset')
              // Not every input: the picker has a hidden one of its own.
              const boxes = group?.querySelectorAll<HTMLInputElement>('input[type="checkbox"]') ?? []
              const rest = [...boxes].filter((one) => one !== event.currentTarget)
              ;(rest[0] ?? group?.querySelector('button'))?.focus()
              onChange(given.filter((one) => one !== value))
            }}
          />
          {names.get(value) ?? m('hiddenRecord')}
        </label>
      ))}
      <Picker
        slug={slug}
        source="filters"
        field={{ name: filter.name, label: filter.label, required: true }}
        value={null}
        trigger={{ type: 'button', className: 'field flex cursor-pointer items-center gap-2 text-start', 'aria-label': choose }}
        face={<Face text={choose} />}
        triggerRef={null}
        defaultOpen={false}
        onPick={(option) => {
          if (option && !given.includes(option.value)) {
            setPicked((all) => [...all, option])
            onNamed?.(option)
            onChange([...given, option.value])
          }
        }}
      />
    </>
  )
}
