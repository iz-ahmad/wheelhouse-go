import { SearchIcon, XIcon } from 'lucide-react'
import { type Ref, useEffect, useEffectEvent, useState } from 'react'
import { m } from '../messages'
import { longestSearch } from './listState'

interface Props {
  value: string
  onSearch: (search: string) => void
  ref: Ref<HTMLInputElement>
  /** The shortcut that comes here. */
  shortcut: string | undefined
}

export function SearchBox({ value, onSearch, ref, shortcut }: Props) {
  const [draft, setDraft] = useState(value)
  const [written, setWritten] = useState(value)
  // The address changed by itself, as on Back.
  if (value !== written) {
    setWritten(value)
    setDraft(value)
  }

  const write = (text: string) => {
    setWritten(text)
    setDraft(text)
    onSearch(text)
  }
  const settle = useEffectEvent(write)

  useEffect(() => {
    if (draft === written) {
      return
    }
    const timer = setTimeout(() => settle(draft), 300)

    return () => clearTimeout(timer)
  }, [draft, written])

  return (
    <div className="relative w-full sm:max-w-80">
      <SearchIcon aria-hidden="true" className="pointer-events-none absolute inset-y-0 start-3 my-auto size-4 text-muted" />
      <input
        ref={ref}
        type="search"
        aria-label={m('search')}
        aria-keyshortcuts={shortcut}
        placeholder={m('search')}
        maxLength={longestSearch}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={(event) => {
          // With nothing to clear, writing would only send the list back to page 1.
          if (event.key === 'Escape' && (draft !== '' || written !== '')) {
            event.preventDefault()
            write('')
          }
        }}
        className="field ps-9 pe-9 [&::-webkit-search-cancel-button]:appearance-none"
      />
      {draft !== '' && (
        <button
          type="button"
          aria-label={m('clearSearch')}
          onClick={(event) => {
            event.currentTarget.parentElement?.querySelector('input')?.focus()
            write('')
          }}
          className="absolute inset-y-0 end-1 my-auto flex size-7 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-sunken"
        >
          <XIcon aria-hidden="true" className="size-4" />
        </button>
      )}
    </div>
  )
}
