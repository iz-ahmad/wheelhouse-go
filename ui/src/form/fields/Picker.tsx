import { Combobox } from '@base-ui/react/combobox'
import { CheckIcon, PlusIcon } from 'lucide-react'
import { type ComponentProps, type ReactNode, type Ref, useState } from 'react'
import { ApiError } from '../../api/client'
import { type FormField, type OptionSource, useFormSchema, useOptions } from '../../api/queries'
import { longestSearch } from '../../list/listState'
import { m } from '../../messages'
import { useArrived } from '../../ui/motion'
import { useSettled } from '../../ui/useSettled'
import { inSentence } from '../words'
import type { Option } from './BelongsTo'

type Props = {
  slug: string
  field: Pick<FormField, 'name' | 'label' | 'required' | 'create'>
  source?: OptionSource | undefined
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
  locale?: string | undefined
  /** Opens the dialog of a new related record. */
  onNew?: (() => void) | undefined
} & (
  | { multiple?: false; value: Option | null; onPick: (option: Option | null) => void }
  | { multiple: true; value: Option[]; onPick: (options: Option[]) => void }
)

const footer =
  'flex min-h-9 cursor-pointer items-center gap-2 px-3 text-start text-muted transition-colors first:rounded-es-lg last:rounded-ee-lg hover:bg-sunken hover:text-ink focus-visible:-outline-offset-2'

export default function Picker(props: Props) {
  const { slug, field, source, trigger, face, triggerRef, defaultOpen, locale = '', onNew } = props
  const [open, setOpen] = useState(defaultOpen)
  const arrived = useArrived()
  const [typed, setTyped] = useState('')
  const options = useOptions(slug, field.name, useSettled(typed), open, source)
  // A picker's button names what it makes.
  const made = useFormSchema(field.create ?? '', open && onNew !== undefined && field.create !== undefined)
  const found = options.error ? [] : (options.data?.options ?? [])
  const denied = options.error instanceof ApiError && options.error.status === 403

  const clearable = !props.multiple && !field.required && props.value !== null
  const clear = () => {
    if (!props.multiple) props.onPick(null)
  }

  const said = () => {
    if (denied) return m('mayNotSee', { name: field.label })
    if (options.error) return options.error.message
    if (!options.data) return m('loading')
    if (found.length === 0) return m('noOptions')

    return options.data.more ? m('moreMatch') : ''
  }
  const openTo = (next: boolean) => {
    setOpen(next)
    if (!next) setTyped('')
  }

  const popup = (
    <Combobox.Portal>
      <Combobox.Positioner align="start" sideOffset={4} className="z-30">
        <Combobox.Popup aria-label={field.label} className="menu pop flex max-h-(--available-height) w-(--anchor-width) max-w-[calc(100vw-1rem)] min-w-56 flex-col">
          <div className="border-b border-line p-1.5">
            <Combobox.Input
              aria-label={m('searchFor', { name: field.label })}
              placeholder={m('search')}
              maxLength={longestSearch}
              dir="auto"
              className="field"
            />
          </div>
          <Combobox.Status className="px-3 py-2 text-muted empty:hidden">{said()}</Combobox.Status>
          <Combobox.List className="max-h-64 min-h-0 overflow-y-auto p-1 empty:hidden">
            {(option: Option) => (
              <Combobox.Item key={option.value} value={option} className="menu-item flex items-center gap-2 wrap-anywhere data-selected:font-semibold">
                <span className="min-w-0 grow">{option.label}</span>
                {props.multiple && (
                  <Combobox.ItemIndicator className="shrink-0">
                    <CheckIcon aria-hidden="true" className="size-4" />
                  </Combobox.ItemIndicator>
                )}
              </Combobox.Item>
            )}
          </Combobox.List>
          {(clearable || made.data) && (
            <div className="flex shrink-0 border-t border-line">
              {clearable && (
                <button
                  type="button"
                  className={`${footer} grow`}
                  onClick={() => {
                    clear()
                    openTo(false)
                  }}
                >
                  {m('clear')}
                </button>
              )}
              {onNew && made.data && (
                <button
                  type="button"
                  className={`${footer} ${clearable ? 'ms-auto' : 'grow'}`}
                  onClick={() => {
                    openTo(false)
                    onNew()
                  }}
                >
                  <PlusIcon aria-hidden="true" className="size-4" />
                  {m('newOne', { name: inSentence(made.data.singular, locale) })}
                </button>
              )}
            </div>
          )}
        </Combobox.Popup>
      </Combobox.Positioner>
    </Combobox.Portal>
  )
  const button = (
    <Combobox.Trigger {...trigger} ref={triggerRef}>
      {face}
    </Combobox.Trigger>
  )
  const shared = {
    // No form's: a value is sent from the form's state, and WebKit crashes on
    // Enter in a form that holds a multiple picker's hidden input.
    form: 'no-form',
    open: arrived && open,
    onOpenChange: openTo,
    items: found,
    // The server does the filtering.
    filter: null,
    inputValue: typed,
    onInputValueChange: setTyped,
    itemToStringLabel: (option: Option) => option.label,
    isItemEqualToValue: (a: Option, b: Option) => a.value === b.value,
  }

  return props.multiple ? (
    <Combobox.Root {...shared} multiple value={props.value} onValueChange={props.onPick}>
      {button}
      {popup}
    </Combobox.Root>
  ) : (
    <Combobox.Root {...shared} value={props.value} onValueChange={props.onPick}>
      {button}
      {popup}
    </Combobox.Root>
  )
}
