import type { FormField, RecordDetail } from '../api/queries'
import { formatDate, formatDateTime, formatNumber } from '../list/format'
import { m } from '../messages'

/** A value as words, for a field that can't be edited here. */
export function ReadValue({ field, values, locale }: { field: FormField; values: RecordDetail['values']; locale: string }) {
  const input = values[field.name]
  if (input?.hidden) {
    return <span className="text-muted">{m('hiddenRecord')}</span>
  }
  const value = field.kind === 'belongs_to_many' ? listed(input) : input?.value
  if (value === null || value === undefined || value === '') {
    return (
      <>
        <span aria-hidden="true" className="text-muted">
          —
        </span>
        <span className="sr-only">{m('empty')}</span>
      </>
    )
  }

  return <span dir="auto">{field.kind === 'belongs_to_many' ? value : written(field, value, values, locale)}</span>
}

/** The same words, where only text can stand. */
export function inWords(field: FormField, values: RecordDetail['values'], locale: string): string {
  const input = values[field.name]
  if (input?.hidden) return m('hiddenRecord')
  if (field.kind === 'belongs_to_many') return listed(input) || m('empty')

  return input?.value ? written(field, input.value, values, locale) : m('empty')
}

// The names a many-to-many holds, and that there are more.
function listed(input: RecordDetail['values'][string] | undefined): string {
  const names = (input?.options ?? []).map((option) => option.label).join(', ')

  return input?.over ? `${names}, …` : names
}

function written(field: FormField, value: string, values: RecordDetail['values'], locale: string): string {
  switch (field.kind) {
    case 'toggle':
      return m(value === 'true' ? 'yes' : 'no')
    case 'select':
      return field.options?.find((option) => option.value === value)?.label ?? value
    case 'belongs_to':
    case 'morph_to':
      return values[field.name]?.label || value
    case 'money': {
      const code = field.currency_input ? (values[field.currency_input]?.value ?? '') : (field.currencies?.[0]?.code ?? '')

      return formatNumber(value, locale, code || undefined)
    }
    case 'number':
    case 'decimal':
      return formatNumber(value, locale)
    case 'date':
      return formatDate(value.slice(0, 10), locale)
    case 'datetime':
      return formatDateTime(value, locale)
    default:
      return value
  }
}
