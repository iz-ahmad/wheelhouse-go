import { ChevronsUpDownIcon } from 'lucide-react'
import { type ComponentProps, type Ref, useCallback, useRef, useState } from 'react'
import { m } from '../../messages'
import { useOnDemand } from '../../shell/onDemand'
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

type Props = ControlProps & { slug: string; related: Related | undefined }

/** A relationship's button, which stands in for the picker until its script is here. */
export function BelongsTo(props: Props) {
  const { field, id, slug, values, related, onChange } = props
  const value = values[field.name] ?? null
  const [picked, setPicked] = useState<Option>()
  const [wanted, setWanted] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const focused = useRef(false)
  const arrive = useCallback(() => {
    focused.current ||= button.current !== null && document.activeElement === button.current
  }, [])
  const [Picker, fetch] = useOnDemand(load, arrive)
  const takeFocus = useCallback((trigger: HTMLButtonElement | null) => {
    if (focused.current) {
      focused.current = false
      trigger?.focus()
    }
  }, [])

  const text = () => {
    if (value === null) return ''
    if (picked?.value === value) return picked.label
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
        field={field}
        value={value === null ? null : { value, label: text() }}
        trigger={trigger}
        face={face}
        triggerRef={takeFocus}
        defaultOpen={wanted}
        onPick={(option) => {
          setPicked(option ?? undefined)
          onChange(field.name, option?.value ?? '')
        }}
      />
    )
  }
  const open = () => {
    setWanted(true)
    void fetch().then((arrived) => arrived || setWanted(false))
  }

  return (
    <button
      {...trigger}
      ref={button}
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
