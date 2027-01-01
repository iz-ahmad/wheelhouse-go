import { ChevronsUpDownIcon } from 'lucide-react'
import { type ComponentProps, type Ref, useCallback, useRef, useState } from 'react'
import type { OptionSource } from '../../api/queries'
import { m } from '../../messages'
import { useKeptFocus, useOnDemand } from '../../shell/onDemand'
import { common, type ControlProps, inputClass } from './control'
import { NewRecord } from './NewRecord'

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
  locale?: string | undefined
}

/** A relationship's button, which stands in for the picker until its script is here. */
export function BelongsTo(props: Props) {
  const { field, id, slug, values, related, onPick, source, locale = '' } = props
  const value = values[field.name] ?? null

  const text = () => {
    if (value === null) return ''
    if (related?.value !== value) return value

    return related.hidden ? m('hiddenRecord') : related.label || value
  }

  return (
    <Chooser
      id={id}
      slug={slug}
      field={field}
      source={source}
      locale={locale}
      face={<Face text={text()} />}
      trigger={{
        ...common(props, field.name),
        type: 'button',
        className: `${inputClass} flex cursor-pointer items-center gap-2 text-start`,
        'aria-labelledby': `${id}-label ${id}-text`,
        'aria-required': field.required || undefined,
      }}
      picked={{ value: value === null ? null : { value, label: text() }, onPick }}
      onMade={onPick}
    />
  )
}

type ChooserProps = Pick<Props, 'id' | 'slug' | 'field' | 'source'> & {
  locale: string
  trigger: ComponentProps<'button'> & { ref?: Ref<HTMLButtonElement> }
  face: React.ReactNode
  picked:
    | { multiple?: false; value: Option | null; onPick: (option: Option | null) => void }
    | { multiple: true; value: Option[]; onPick: (options: Option[]) => void }
  onMade: (option: Option) => void
}

/** The button of a picker, its list once asked for, and the dialog of a new record. */
export function Chooser({ id, slug, field, source, locale, trigger, face, picked, onMade }: ChooserProps) {
  const [wanted, setWanted] = useState(false)
  const [adding, setAdding] = useState(false)
  const [Picker, fetch, ask] = useOnDemand(load)
  const keep = useKeptFocus()
  const button = useRef<HTMLButtonElement | null>(null)
  const held = useCallback(
    (element: HTMLButtonElement | null) => {
      button.current = element

      return keep(element)
    },
    [keep],
  )
  const returnTo = useCallback(() => button.current, [])
  const added = useCallback(() => setAdding(false), [])

  const text = (
    <span id={`${id}-text`} className="contents">
      {face}
    </span>
  )
  const open = () => {
    setWanted(true)
    void ask().then((arrived) => arrived || setWanted(false))
  }

  return (
    <>
      {Picker ? (
        <Picker
          slug={slug}
          source={source}
          field={field}
          trigger={trigger}
          face={text}
          triggerRef={held}
          defaultOpen={wanted}
          locale={locale}
          onNew={field.create ? () => setAdding(true) : undefined}
          {...picked}
        />
      ) : (
        <button
          {...trigger}
          ref={held}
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
          {text}
        </button>
      )}
      {adding && field.create && <NewRecord slug={field.create} locale={locale} returnTo={returnTo} onMade={onMade} onClosed={added} />}
    </>
  )
}
