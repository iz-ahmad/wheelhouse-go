import { useId } from 'react'
import { formatDateTime } from '../list/format'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'

interface Props {
  saved: string
  locale: string
  onRestore: () => void
  onDiscard: () => void
}

export function DraftOffer({ saved, locale, onRestore, onDiscard }: Props) {
  const title = useId()

  return (
    <section aria-labelledby={title} className="flex flex-wrap items-center gap-2 rounded-md border border-line bg-panel py-2 ps-3 pe-2">
      <h2 id={title} className="min-w-0 grow font-medium wrap-anywhere">
        {m('draftFrom', { time: formatDateTime(saved, locale) })}
      </h2>
      <button type="button" className={buttonClass('primary')} onClick={onRestore}>
        {m('restore')}
      </button>
      <button type="button" className={buttonClass()} onClick={onDiscard}>
        {m('discard')}
      </button>
    </section>
  )
}
