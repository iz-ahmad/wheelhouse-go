import { Dialog } from '@base-ui/react/dialog'
import { Popover } from '@base-ui/react/popover'
import { XIcon } from 'lucide-react'
import { type ComponentProps, type ReactNode, type Ref, useEffect, useEffectEvent, useId, useState, useSyncExternalStore } from 'react'
import type { components } from '../api/schema'
import { Face, type Option } from '../form/fields/BelongsTo'
import Picker from '../form/fields/Picker'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import { useArrived } from '../ui/motion'
import { type ApiFilter, mayBeNumber, presetNames, presets, readNumber, readRange, writeNumber, writeRange } from './filters'
import { decimalSeparator } from './format'
import { chosen, type FilterState, longestSearch } from './listState'

interface Fields {
  slug: string
  filters: ApiFilter[]
  values: FilterState
  /** What the server said of them, which names the records picked. */
  applied: components['schemas']['ApiAppliedFilter'][]
  locale: string
  onChange: (name: string, values: string[]) => void
}

export type FilterPanelProps = Fields & {
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
  onOpenChange: (open: boolean) => void
}

export default function FilterPanel({ trigger, face, triggerRef, defaultOpen, onOpenChange, ...fields }: FilterPanelProps) {
  const [open, setOpen] = useState(defaultOpen)
  const arrived = useArrived()
  const sheet = useNarrow()
  const change = (next: boolean) => {
    // A number still being typed applies on blur, as part of this visit.
    if (!next && document.activeElement instanceof HTMLInputElement) {
      document.activeElement.blur()
    }
    setOpen(next)
    onOpenChange(next)
  }

  if (sheet) {
    return (
      <Dialog.Root open={arrived && open} onOpenChange={change}>
        <Dialog.Trigger {...trigger} ref={triggerRef}>
          {face}
        </Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Backdrop className="fade fixed inset-0 z-20 bg-black/40" />
          <Dialog.Popup className="slide-up fixed inset-x-0 bottom-0 z-20 flex max-h-[85dvh] flex-col rounded-t-xl border-t border-line bg-card shadow-pop">
            <div className="flex items-center justify-between gap-2 border-b border-line px-3 py-2">
              <Dialog.Title className="text-base font-semibold">{m('filters')}</Dialog.Title>
              <Dialog.Close className={buttonClass('quiet')} aria-label={m('close')}>
                <XIcon aria-hidden="true" className="size-4" />
              </Dialog.Close>
            </div>
            <div className="min-h-0 grow overflow-y-auto">
              <Groups {...fields} />
            </div>
            <div className="border-t border-line p-3">
              <Dialog.Close className={`${buttonClass('primary')} w-full`}>{m('done')}</Dialog.Close>
            </div>
          </Dialog.Popup>
        </Dialog.Portal>
      </Dialog.Root>
    )
  }

  return (
    <Popover.Root open={arrived && open} onOpenChange={change}>
      <Popover.Trigger {...trigger} ref={triggerRef}>
        {face}
      </Popover.Trigger>
      <Popover.Portal>
        {/* Never beside the button, where it would cover the page: it scrolls. */}
        <Popover.Positioner align="start" sideOffset={4} collisionAvoidance={{ side: 'flip', fallbackAxisSide: 'none' }} className="z-20">
          <Popover.Popup className="menu pop max-h-(--available-height) w-80 max-w-[calc(100vw-1rem)] overflow-y-auto">
            <Popover.Title className="sr-only">{m('filters')}</Popover.Title>
            <Groups {...fields} />
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}

// A phone has no room for a panel beside its button.
const narrow = () => window.matchMedia('(width < 40rem)')

function useNarrow(): boolean {
  return useSyncExternalStore(
    (changed) => {
      const media = narrow()
      media.addEventListener('change', changed)

      return () => media.removeEventListener('change', changed)
    },
    () => narrow().matches,
  )
}

function Groups({ slug, filters, values, applied, locale, onChange }: Fields) {
  return filters.map((filter) => {
    const given = chosen(values, filter.name)
    const last = given.at(-1) ?? ''
    const write = (value: string) => onChange(filter.name, value === '' ? [] : [value])

    return (
      <div key={filter.name} className="border-t border-line p-3 first:border-t-0">
        <fieldset className="flex min-w-0 flex-col gap-2">
          <legend className="mb-2 font-medium wrap-anywhere">
            {filter.currency ? `${filter.label} (${filter.currency})` : filter.label}
          </legend>
          {filter.kind === 'select' ? (
            <Choices filter={filter} given={given} onChange={(next) => onChange(filter.name, next)} />
          ) : filter.kind === 'boolean' ? (
            <YesNo given={last} onChange={write} />
          ) : filter.kind === 'belongs_to' ? (
            <Records
              slug={slug}
              filter={filter}
              given={given}
              named={applied.find((one) => one.name === filter.name)?.choices ?? []}
              onChange={(next) => onChange(filter.name, next)}
            />
          ) : filter.kind === 'date_range' ? (
            <Dates given={last} onChange={write} />
          ) : (
            <Numbers given={last} locale={locale} onChange={write} />
          )}
        </fieldset>
      </div>
    )
  })
}

const row = 'flex min-h-8 cursor-pointer items-center gap-2 wrap-anywhere'
const box = 'size-4 shrink-0 accent-mark'
// With more, finding one takes a search.
const plenty = 8

function Choices({ filter, given, onChange }: { filter: ApiFilter; given: readonly string[]; onChange: (next: string[]) => void }) {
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

function YesNo({ given, onChange }: { given: string; onChange: (value: string) => void }) {
  const name = useId()
  const answers = [
    ['', m('any')],
    ['true', m('yes')],
    ['false', m('no')],
  ] as const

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
  filter: ApiFilter
  given: readonly string[]
  named: Option[]
  onChange: (next: string[]) => void
}

// The records chosen, and a picker that adds one.
function Records({ slug, filter, given, named, onChange }: RecordsProps) {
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
            onChange([...given, option.value])
          }
        }}
      />
    </>
  )
}

function Dates({ given, onChange }: { given: string; onChange: (value: string) => void }) {
  const range = readRange(given)
  const preset = typeof range === 'string' ? range : undefined
  const { from, to } = typeof range === 'object' ? range : { from: '', to: '' }

  return (
    <>
      <div className="flex flex-wrap gap-2">
        {presets.map((one) => (
          <Button
            key={one}
            aria-pressed={preset === one}
            className="aria-pressed:border-mark aria-pressed:bg-tint"
            onClick={() => onChange(preset === one ? '' : one)}
          >
            {m(presetNames[one])}
          </Button>
        ))}
      </div>
      <div className="grid grid-cols-2 gap-2">
        <Bound type="date" label={m('from')} value={from} onApply={(next) => onChange(writeRange({ from: next, to }))} />
        <Bound type="date" label={m('to')} value={to} onApply={(next) => onChange(writeRange({ from, to: next }))} />
      </div>
    </>
  )
}

function Numbers({ given, locale, onChange }: { given: string; locale: string; onChange: (value: string) => void }) {
  const range = readRange(given)
  const { from, to } = typeof range === 'object' ? range : { from: '', to: '' }
  const separator = decimalSeparator(locale)

  return (
    <div className="grid grid-cols-2 items-start gap-2">
      <Bound type="number" separator={separator} label={m('atLeast')} value={from} onApply={(next) => onChange(writeRange({ from: next, to }))} />
      <Bound type="number" separator={separator} label={m('atMost')} value={to} onApply={(next) => onChange(writeRange({ from, to: next }))} />
    </div>
  )
}

interface BoundProps {
  type: 'date' | 'number'
  /** A number's. */
  separator?: ',' | '.'
  label: string
  /** As the address holds it. */
  value: string
  onApply: (value: string) => void
}

// The panel scrolls, and a message may appear below its edge.
const reveal = (element: HTMLElement | null) => element?.scrollIntoView({ block: 'nearest' })

// One end of a range. It applies once complete: a year being typed passes
// through 0002, 0020 and 0202.
function Bound({ type, separator = '.', label, value, onApply }: BoundProps) {
  const shown = type === 'number' ? writeNumber(value, separator) : value
  const [draft, setDraft] = useState(shown)
  const [written, setWritten] = useState(value)
  const id = useId()
  // The address changed by itself, as on Back.
  if (value !== written) {
    setWritten(value)
    setDraft(shown)
  }
  const read = type === 'number' ? readNumber(draft, separator) : /^[1-9]\d{3}-\d\d-\d\d$/.test(draft) ? draft : undefined
  const wrong = type === 'number' && !mayBeNumber(draft, separator)
  const apply = (text: string) => {
    if (text !== written) {
      setWritten(text)
      onApply(text)
    }
  }
  const settle = useEffectEvent(apply)
  const leave = () => (read !== undefined || draft === '') && apply(read ?? '')

  useEffect(() => {
    if (read === undefined) return
    // A number may have more digits coming.
    const timer = setTimeout(() => settle(read), type === 'date' ? 0 : 600)

    return () => clearTimeout(timer)
  }, [read, type])

  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-muted">
        {label}
      </label>
      <input
        id={id}
        type={type === 'date' ? 'date' : 'text'}
        inputMode={type === 'number' ? 'decimal' : undefined}
        value={draft}
        maxLength={40}
        aria-invalid={wrong || undefined}
        aria-describedby={wrong ? `${id}-wrong` : undefined}
        onChange={(event) => setDraft(event.target.value)}
        onBlur={leave}
        onKeyDown={(event) => event.key === 'Enter' && leave()}
        className="field"
      />
      {wrong && (
        <p ref={reveal} id={`${id}-wrong`} className="text-[0.8125rem] text-danger">
          {m('writeNumber', { example: `17${separator}50` })}
        </p>
      )}
    </div>
  )
}
