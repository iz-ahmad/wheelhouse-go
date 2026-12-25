import type { FormField, RecordDetail } from '../api/queries'
import { ReadValue } from './ReadValue'

export function ReadRow({ field, values, locale }: { field: FormField; values: RecordDetail['values']; locale: string }) {
  return (
    <dl className="flex min-w-0 flex-col gap-1">
      <dt className="text-[0.8125rem] font-medium text-muted wrap-anywhere">{field.label}</dt>
      <dd className="min-h-6 wrap-anywhere whitespace-pre-line">
        <ReadValue field={field} values={values} locale={locale} />
      </dd>
    </dl>
  )
}
