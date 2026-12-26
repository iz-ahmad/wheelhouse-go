import { Combobox } from '@base-ui/react/combobox'
import { type ComponentProps, type ReactNode, type Ref, useEffect, useState } from 'react'
import { ApiError } from '../../api/client'
import { type FormField, useOptions } from '../../api/queries'
import { longestSearch } from '../../list/listState'
import { m } from '../../messages'
import type { Option } from './BelongsTo'

interface Props {
  slug: string
  field: FormField
  value: Option | null
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
  onPick: (option: Option | null) => void
}

export default function Picker({ slug, field, value, trigger, face, triggerRef, defaultOpen, onPick }: Props) {
  const [open, setOpen] = useState(defaultOpen)
  const [typed, setTyped] = useState('')
  const options = useOptions(slug, field.name, useSettled(typed), open)
  const found = options.error ? [] : (options.data?.options ?? [])
  const denied = options.error instanceof ApiError && options.error.status === 403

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

  return (
    <Combobox.Root
      open={open}
      onOpenChange={openTo}
      items={found}
      // The server does the filtering.
      filter={null}
      value={value}
      onValueChange={onPick}
      inputValue={typed}
      onInputValueChange={setTyped}
      itemToStringLabel={(option: Option) => option.label}
      isItemEqualToValue={(a: Option, b: Option) => a.value === b.value}
    >
      <Combobox.Trigger {...trigger} ref={triggerRef}>
        {face}
      </Combobox.Trigger>
      <Combobox.Portal>
        <Combobox.Positioner align="start" sideOffset={4} className="z-20">
          <Combobox.Popup
            aria-label={field.label}
            className="flex w-(--anchor-width) max-w-[calc(100vw-1rem)] min-w-56 flex-col rounded-md border border-line bg-page shadow-lg"
          >
            <Combobox.Input
              aria-label={m('searchFor', { name: field.label })}
              placeholder={m('search')}
              maxLength={longestSearch}
              dir="auto"
              className="min-h-9 w-full border-b border-line bg-transparent px-2.5 placeholder:text-muted"
            />
            <Combobox.Status className="px-2.5 py-1.5 text-muted empty:hidden">{said()}</Combobox.Status>
            <Combobox.List className="max-h-[min(16rem,calc(var(--available-height)-6rem))] overflow-y-auto p-1 empty:hidden">
              {(option: Option) => (
                <Combobox.Item
                  key={option.value}
                  value={option}
                  className="flex min-h-8 cursor-pointer items-center rounded-md px-2 wrap-anywhere data-highlighted:bg-sunken data-selected:font-semibold"
                >
                  {option.label}
                </Combobox.Item>
              )}
            </Combobox.List>
            {!field.required && value !== null && (
              <button
                type="button"
                className="min-h-9 cursor-pointer border-t border-line px-2.5 text-start hover:bg-sunken"
                onClick={() => {
                  onPick(null)
                  openTo(false)
                }}
              >
                {m('clear')}
              </button>
            )}
          </Combobox.Popup>
        </Combobox.Positioner>
      </Combobox.Portal>
    </Combobox.Root>
  )
}

function useSettled(text: string): string {
  const [settled, setSettled] = useState(text)

  useEffect(() => {
    const timer = setTimeout(() => setSettled(text), 200)

    return () => clearTimeout(timer)
  }, [text])

  return settled
}
