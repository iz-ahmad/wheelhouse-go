import { SearchIcon } from 'lucide-react'
import { type Ref, useEffect, useEffectEvent } from 'react'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'

const apple = /Mac|iPhone|iPad/.test(navigator.platform)

interface Props {
  ref: Ref<HTMLButtonElement>
  /** Whether the palette is open. */
  open: boolean
  onOpen: () => void
  onIntent: () => void
}

/** Opens the palette, by hand or by its shortcut. */
export function SearchButton({ ref, open, onOpen, onIntent }: Props) {
  const shortcut = useEffectEvent((event: KeyboardEvent) => {
    // Control+K on a Mac deletes to the end of the line.
    const held = apple ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey
    if (!held || event.altKey || event.shiftKey || event.isComposing || event.key.toLowerCase() !== 'k') {
      return
    }
    if (!open) {
      if (document.querySelector('[role="dialog"], [role="alertdialog"]')) return
      onOpen()
    }
    event.preventDefault()
  })

  useEffect(() => {
    const pressed = (event: KeyboardEvent) => shortcut(event)
    addEventListener('keydown', pressed)

    return () => removeEventListener('keydown', pressed)
  }, [])

  return (
    <button
      ref={ref}
      type="button"
      className={`${buttonClass()} max-sm:border-transparent max-sm:bg-transparent max-sm:shadow-none`}
      aria-label={m('search')}
      aria-haspopup="dialog"
      aria-keyshortcuts={apple ? 'Meta+K' : 'Control+K'}
      onPointerEnter={onIntent}
      onFocus={onIntent}
      onClick={onOpen}
    >
      <SearchIcon aria-hidden="true" className="size-4" />
      <span className="max-sm:hidden">{m('search')}</span>
      {/* Drawn by the style sheet: as text it would have to be part of the name. */}
      <kbd
        aria-hidden="true"
        data-keys={apple ? '⌘K' : 'Ctrl K'}
        className="rounded border border-line px-1 font-sans text-xs text-muted before:content-[attr(data-keys)] max-lg:hidden"
      />
    </button>
  )
}
