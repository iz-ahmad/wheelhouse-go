import { DownloadIcon } from 'lucide-react'
import { LazyMenu } from '../actions/LazyMenu'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import type { Format } from './useExport'

interface Props {
  busy: boolean
  /** What will be in the file, or why there can't be one. */
  holds: string
  /** None offers no file. */
  onPick: ((format: Format) => void) | undefined
}

/** The Export button and its choice of formats. */
export function ExportMenu({ busy, holds, onPick }: Props) {
  const pick = (format: Format) => (busy || !onPick ? undefined : () => onPick(format))

  return (
    <LazyMenu
      entries={[
        { label: m('excel'), pick: pick('xlsx') },
        { label: m('csv'), pick: pick('csv') },
      ]}
      note={holds}
      trigger={{ type: 'button', className: `${buttonClass()} shrink-0`, 'aria-disabled': busy }}
      face={
        <>
          <DownloadIcon aria-hidden="true" className="size-4" />
          <span className={busy ? '' : 'max-sm:sr-only'}>{busy ? m('exporting') : m('export')}</span>
        </>
      }
    />
  )
}
