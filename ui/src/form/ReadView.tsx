import { useState } from 'react'
import type { FormSchema, RecordDetail } from '../api/queries'
import { visible } from './conditions'
import { Layout } from './Layout'
import { ReadRow } from './ReadRow'
import { recordBase } from './FormView'

/** A record the user may see but not change. */
export function ReadView({ form, record, locale }: { form: FormSchema; record: RecordDetail; locale: string }) {
  const [open, setOpen] = useState<Record<string, number>>({})
  const shown = visible(form.fields, recordBase(record).values)

  return (
    <Layout
      node={form.layout}
      renderField={(name) => {
        const field = form.fields.find((one) => one.name === name)

        return field ? <ReadRow key={name} field={field} values={record.values} locale={locale} /> : null
      }}
      shown={(name) => shown.has(name)}
      wrong={() => false}
      open={open}
      onOpen={(path, tab) => setOpen((now) => ({ ...now, [path]: tab }))}
    />
  )
}
