import { ChevronsUpDownIcon } from 'lucide-react'
import { type ComponentProps, type Ref, useState } from 'react'
import type { OptionSource } from '../../api/queries'
import { m } from '../../messages'
import { useKeptFocus, useOnDemand } from '../../shell/onDemand'
import { common, type ControlProps, inputClass } from './control'

const load = () => import('./Picker')

/** What a record says of the one it points at. */
export interface Related {
  value: string | null
  label?: string
  hidden?: boolean
}

export interface Option {
  value: string
  label: string
}

export function Face({ text }: { text: string }) {
  return (
    <>
      <span className="min-w-0 grow truncate">{text || '—'}</span>
      <ChevronsUpDownIcon aria-hidden="true" className="size-4 shrink-0 text-muted" />
    </>
  )
}

type Props = ControlProps & {
  slug: string
  /** What is known of the chosen record: from the record, or from picking it. */
  related: Related | undefined
  onPick: (option: Option | null) => void
  source?: OptionSource | undefined
}

/** A relationship's button, which stands in for the picker until its script is here. */
export function BelongsTo(props: Props) {
  const { field, id, slug, values, related, onPick, source } = props
  const value = values[field.name] ?? null
  const [wanted, setWanted] = useState(false)
  const [Picker, fetch, ask] = useOnDemand(load)
  const keep = useKeptFocus()

  const text = () => {
    if (value === null) return ''
    if (related?.value !== value) return value

    return related.hidden ? m('hiddenRecord') : related.label || value
  }
  const trigger: ComponentProps<'button'> & { ref?: Ref<HTMLButtonElement> } = {
    ...common(props, field.name),
    type: 'button',
    className: `${inputClass} flex cursor-pointer items-center gap-2 text-start`,
    'aria-labelledby': `${id}-label ${id}-text`,
    'aria-required': field.required || undefined,
  }
  const face = (
    <span id={`${id}-text`} className="contents">
      <Face text={text()} />
    </span>
  )

  if (Picker) {
    return (
      <Picker
        slug={slug}
        source={source}
        field={field}
        value={value === null ? null : { value, label: text() }}
        trigger={trigger}
        face={face}
        triggerRef={keep}
        defaultOpen={wanted}
        onPick={onPick}
      />
    )
  }
  const open = () => {
    setWanted(true)
    void ask().then((arrived) => arrived || setWanted(false))
  }

  return (
    <button
      {...trigger}
      ref={keep}
      // Stands for the picker's trigger, which has this role. A select can't open
      // a list with a search box in it.
      // oxlint-disable-next-line jsx-a11y/prefer-tag-over-role, jsx-a11y/role-has-required-aria-props
      role="combobox"
      aria-haspopup="dialog"
      aria-expanded="false"
      onPointerEnter={() => void fetch()}
      onFocus={() => void fetch()}
      onClick={open}
    >
      {face}
    </button>
  )
}
