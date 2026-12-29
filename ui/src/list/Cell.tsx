import { CheckIcon, XIcon } from 'lucide-react'
import { useId } from 'react'
import type { components } from '../api/schema'
import { m } from '../messages'
import { formatDate, formatDateTime, formatMoney, formatNumber, formatSince } from './format'

type Column = components['schemas']['ApiColumn']

interface Props {
  column: Pick<Column, 'kind' | 'since'>
  cell: components['schemas']['ApiCell'] | undefined
  locale: string
  /** When the values were read. */
  now: Date
  /** Long text takes the lines it needs, instead of being cut. */
  wrap?: boolean
}

const tones = {
  neutral: 'tone-neutral',
  positive: 'tone-positive',
  warning: 'tone-warning',
  negative: 'tone-negative',
  info: 'tone-info',
}

export function Cell({ column, cell, locale, now, wrap = false }: Props) {
  const value = cell?.value
  if (value === undefined || value === null || value === '') {
    return (
      <>
        <span aria-hidden="true" className="text-muted">
          —
        </span>
        <span className="sr-only">{m('empty')}</span>
      </>
    )
  }

  switch (column.kind) {
    case 'boolean': {
      const yes = value === 'true'
      const Drawn = yes ? CheckIcon : XIcon

      return (
        <span className="inline-flex items-center gap-1.5">
          <Drawn aria-hidden="true" className={`size-4 ${yes ? 'text-positive' : 'text-muted'}`} />
          {m(yes ? 'yes' : 'no')}
        </span>
      )
    }
    case 'badge':
      return (
        <span className={`inline-block badge ${wrap ? 'wrap-anywhere' : 'max-w-48 truncate'} ${tones[cell?.tone ?? 'neutral']}`}>
          {cell?.label || value}
        </span>
      )
    case 'money':
      return formatMoney(value, cell?.currency ?? '', locale, cell?.decimals ?? undefined)
    case 'number':
    case 'decimal':
      return formatNumber(value, locale, cell?.currency)
    case 'date':
    case 'datetime': {
      const day = column.kind === 'date'
      const full = day ? formatDate(value, locale) : formatDateTime(value, locale)
      if (!column.since) {
        return <time dateTime={value}>{full}</time>
      }

      return <Since value={value} full={full} text={formatSince(value, now, locale, day ? 'day' : 'second')} />
    }
    default:
      return (
        <span dir="auto" title={wrap ? undefined : value} className={wrap ? 'wrap-anywhere whitespace-pre-line' : 'block w-fit max-w-44 truncate sm:max-w-xs'}>
          {value}
        </span>
      )
  }
}

function Since({ value, full, text }: { value: string; full: string; text: string }) {
  const id = useId()

  return (
    <>
      <button type="button" data-tip={full} aria-describedby={id} className="min-h-6 cursor-default rounded-sm">
        <time dateTime={value}>{text}</time>
      </button>
      <span id={id} hidden>
        {full}
      </span>
    </>
  )
}
