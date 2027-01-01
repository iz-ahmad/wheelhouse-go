import { XIcon } from 'lucide-react'
import type { RefObject } from 'react'
import { m } from '../messages'
import { Button } from '../ui/Button'

export interface Chip {
  name: string
  label: string
  text: string
  /** The whole of a text that was cut short. */
  full?: string
  /** Changes it, for a chip whose text is a button. */
  onOpen?: () => void
}

interface Props {
  chips: Chip[]
  onRemove: (name: string) => void
  onClear: () => void
  /** Takes the focus when there is no chip to move on to. */
  fallback: RefObject<HTMLButtonElement | null>
}

/** What narrows the list. */
export function Chips({ chips, onRemove, onClear, fallback }: Props) {
  return (
    <div className="appear flex flex-wrap items-center gap-2 border-b border-line px-3 py-2">
      <ul aria-label={m('filtersInUse')} className="contents">
        {chips.map((chip) => (
          <li key={chip.name} className="flex max-w-full items-center gap-1 rounded-md bg-tint ps-2.5 pe-0.5">
            {chip.onOpen ? (
              <button type="button" className="min-w-0 cursor-pointer py-1 text-start wrap-anywhere hover:underline" onClick={chip.onOpen}>
                <span aria-hidden="true">{chip.text}</span>
                <span className="sr-only">{chip.full ?? chip.text}</span>
              </button>
            ) : (
              <span className="min-w-0 wrap-anywhere">{chip.text}</span>
            )}
            <button
              type="button"
              aria-label={m('removeFilter', { name: chip.label })}
              className="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-sunken"
              onClick={(event) => {
                const next = event.currentTarget.closest('li')?.nextElementSibling?.querySelector('button')
                ;(next ?? fallback.current)?.focus()
                onRemove(chip.name)
              }}
            >
              <XIcon aria-hidden="true" className="size-4" />
            </button>
          </li>
        ))}
      </ul>
      <Button
        variant="quiet"
        onClick={() => {
          fallback.current?.focus()
          onClear()
        }}
      >
        {m('clearFilters')}
      </Button>
    </div>
  )
}
