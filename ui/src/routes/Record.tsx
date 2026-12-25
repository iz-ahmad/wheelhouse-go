import { ApiError } from '../api/client'
import { type NavigationItem, useCheck, useFormSchema, useRecord, useSave } from '../api/queries'
import { FormView, recordBase } from '../form/FormView'
import { ReadView } from '../form/ReadView'
import { m } from '../messages'
import { useCrumb, useHeading } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { Button } from '../ui/Button'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

interface Props {
  slug: string
  recordKey: string
  items: NavigationItem[]
  locale: string
}

export default function RecordPage({ slug, recordKey, items, locale }: Props) {
  const form = useFormSchema(slug)
  const record = useRecord(slug, recordKey)
  const save = useSave(slug, recordKey)
  const check = useCheck(slug, recordKey)
  const notice = useNotice()

  const failure = record.error ?? form.error
  const status = failure instanceof ApiError ? failure.status : 0
  const label = items.find((item) => item.slug === slug)?.label ?? slug
  // Named only once its heading is on the page to take focus.
  const loaded = record.data && form.data ? record.data.title : undefined
  const title = status === 404 ? undefined : status === 403 ? m('denied', { name: label }) : loaded
  const heading = useHeading(title)
  useCrumb(title)

  if (status === 404) {
    return <NotFound />
  }
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }
  // What is on screen outlasts a server that can't answer for a while.
  if (!record.data || !form.data) {
    return failure ? (
      <State
        kind="error"
        title={m('recordFailed')}
        hint={failure.message}
        action={<Button onClick={() => void Promise.all([record.refetch(), form.refetch()])}>{m('retry')}</Button>}
      />
    ) : (
      <output>{m('loading')}</output>
    )
  }

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-4">
      <h1 ref={heading} tabIndex={-1} className="text-xl font-semibold wrap-anywhere">
        {record.data.title}
      </h1>
      {form.data.fields.length === 0 ? (
        <State kind="empty" title={m('noForm')} />
      ) : record.data.can_update ? (
        <FormView
          slug={slug}
          form={form.data}
          record={record.data}
          listHref={`/${slug}`}
          locale={locale}
          check={check}
          save={async (values) => {
            const saved = await save.mutateAsync(values)
            notice(m('saved'))

            return recordBase(saved)
          }}
        />
      ) : (
        <ReadView form={form.data} record={record.data} locale={locale} />
      )}
    </div>
  )
}
